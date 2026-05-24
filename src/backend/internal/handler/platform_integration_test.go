// 平台管理集成测试
//
// 功能描述：通过构造完整 Gin 引擎 + 注册路由 + httptest 请求，验证 6 个平台端点的
// 端到端行为（HTTP 请求 → 路由 → 中间件逻辑 → Handler → Service → Mock DB）
//
// 作者：易研智云团队
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送真实 HTTP 请求
//	目标层：Platform Handler（闭包）+ PlatformService + Repository（全部真实代码）
//	底层（Stub）：sqlmock 模拟 MySQL 数据库
//
// 测试用例表（按端点分组）：
//
//	POST /platform/enterprises        — TC-I01 入驻成功, TC-I02 税号重复, TC-I03 参数校验
//	GET  /platform/enterprises        — TC-I04 列表查询, TC-I05 带筛选, TC-I06 DB错误
//	GET  /platform/enterprises/:id    — TC-I07 企业存在, TC-I08 企业不存在, TC-I09 无效ID
//	PUT  /platform/enterprises/:id/status — TC-I10 状态变更, TC-I11 无效状态, TC-I12 企业不存在
//	GET  /platform/monitor           — TC-I13 正常监控, TC-I14 DB错误
//	PUT  /platform/config            — TC-I15 设置debug, TC-I16 无效level, TC-I17 空请求
package handler

import (
	"bytes"
	"encoding/json"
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

// ==================== 集成测试辅助函数 ====================

// setupPlatformIntegrationRouter 创建集成测试用 Gin 引擎并注册所有平台路由
//
// 功能描述：手动构建 Gin 引擎并注册 6 个平台端点（绑定 Auth+Level 中间件的简化版 JWT 逻辑）。
// 测试中使用预置 user_id/level/role 上下文值模拟已验证身份。
func setupPlatformIntegrationRouter(t *testing.T, svc *service.PlatformService) (*gin.Engine, sqlmock.Sqlmock) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// 注入 user_id 的简化中间件（模拟 AuthMiddleware 已完成 JWT 校验）
	r.Use(func(c *gin.Context) {
		userID := c.GetHeader("X-Test-User-ID")
		if userID == "" {
			userID = "admin-001"
		}
		c.Set("user_id", userID)
		c.Set("role", "R0")
		c.Set("level", "platform")
		c.Next()
	})

	platform := r.Group("/api/v1/platform")
	{
		platform.POST("/enterprises", CreateEnterprise(svc))
		platform.GET("/enterprises", ListEnterprises(svc))
		platform.GET("/enterprises/:id", GetEnterprise(svc))
		platform.PUT("/enterprises/:id/status", UpdateEnterpriseStatus(svc))
		platform.GET("/monitor", PlatformMonitor(svc))
		platform.PUT("/config", UpdatePlatformConfig(svc))
	}

	// sqlmock 从 svc 中无法直接获取，所以需要独立创建并注入
	// 这里我们直接返回 r，mock 由调用方管理
	return r, nil
}

// newIntegrationMockDB 创建 sqlmock GORM DB（集成测试用）
func newIntegrationMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err, "创建 sqlmock 失败")

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err, "创建 GORM DB 失败")

	return gormDB, mock, func() { sqlDB.Close() }
}

// integrationAssertResponse 断言集成测试的 JSON 响应
func integrationAssertResponse(t *testing.T, w *httptest.ResponseRecorder, wantCode int, wantHTTPStatus int) model.Response {
	t.Helper()
	assert.Equal(t, wantHTTPStatus, w.Code, "HTTP 状态码不匹配")
	var resp model.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err, "JSON 解析失败")
	assert.Equal(t, wantCode, resp.Code, "错误码不匹配")
	return resp
}

// =============================================================================
// POST /api/v1/platform/enterprises — 企业入驻集成测试
// =============================================================================

