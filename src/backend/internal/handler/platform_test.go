// 平台管理处理器单元测试
//
// 功能描述：覆盖 handler/platform.go 中 mapServiceError 映射函数和
// 6 个 handler 闭包的正确性。包含白盒路径覆盖 + 黑盒等价类测试。
//
// 作者：易研智云团队
//
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个处理器的参数校验分支、服务调用分支、错误映射分支）
//	黑盒 — 等价类划分（有效/无效 JSON、空字符串、超长字符串、合法/非法状态值）
//	驱动 — 使用 httptest + gin.CreateTestContext 模拟 HTTP 请求
//	桩模块 — 使用 sqlmock 模拟数据库，构造 PlatformService
//
// 测试策略：
//   - 参数校验路径：handler 在调用 service 前即返回，不需要 mock DB 操作
//   - 服务调用成功路径：需要 mock 完整 DB 操作链
//   - 服务调用错误路径：mock 关键 DB 操作使其失败，验证错误码映射
package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// ==================== 测试辅助函数 ====================

// setupPlatformHandlerTest 创建 Gin 测试上下文和响应记录器
func setupPlatformHandlerTest(t *testing.T, method, path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.Request = req
	return c, w
}

// setupPlatformHandlerTestWithUserID 创建带 user_id 上下文的测试对象
func setupPlatformHandlerTestWithUserID(t *testing.T, method, path string, body []byte, userID string) (*gin.Context, *httptest.ResponseRecorder) {
	c, w := setupPlatformHandlerTest(t, method, path, body)
	c.Set("user_id", userID)
	return c, w
}

// newHandlerMockDB 创建用于 handler 层测试的 mock GORM DB
func newHandlerMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("创建 GORM DB 失败: %v", err)
	}
	return gormDB, mock, func() { sqlDB.Close() }
}

// newHandlerPlatformService 创建带 mock DB 的 PlatformService 用于 handler 测试
func newHandlerPlatformService(t *testing.T) (*service.PlatformService, sqlmock.Sqlmock, func()) {
	t.Helper()
	gormDB, mock, cleanup := newHandlerMockDB(t)
	svc := service.NewPlatformService(gormDB)
	return svc, mock, cleanup
}

// parseResponse 解析 JSON 响应体为 model.Response
func parseResponse(t *testing.T, w *httptest.ResponseRecorder) model.Response {
	t.Helper()
	var resp model.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err, "JSON 解析失败")
	return resp
}

// =============================================================================
// TestMapServiceError — Sentinal Error 到 HTTP 状态码映射
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称                               | 输入 error                          | 预期 (httpStatus, code) |
// |---------|-----------------------------------|-------------------------------------|------------------------|
// | TC-B1-01 | ErrTaxIDDuplicate→400/3001        | service.ErrTaxIDDuplicate            | 400, 3001              |
// | TC-B1-02 | ErrEnterpriseNotFound→404/1002    | service.ErrEnterpriseNotFound        | 404, 1002              |
// | TC-B1-03 | ErrInvalidStatusTransition→400/3003| service.ErrInvalidStatusTransition  | 400, 3003              |
// | TC-B1-04 | ErrInvalidLogLevel→400/1001       | service.ErrInvalidLogLevel           | 400, 1001              |
// | TC-B1-05 | ErrSchemaCreationFailed→500/3002  | service.ErrSchemaCreationFailed      | 500, 3002              |
// | TC-B1-06 | 未知错误→500/5000                  | errors.New("unknown")               | 500, 5000              |