func TestCreateEnterpriseIntegration(t *testing.T) {
	t.Run("TC-I01-入驻成功返回201", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		// DDL 步骤
		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
				AddRow("role").AddRow("casbin_rule").AddRow("user"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*user.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))

		// 事务
		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
			WithArgs("TAX001").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("INSERT INTO.*enterprise").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*role SELECT").WillReturnResult(sqlmock.NewResult(0, 9))
		mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").WillReturnResult(sqlmock.NewResult(0, 20))
		mock.ExpectExec("INSERT INTO.*user.*account.*password_hash").
			WithArgs("admin", sqlmock.AnyArg(), "系统管理员", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{
			"name": "测试企业", "taxId": "TAX001", "industry": "信息技术",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/platform/enterprises", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.SuccessCode, resp.Code)
		data := resp.Data.(map[string]interface{})
		assert.NotEmpty(t, data["enterpriseId"])
		assert.Equal(t, "admin", data["adminAccount"])
		assert.NotEmpty(t, data["adminPassword"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I02-税号重复返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))

		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
			WithArgs("TAX999").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectRollback()
		mock.ExpectExec("DROP DATABASE IF EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{
			"name": "重复企业", "taxId": "TAX999", "industry": "Finance",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/platform/enterprises", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeTaxIDDuplicate, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I03-参数校验失败返回400", func(t *testing.T) {
		gormDB, _, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{
			"name": "", "taxId": "TAX001", "industry": "IT",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/platform/enterprises", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
	})
}

// =============================================================================
// GET /api/v1/platform/enterprises — 企业列表集成测试
// =============================================================================

func TestListEnterprisesIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-I04-无筛选返回列表", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).
				AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil).
				AddRow("ent002", "企业B", "TAX002", "Finance", "active", nil, now, nil))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises?page=1&page_size=20", nil)
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(2), data["total"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I05-带status筛选", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
			WithArgs("archived").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
			WithArgs("archived", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow("ent003", "企业C", "TAX003", "IT", "archived", nil, now, nil))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises?status=archived", nil)
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(1), data["total"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I06-DB错误返回500", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnError(fmt.Errorf("connection refused"))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeInternalServer, http.StatusInternalServerError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// GET /api/v1/platform/enterprises/:id — 企业详情集成测试
// =============================================================================

func TestGetEnterpriseIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-I07-企业存在返回详情", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		// FindByID
		mock.ExpectQuery("enterprise_id").
			WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))

		// countActiveUsers
		mock.ExpectQuery("COUNT\\(DISTINCT user_account\\).*login_attempt").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

		// countDataRows (information_schema — 参数化查询)
		mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\).*information_schema.TABLES.*TABLE_SCHEMA").
			WithArgs("tenant_" + validID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(12000))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises/"+validID, nil)
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, validID, data["enterpriseId"])
		assert.Equal(t, float64(5), data["activeUsers"])
		assert.Equal(t, float64(12000), data["dataRows"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I08-企业不存在返回404", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").
			WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises/"+validID, nil)
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I09-无效ID格式返回404", func(t *testing.T) {
		gormDB, _, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises/invalid!!", nil)
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
	})
}

// =============================================================================
// PUT /api/v1/platform/enterprises/:id/status — 状态变更集成测试
// =============================================================================

func TestUpdateEnterpriseStatusIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-I10-active改为suspended成功", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		// FindByID
		mock.ExpectQuery("enterprise_id").
			WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))

		// Transaction
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
			WithArgs("suspended", validID, "active").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{"status": "suspended", "reason": "违规"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/enterprises/"+validID+"/status", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I11-无效状态值返回400", func(t *testing.T) {
		gormDB, _, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{"status": "deleted"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/enterprises/"+validID+"/status", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
	})

	t.Run("TC-I12-企业不存在返回404", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").
			WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{"status": "suspended"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/enterprises/"+validID+"/status", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// GET /api/v1/platform/monitor — 平台监控集成测试
// =============================================================================

func TestPlatformMonitorIntegration(t *testing.T) {
	t.Run("TC-I13-正常返回监控数据", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"total", "active"}).AddRow(5, 3))

		mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"enterprise_id"}).
				AddRow("eid001").AddRow("eid002").AddRow("eid003").AddRow("eid004").AddRow("eid005"))

		mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(42))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/monitor", nil)
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(5), data["totalEnterprises"])
		assert.Equal(t, float64(3), data["activeEnterprises"])
		assert.Equal(t, float64(42), data["totalUsers"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I14-DB错误返回500", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnError(fmt.Errorf("database unavailable"))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/monitor", nil)
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeInternalServer, http.StatusInternalServerError)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// PUT /api/v1/platform/config — 平台配置集成测试
// =============================================================================

func TestUpdatePlatformConfigIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	cfgDesc := "日志级别"

	t.Run("TC-I15-设置debug级别成功", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
			WithArgs("log_level", "debug").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT \\* FROM .*platform_config").
			WillReturnRows(sqlmock.NewRows([]string{"config_key", "config_value", "description", "updated_at"}).
				AddRow("log_level", "debug", &cfgDesc, now))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{"logLevel": "debug"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, "debug", data["logLevel"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-I16-无效logLevel返回400", func(t *testing.T) {
		gormDB, _, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{"logLevel": "fatal"})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		integrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
	})

	t.Run("TC-I17-空请求体返回当前配置", func(t *testing.T) {
		gormDB, mock, cleanup := newIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewPlatformService(gormDB)

		mock.ExpectQuery("SELECT \\* FROM .*platform_config").
			WillReturnRows(sqlmock.NewRows([]string{"config_key", "config_value", "description", "updated_at"}).
				AddRow("log_level", "info", &cfgDesc, now))

		r, _ := setupPlatformIntegrationRouter(t, svc)

		body, _ := json.Marshal(map[string]string{})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/platform/config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)

		resp := integrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, "info", data["logLevel"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