func TestMapServiceError(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name:           "TC-B1-01-ErrTaxIDDuplicate→400/3001",
			err:            service.ErrTaxIDDuplicate,
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeTaxIDDuplicate,
		},
		{
			name:           "TC-B1-02-ErrEnterpriseNotFound→404/1002",
			err:            service.ErrEnterpriseNotFound,
			wantHTTPStatus: http.StatusNotFound,
			wantCode:       model.ErrCodeNotFound,
		},
		{
			name:           "TC-B1-03-ErrInvalidStatusTransition→400/3003",
			err:            service.ErrInvalidStatusTransition,
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeEnterpriseStatusInvalid,
		},
		{
			name:           "TC-B1-04-ErrInvalidLogLevel→400/1001",
			err:            service.ErrInvalidLogLevel,
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeParamValidation,
		},
		{
			name:           "TC-B1-05-ErrSchemaCreationFailed→500/3002",
			err:            service.ErrSchemaCreationFailed,
			wantHTTPStatus: http.StatusInternalServerError,
			wantCode:       model.ErrCodeSchemaCreationFailed,
		},
		{
			name:           "TC-B1-06-未知错误→500/5000",
			err:            errors.New("random unknown error"),
			wantHTTPStatus: http.StatusInternalServerError,
			wantCode:       model.ErrCodeInternalServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpStatus, code := mapServiceError(tt.err)
			assert.Equal(t, tt.wantHTTPStatus, httpStatus, "HTTP 状态码不匹配")
			assert.Equal(t, tt.wantCode, code, "业务错误码不匹配")
		})
	}
}

// =============================================================================
// TestCreateEnterpriseHandler — 企业入驻处理器
// =============================================================================
//
// 测试用例表（handler 层参数校验）：
//
// | 编号    | 名称                     | 请求体                                | 预期 httpStatus | 预期 code |
// |---------|-------------------------|--------------------------------------|----------------|----------|
// | TC-B2-01 | JSON格式错误             | 非合法 JSON                           | 400            | 1001     |
// | TC-B2-02 | 名称为空                  | name=""                              | 400            | 1001     |
// | TC-B2-03 | 名称超长                  | name=201字符 rune                     | 400            | 1001     |
// | TC-B2-04 | 税号为空                  | taxId=""                             | 400            | 1001     |
// | TC-B2-05 | 税号超长                  | taxId=51字符                          | 400            | 1001     |
// | TC-B2-06 | 行业为空                  | industry=""                          | 400            | 1001     |
// | TC-B2-07 | 行业超长                  | industry=51字符                       | 400            | 1001     |
// | TC-B2-08 | 组合校验-名称+税号同时为空 | name="", taxId=""                    | 400            | 1001     |

func TestCreateEnterpriseHandler(t *testing.T) {
	tests := []struct {
		name            string
		body            interface{}
		wantHTTPStatus  int
		wantCode        int
		wantMsgContains string
	}{
		{
			name:            "TC-B2-01-JSON格式错误",
			body:            "not valid json",
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "格式错误",
		},
		{
			name: "TC-B2-02-名称为空",
			body: map[string]interface{}{
				"name":     "",
				"taxId":    "TAX001",
				"industry": "IT",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "企业名称不能为空",
		},
		{
			name: "TC-B2-03-名称超长",
			body: map[string]interface{}{
				"name":     generateRuneStr(201),
				"taxId":    "TAX001",
				"industry": "IT",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "最长200",
		},
		{
			name: "TC-B2-04-税号为空",
			body: map[string]interface{}{
				"name":     "测试企业",
				"taxId":    "",
				"industry": "IT",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "企业税号不能为空",
		},
		{
			name: "TC-B2-05-税号超长",
			body: map[string]interface{}{
				"name":     "测试企业",
				"taxId":    generateRuneStr(51),
				"industry": "IT",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "最长50",
		},
		{
			name: "TC-B2-06-行业为空",
			body: map[string]interface{}{
				"name":     "测试企业",
				"taxId":    "TAX001",
				"industry": "",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "行业分类不能为空",
		},
		{
			name: "TC-B2-07-行业超长",
			body: map[string]interface{}{
				"name":     "测试企业",
				"taxId":    "TAX001",
				"industry": generateRuneStr(51),
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "最长50",
		},
		{
			name: "TC-B2-08-组合校验-名称+税号同时为空",
			body: map[string]interface{}{
				"name":     "",
				"taxId":    "",
				"industry": "IT",
			},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "企业名称不能为空",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 构造不含 DB mock 的 service（参数校验路径不会调用 DB）
			svc, _, cleanup := newHandlerPlatformService(t)
			defer cleanup()

			var bodyBytes []byte
			switch v := tt.body.(type) {
			case string:
				bodyBytes = []byte(v)
			default:
				var err error
				bodyBytes, err = json.Marshal(v)
				require.NoError(t, err, "序列化请求体失败")
			}

			c, w := setupPlatformHandlerTestWithUserID(t, "POST", "/api/platform/enterprises", bodyBytes, "admin-001")
			handler := CreateEnterprise(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")
			assert.Contains(t, resp.Message, tt.wantMsgContains, "错误信息应包含预期内容")
		})
	}
}

// =============================================================================
// TestCreateEnterpriseHandler_WhitespaceName — 企业名称仅包含空白字符
// =============================================================================

func TestCreateEnterpriseHandler_WhitespaceName(t *testing.T) {
	svc, _, cleanup := newHandlerPlatformService(t)
	defer cleanup()

	body := map[string]interface{}{
		"name":     "   \t\n  ",
		"taxId":    "TAX001",
		"industry": "IT",
	}
	bodyBytes, _ := json.Marshal(body)

	c, w := setupPlatformHandlerTestWithUserID(t, "POST", "/api/platform/enterprises", bodyBytes, "admin-001")
	handler := CreateEnterprise(svc)
	handler(c)

	assert.Equal(t, http.StatusBadRequest, w.Code)
	resp := parseResponse(t, w)
	assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	assert.Contains(t, resp.Message, "不能为空")
}

// =============================================================================
// TestUpdateEnterpriseStatusHandler — 更新企业状态处理器
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称               | 请求体                  | 路径参数 | 预期 httpStatus | 预期 code |
// |---------|-------------------|------------------------|---------|----------------|----------|
// | TC-B3-01 | JSON格式错误       | 非合法 JSON             | validID | 400            | 1001     |
// | TC-B3-02 | 无效状态值          | status="deleted"       | validID | 400            | 1001     |
// | TC-B3-03 | 状态值为空           | status=""              | validID | 400            | 1001     |

func TestUpdateEnterpriseStatusHandler(t *testing.T) {
	tests := []struct {
		name            string
		enterpriseID    string
		body            interface{}
		mockSetup       func(mock sqlmock.Sqlmock)
		wantHTTPStatus  int
		wantCode        int
		wantMsgContains string
	}{
		{
			name:            "TC-B3-01-JSON格式错误",
			enterpriseID:    "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6",
			body:            "not valid json",
			mockSetup:       func(mock sqlmock.Sqlmock) {},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "格式错误",
		},
		{
			name:         "TC-B3-02-无效状态值deleted",
			enterpriseID: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6",
			body: map[string]interface{}{
				"status": "deleted",
				"reason": "测试",
			},
			mockSetup:       func(mock sqlmock.Sqlmock) {},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "状态值无效",
		},
		{
			name:         "TC-B3-03-状态值为空",
			enterpriseID: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6",
			body: map[string]interface{}{
				"status": "",
			},
			mockSetup:       func(mock sqlmock.Sqlmock) {},
			wantHTTPStatus:  http.StatusBadRequest,
			wantCode:        model.ErrCodeParamValidation,
			wantMsgContains: "状态值无效",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			var bodyBytes []byte
			switch v := tt.body.(type) {
			case string:
				bodyBytes = []byte(v)
			default:
				var err error
				bodyBytes, err = json.Marshal(v)
				require.NoError(t, err, "序列化请求体失败")
			}

			url := fmt.Sprintf("/api/platform/enterprises/%s/status", tt.enterpriseID)
			c, w := setupPlatformHandlerTestWithUserID(t, "PUT", url, bodyBytes, "admin-001")
			c.Params = gin.Params{{Key: "id", Value: tt.enterpriseID}}

			handler := UpdateEnterpriseStatus(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")
			assert.Contains(t, resp.Message, tt.wantMsgContains, "错误信息应包含预期内容")
		})
	}
}

// =============================================================================
// TestUpdateEnterpriseStatusHandler_ServiceError — service 错误映射
// =============================================================================

func TestUpdateEnterpriseStatusHandler_ServiceError(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"

	tests := []struct {
		name           string
		mockSetup      func(mock sqlmock.Sqlmock)
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name: "企业不存在→404",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// FindByID 返回空
				rows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				})
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantHTTPStatus: http.StatusNotFound,
			wantCode:       model.ErrCodeNotFound,
		},
		{
			name: "无效状态转换→400",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// FindByID 返回 archived 企业
				rows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				}).AddRow(validID, "已归档企业", "TAX001", "IT", "archived", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeEnterpriseStatusInvalid,
		},
		{
			name: "无效enterpriseID格式→404",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 不触发任何 DB 查询，直接在 service 层被正则拦截
			},
			wantHTTPStatus: http.StatusNotFound,
			wantCode:       model.ErrCodeNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			eid := validID
			if tt.name == "无效enterpriseID格式→404" {
				eid = "invalid!!"
			}

			req := service.UpdateStatusRequest{Status: "active", Reason: "测试"}
			bodyBytes, _ := json.Marshal(req)

			url := fmt.Sprintf("/api/platform/enterprises/%s/status", eid)
			c, w := setupPlatformHandlerTestWithUserID(t, "PUT", url, bodyBytes, "admin-001")
			c.Params = gin.Params{{Key: "id", Value: eid}}

			handler := UpdateEnterpriseStatus(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")

			if tt.name == "企业不存在→404" || tt.name == "无效enterpriseID格式→404" {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

// =============================================================================
// TestGetEnterpriseHandler — 企业详情处理器
// =============================================================================

func TestGetEnterpriseHandler(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"

	tests := []struct {
		name           string
		enterpriseID   string
		mockSetup      func(mock sqlmock.Sqlmock)
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name:           "无效enterpriseID格式→404",
			enterpriseID:   "invalid!!",
			mockSetup:      func(mock sqlmock.Sqlmock) {},
			wantHTTPStatus: http.StatusNotFound,
			wantCode:       model.ErrCodeNotFound,
		},
		{
			name:         "企业不存在→404",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				})
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantHTTPStatus: http.StatusNotFound,
			wantCode:       model.ErrCodeNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			url := fmt.Sprintf("/api/platform/enterprises/%s", tt.enterpriseID)
			c, w := setupPlatformHandlerTest(t, "GET", url, nil)
			c.Params = gin.Params{{Key: "id", Value: tt.enterpriseID}}

			handler := GetEnterprise(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")

			if tt.name != "无效enterpriseID格式→404" {
				assert.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

// =============================================================================
// TestListEnterprisesHandler — 企业列表处理器
// =============================================================================

func TestListEnterprisesHandler(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	tests := []struct {
		name           string
		queryString    string
		mockSetup      func(mock sqlmock.Sqlmock)
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name:        "成功-无筛选参数",
			queryString: "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				}).AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
		{
			name:        "成功-带status筛选",
			queryString: "status=active",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("active").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				}).AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("active", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
		{
			name:        "成功-空结果",
			queryString: "status=archived",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("archived").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows([]string{
					"enterprise_id", "name", "tax_id", "industry", "status",
					"hosted_consultant_id", "created_at", "expired_at",
				})
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("archived", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
		{
			name:        "失败-DB错误→500",
			queryString: "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnError(errors.New("database connection lost"))
			},
			wantHTTPStatus: http.StatusInternalServerError,
			wantCode:       model.ErrCodeInternalServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			path := "/api/platform/enterprises"
			if tt.queryString != "" {
				path += "?" + tt.queryString
			}

			c, w := setupPlatformHandlerTest(t, "GET", path, nil)
			handler := ListEnterprises(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestPlatformMonitorHandler — 平台监控处理器
// =============================================================================

func TestPlatformMonitorHandler(t *testing.T) {
	tests := []struct {
		name           string
		mockSetup      func(mock sqlmock.Sqlmock)
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name: "成功-返回监控数据",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 企业统计查询
				statRows := sqlmock.NewRows([]string{"total", "active"}).AddRow(3, 2)
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnRows(statRows)

				// sumAllTenantUsers：查 enterprise_id 列表
				eidRows := sqlmock.NewRows([]string{"enterprise_id"}).
					AddRow("eid001").AddRow("eid002").AddRow("eid003")
				mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
					WillReturnRows(eidRows)

				// UNION ALL 统计
				mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(15))
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
		{
			name: "失败-DB错误→500",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnError(errors.New("database connection lost"))
			},
			wantHTTPStatus: http.StatusInternalServerError,
			wantCode:       model.ErrCodeInternalServer,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			c, w := setupPlatformHandlerTest(t, "GET", "/api/platform/monitor", nil)
			handler := PlatformMonitor(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestUpdatePlatformConfigHandler — 平台配置更新处理器
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称              | 请求体                    | 预期 httpStatus | 预期 code |
// |---------|------------------|--------------------------|----------------|----------|
// | TC-B4-01 | JSON格式错误      | 非合法 JSON               | 400            | 1001     |
// | TC-B4-02 | 有效debug级别     | logLevel="debug"          | 200            | 0        |
// | TC-B4-03 | 无效logLevel      | logLevel="fatal"          | 400            | 1001     |
// | TC-B4-04 | 空请求体           | logLevel=""               | 200            | 0        |

func TestUpdatePlatformConfigHandler(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	tests := []struct {
		name           string
		body           interface{}
		mockSetup      func(mock sqlmock.Sqlmock)
		wantHTTPStatus int
		wantCode       int
	}{
		{
			name:           "TC-B4-01-JSON格式错误",
			body:           "invalid json",
			mockSetup:      func(mock sqlmock.Sqlmock) {},
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeParamValidation,
		},
		{
			name: "TC-B4-02-有效debug级别",
			body: map[string]string{"logLevel": "debug"},
			mockSetup: func(mock sqlmock.Sqlmock) {
				// Upsert
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "debug").
					WillReturnResult(sqlmock.NewResult(1, 1))
				// GetAll
				cfgDesc := "日志级别"
				cfgRows := sqlmock.NewRows([]string{"config_key", "config_value", "description", "updated_at"}).
					AddRow("log_level", "debug", &cfgDesc, now)
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
		{
			name: "TC-B4-03-无效logLevel",
			body: map[string]string{"logLevel": "fatal"},
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 校验失败，不进行 DB 操作
			},
			wantHTTPStatus: http.StatusBadRequest,
			wantCode:       model.ErrCodeParamValidation,
		},
		{
			name: "TC-B4-04-空请求体(不更新)",
			body: map[string]string{},
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 不触发 Upsert，直接 GetAll（返回空列表）
				cfgRows := sqlmock.NewRows([]string{"config_key", "config_value", "description", "updated_at"})
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantHTTPStatus: http.StatusOK,
			wantCode:       model.SuccessCode,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newHandlerPlatformService(t)
			defer cleanup()
			tt.mockSetup(mock)

			var bodyBytes []byte
			switch v := tt.body.(type) {
			case string:
				bodyBytes = []byte(v)
			default:
				var err error
				bodyBytes, err = json.Marshal(v)
				require.NoError(t, err, "序列化请求体失败")
			}

			c, w := setupPlatformHandlerTest(t, "PUT", "/api/platform/config", bodyBytes)
			handler := UpdatePlatformConfig(svc)
			handler(c)

			assert.Equal(t, tt.wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
			resp := parseResponse(t, w)
			assert.Equal(t, tt.wantCode, resp.Code, "错误码不匹配")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestCreateEnterpriseHandler_Success — 入驻成功返回 201
// =============================================================================

func TestCreateEnterpriseHandler_Success(t *testing.T) {
	svc, mock, cleanup := newHandlerPlatformService(t)
	defer cleanup()

	// 完整成功路径的 mock（与 service 层 OnboardEnterprise 相同）
	mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
		WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
			AddRow("role").
			AddRow("casbin_rule").
			AddRow("user"))
	mock.ExpectExec("CREATE TABLE.*role.*LIKE").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("CREATE TABLE.*user.*LIKE").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectBegin()
	mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
		WithArgs("TAX001").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectExec("INSERT INTO.*enterprise").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO.*role SELECT").
		WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").
		WillReturnResult(sqlmock.NewResult(0, 5))
	mock.ExpectExec("INSERT INTO.*user.*account.*password_hash").
		WithArgs("admin", sqlmock.AnyArg(), "系统管理员", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec("INSERT INTO.*platform_operation_log").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	req := map[string]interface{}{
		"name":     "测试企业",
		"taxId":    "TAX001",
		"industry": "信息技术",
	}
	bodyBytes, _ := json.Marshal(req)

	c, w := setupPlatformHandlerTestWithUserID(t, "POST", "/api/platform/enterprises", bodyBytes, "admin-001")
	handler := CreateEnterprise(svc)
	handler(c)

	assert.Equal(t, http.StatusCreated, w.Code, "入驻成功应返回 201")
	resp := parseResponse(t, w)
	assert.Equal(t, model.SuccessCode, resp.Code, "成功时 code 应为 0")

	// 验证 data 中包含必要字段
	data, ok := resp.Data.(map[string]interface{})
	require.True(t, ok, "data 应为 map")
	assert.NotEmpty(t, data["enterpriseId"], "应包含 enterpriseId")
	assert.Equal(t, "admin", data["adminAccount"], "管理员账号应为 admin")
	assert.NotEmpty(t, data["adminPassword"], "应包含管理员密码")

	assert.NoError(t, mock.ExpectationsWereMet())
}

// =============================================================================
// TestUpdateEnterpriseStatusHandler_Success — 状态更新成功
// =============================================================================

func TestUpdateEnterpriseStatusHandler_Success(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"

	svc, mock, cleanup := newHandlerPlatformService(t)
	defer cleanup()

	// FindByID
	rows := sqlmock.NewRows([]string{
		"enterprise_id", "name", "tax_id", "industry", "status",
		"hosted_consultant_id", "created_at", "expired_at",
	}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil)
	mock.ExpectQuery("enterprise_id").
		WithArgs(validID, sqlmock.AnyArg()).
		WillReturnRows(rows)

	// Transaction
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
		WithArgs("suspended", validID, "active").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO.*platform_operation_log").
		WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	req := service.UpdateStatusRequest{Status: "suspended", Reason: "违规操作"}
	bodyBytes, _ := json.Marshal(req)

	url := fmt.Sprintf("/api/platform/enterprises/%s/status", validID)
	c, w := setupPlatformHandlerTestWithUserID(t, "PUT", url, bodyBytes, "admin-001")
	c.Params = gin.Params{{Key: "id", Value: validID}}

	handler := UpdateEnterpriseStatus(svc)
	handler(c)

	assert.Equal(t, http.StatusOK, w.Code, "更新成功应返回 200")
	resp := parseResponse(t, w)
	assert.Equal(t, model.SuccessCode, resp.Code, "成功时 code 应为 0")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// =============================================================================
// TestCreateEnterpriseHandler_ServiceTaxIDDuplicateError — service 层税号重复
// =============================================================================

func TestCreateEnterpriseHandler_ServiceTaxIDDuplicateError(t *testing.T) {
	svc, mock, cleanup := newHandlerPlatformService(t)
	defer cleanup()

	// DDL 步骤成功
	mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
		WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role"))
	mock.ExpectExec("CREATE TABLE.*role.*LIKE").
		WillReturnResult(sqlmock.NewResult(0, 0))

	// 事务：tax_id 已存在
	mock.ExpectBegin()
	mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
		WithArgs("TAX999").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectRollback()
	mock.ExpectExec("DROP DATABASE IF EXISTS").
		WillReturnResult(sqlmock.NewResult(0, 0))

	req := map[string]interface{}{
		"name":     "重复企业",
		"taxId":    "TAX999",
		"industry": "Finance",
	}
	bodyBytes, _ := json.Marshal(req)

	c, w := setupPlatformHandlerTestWithUserID(t, "POST", "/api/platform/enterprises", bodyBytes, "admin-001")
	handler := CreateEnterprise(svc)
	handler(c)

	assert.Equal(t, http.StatusBadRequest, w.Code, "税号重复应返回 400")
	resp := parseResponse(t, w)
	assert.Equal(t, model.ErrCodeTaxIDDuplicate, resp.Code, "错误码应为 3001")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// =============================================================================
// 测试辅助函数
// =============================================================================

// generateRuneStr 生成指定长度的中文 rune 字符串，用于超长字符串边界测试
func generateRuneStr(length int) string {
	result := make([]rune, length)
	r := '测'
	for i := 0; i < length; i++ {
		result[i] = r
	}
	return string(result)
}
