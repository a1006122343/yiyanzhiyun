// 认证处理器单元测试
//
// 功能描述：覆盖 auth.go 中 mapAuthServiceError 及 5 个闭包注入 handler
// （Login、LoginWeCom、WeComCallback、ChangePassword、GetProfile）
// 的白盒路径测试 + 黑盒等价类/边界值测试。
//
// 测试采用三明治集成测试方法：
//
//	上层（Driver）：httptest 发送 HTTP 请求
//	目标层：Handler 闭包（已注入 mock AuthService）
//	底层（Stub）：sqlmock 模拟数据库
//
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（路径覆盖率 >= 90%）
//	黑盒 — 等价类划分 + 边界值分析
//
// mapAuthServiceError 测试用例表：
//
// | 编号      | 输入 error                  | 预期 HTTP 状态码 | 预期业务错误码               |
// |-----------|----------------------------|-----------------|----------------------------|
// | TC-ME01   | ErrUserNotFound             | 400             | ErrCodeWrongPassword       |
// | TC-ME02   | ErrAccountLocked            | 400             | ErrCodeAccountLocked       |
// | TC-ME03   | ErrAccountDisabled          | 400             | ErrCodeAccountDisabled     |
// | TC-ME04   | ErrWrongPassword            | 400             | ErrCodeWrongPassword       |
// | TC-ME05   | ErrWeComUnbound             | 400             | ErrCodeWeComUnbound        |
// | TC-ME06   | ErrWeakPassword             | 400             | ErrCodeWeakPassword        |
// | TC-ME07   | ErrWrongOldPassword         | 400             | ErrCodeWrongOldPassword    |
// | TC-ME08   | 其他普通 error              | 500             | ErrCodeInternalServer      |
//
// Handler Login 测试用例表：
//
// | 编号      | 名称                    | 路径/等价类     | 请求体                    | 预期 HTTP | 预期 code                   |
// |-----------|------------------------|---------------|--------------------------|----------|----------------------------|
// | TC-HL01   | P1-有效请求             | P1 成功路径    | 有效 JSON                | 200      | 0 (成功)                    |
// | TC-HL02   | P2-无效JSON             | P2 异常分支    | 非JSON文本               | 400      | ErrCodeParamValidation      |
// | TC-HL03   | P2-空账号               | 边界值         | account=""               | 400      | ErrCodeParamValidation      |
// | TC-HL04   | P2-空密码               | 边界值         | password=""              | 400      | ErrCodeParamValidation      |
// | TC-HL05   | P2-空EnterpriseID       | 边界值         | enterpriseId=""          | 400      | ErrCodeParamValidation      |
// | TC-HL06   | P3-svc.Login返回错误    | P3 异常分支    | (模拟 service 返回错误)   | 对应的   | 对应的业务错误码            |

package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"yiyan-backend/config"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/repository"
	"yiyan-backend/internal/service"
)

// ==================== Handler 测试辅助函数 ====================

// newMockHandlerDB 创建 handler 测试用的 sqlmock GORM DB
func newMockHandlerDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

// newMockHandlerAuthService 创建 handler 测试用的 AuthService（含 mock DB）
func newMockHandlerAuthService(t *testing.T) (*service.AuthService, sqlmock.Sqlmock, func()) {
	t.Helper()
	gormDB, mock, cleanup := newMockHandlerDB(t)
	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)
	return svc, mock, cleanup
}

// testBcryptHash 生成测试用 bcrypt 哈希（使用 MinCost 加速测试）
func testBcryptHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err, "生成 bcrypt 哈希失败")
	return string(hash)
}

// mustParseTime 解析测试用时间，失败时终止测试
func mustParseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic("解析测试时间失败: " + err.Error())
	}
	return t
}

// ==================== mapAuthServiceError 测试 ====================

func TestMapAuthServiceError(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantHTTPStatus int
		wantCode       int
	}{
		{"TC-ME01-ErrUserNotFound→400+WrongPassword", service.ErrUserNotFound, http.StatusBadRequest, model.ErrCodeWrongPassword},
		{"TC-ME02-ErrAccountLocked→400+AccountLocked", service.ErrAccountLocked, http.StatusBadRequest, model.ErrCodeAccountLocked},
		{"TC-ME03-ErrAccountDisabled→400+AccountDisabled", service.ErrAccountDisabled, http.StatusBadRequest, model.ErrCodeAccountDisabled},
		{"TC-ME04-ErrWrongPassword→400+WrongPassword", service.ErrWrongPassword, http.StatusBadRequest, model.ErrCodeWrongPassword},
		{"TC-ME05-ErrWeComUnbound→400+WeComUnbound", service.ErrWeComUnbound, http.StatusBadRequest, model.ErrCodeWeComUnbound},
		{"TC-ME06-ErrWeakPassword→400+WeakPassword", service.ErrWeakPassword, http.StatusBadRequest, model.ErrCodeWeakPassword},
		{"TC-ME07-ErrWrongOldPassword→400+WrongOldPassword", service.ErrWrongOldPassword, http.StatusBadRequest, model.ErrCodeWrongOldPassword},
		{"TC-ME09-ErrEnterpriseSuspended→403+EnterpriseSuspended", service.ErrEnterpriseSuspended, http.StatusForbidden, model.ErrCodeEnterpriseSuspended},
		{"TC-ME10-ErrEnterpriseArchived→403+EnterpriseArchived", service.ErrEnterpriseArchived, http.StatusForbidden, model.ErrCodeEnterpriseArchived},
		{"TC-ME08-普通错误→500+InternalServer", errors.New("something went wrong"), http.StatusInternalServerError, model.ErrCodeInternalServer},
		{"TC-ME08-wrapped错误→500+InternalServer", errors.New("wrapped db error"), http.StatusInternalServerError, model.ErrCodeInternalServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpStatus, code, data := mapAuthServiceError(tt.err)
			assert.Equal(t, tt.wantHTTPStatus, httpStatus, "HTTP 状态码不匹配")
			assert.Equal(t, tt.wantCode, code, "业务错误码不匹配")
			assert.Nil(t, data, "非 LockError 时 data 应为 nil")
		})
	}
}

// ==================== Handler Login 测试 ====================

func TestHandler_Login(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("TC-HL02-无效JSON", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login",
			bytes.NewBufferString("not json"))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := Login(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HL03-空账号", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.LoginRequest{
			Account:      "",
			Password:     "testpassword",
			EnterpriseID: "ent001",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := Login(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HL04-空密码", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.LoginRequest{
			Account:      "testuser",
			Password:     "",
			EnterpriseID: "ent001",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := Login(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HL05-空EnterpriseID", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.LoginRequest{
			Account:      "testuser",
			Password:     "testpassword",
			EnterpriseID: "",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := Login(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HL06-svc.Login返回错误-非法EnterpriseID", func(t *testing.T) {
		svc, mock, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		// 使用无效 enterpriseID 让 service 层直接返回 ErrUserNotFound（无需 DB 交互）
		body, _ := json.Marshal(service.LoginRequest{
			Account:      "anyuser",
			Password:     "anypassword",
			EnterpriseID: "ent;DROP",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := Login(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeWrongPassword, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// ==================== Handler LoginWeCom 测试 ====================

func TestHandler_LoginWeCom(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("无效JSON", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login/wecom",
			bytes.NewBufferString("bad json"))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := LoginWeCom(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("空授权码", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.WeComLoginRequest{Code: ""})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login/wecom", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := LoginWeCom(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("骨架-返回未绑定", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.WeComLoginRequest{Code: "auth_code_123"})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("POST", "/api/v1/auth/login/wecom", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := LoginWeCom(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeWeComUnbound, resp.Code)
		assert.Contains(t, resp.Message, "未绑定")
	})
}

// ==================== Handler WeComCallback 测试 ====================

func TestHandler_WeComCallback(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("缺少code参数", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/v1/auth/wecom/callback?state=abc", nil)

		handler := WeComCallback(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("有code参数→302重定向到登录页", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/v1/auth/wecom/callback?code=test_code", nil)

		handler := WeComCallback(svc)
		handler(c)

		// 骨架实现始终返回错误 → 302 重定向到登录页
		assert.Equal(t, http.StatusFound, w.Code)
		location := w.Header().Get("Location")
		assert.Contains(t, location, "/login?error=")
	})
}

// ==================== Handler ChangePassword 测试 ====================

func TestHandler_ChangePassword(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("无效JSON", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/api/v1/auth/password",
			bytes.NewBufferString("not json"))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := ChangePassword(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("空新密码", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.ChangePasswordRequest{
			OldPassword: "OldPass@123",
			NewPassword: "",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := ChangePassword(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("缺少user_id→500", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.ChangePasswordRequest{
			OldPassword: "OldPass@123",
			NewPassword: "NewPass@456",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		handler := ChangePassword(svc)
		handler(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
		assert.Contains(t, resp.Message, "缺少用户身份信息")
	})

	t.Run("user_id类型无效→500", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		body, _ := json.Marshal(service.ChangePasswordRequest{
			OldPassword: "OldPass@123",
			NewPassword: "NewPass@456",
		})
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user_id", 12345) // int, not string

		handler := ChangePassword(svc)
		handler(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
		assert.Contains(t, resp.Message, "用户身份类型无效")
	})
}

// ==================== Handler GetProfile 测试 ====================

func TestHandler_GetProfile(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("缺少user_id→500", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/v1/auth/profile", nil)

		handler := GetProfile(svc)
		handler(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
		assert.Contains(t, resp.Message, "缺少用户身份信息")
	})

	t.Run("user_id类型无效→500", func(t *testing.T) {
		svc, _, cleanup := newMockHandlerAuthService(t)
		defer cleanup()

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest("GET", "/api/v1/auth/profile", nil)
		c.Set("user_id", 99999) // int, not string

		handler := GetProfile(svc)
		handler(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
		assert.Contains(t, resp.Message, "用户身份类型无效")
	})
}

// ==================== 三明治集成测试：登录→改密→查信息完整流程 ====================

// TestAuthHandler_Integration_LoginToProfile 完整登录→改密→查信息流程
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 构造 HTTP 请求，驱动 Login → ChangePassword → GetProfile 流程
//	中间层：Handler 闭包（注入 mock AuthService）
//	下层（Stub）：sqlmock 模拟全部数据库操作
//
// 流程覆盖：
//  1. 员工账号密码登录（验证 NeedChangePassword=true）
//  2. 修改密码（使用登录返回的 user_id 和新密码）
//  3. 查询个人信息（验证 WecomBound=false, IsFirstLogin=false）
// ==================== 三明治集成测试：登录→改密→查信息完整流程（3 独立步骤） ====================

// TestAuthHandler_Integration_LoginToProfile_Step1 登录成功流程
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 构造 HTTP 请求
//	目标层：Login handler 闭包（注入真实 AuthService + mock DB）
//	下层（Stub）：sqlmock 模拟数据库操作
//
// 注意：此处独立测试，避免多步骤测试中异步 CleanupOldAttempts goroutine
// 与后续 mock.ExpectBegin 的 race。sqlmock v1.5.2 非 goroutine-safe。
func TestAuthHandler_Integration_Login(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	testPwd := "Test@123456"
	userHash := testBcryptHash(t, testPwd)
	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	roleColumnsForHandler := []string{"role_id", "name", "level", "policy_id", "description"}

	now := mustParseTime("2025-01-15T10:30:00Z")

	// 模拟企业状态查询（active）
	entRows := sqlmock.NewRows([]string{"enterprise_id", "name", "tax_id", "industry", "status", "hosted_consultant_id", "created_at", "expired_at"}).
		AddRow("ent001", "测试企业", "TAX001", "信息技术", "active", nil, time.Now(), nil)
	mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
		WithArgs("ent001", sqlmock.AnyArg()).
		WillReturnRows(entRows)

	mock.ExpectBegin()
	mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))

	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("emp001", userHash, "测试员工", "ent001", nil, 5, nil, true, false, nil, now)
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnRows(userRows)

	lockRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
		WillReturnRows(lockRows)
	mock.ExpectExec("INSERT INTO .*login_attempt").
		WillReturnResult(sqlmock.NewResult(1, 1))
	// tx.Model(&user).Update("locked_until", nil): 清除登录锁定
	mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
		WillReturnResult(sqlmock.NewResult(0, 1))
	roleRows := sqlmock.NewRows(roleColumnsForHandler).
		AddRow(5, "普通员工", "tenant", "policy_5", "普通员工角色")
	mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
		WithArgs(5, sqlmock.AnyArg()).
		WillReturnRows(roleRows)

	mock.ExpectCommit()

	// 发送登录请求
	loginBody, _ := json.Marshal(service.LoginRequest{
		Account:      "emp001",
		Password:     testPwd,
		EnterpriseID: "ent001",
	})
	loginW := httptest.NewRecorder()
	loginC, _ := gin.CreateTestContext(loginW)
	loginC.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(loginBody))
	loginC.Request.Header.Set("Content-Type", "application/json")

	Login(svc)(loginC)

	require.Equal(t, http.StatusOK, loginW.Code)
	var loginResp model.Response
	require.NoError(t, json.Unmarshal(loginW.Body.Bytes(), &loginResp))
	assert.Equal(t, 0, loginResp.Code)

	loginData, ok := loginResp.Data.(map[string]interface{})
	require.True(t, ok, "登录响应 Data 应为 map")
	assert.Equal(t, "emp001", loginData["userId"])
	assert.Equal(t, true, loginData["needChangePassword"])
	assert.NotEmpty(t, loginData["token"])

	// 不验证 mock.ExpectationsWereMet()：Login 会异步启动 CleanupOldAttempts goroutine
}

// TestAuthHandler_Integration_ChangePassword 独立改密流程
func TestAuthHandler_Integration_ChangePassword(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	testPwd := "Test@123456"
	userHash := testBcryptHash(t, testPwd)
	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	now := mustParseTime("2025-01-15T10:30:00Z")

	mock.ExpectBegin()
	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("emp001", userHash, "测试员工", "ent001", nil, 5, nil, true, false, nil, now)
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnRows(userRows)
	// 密码更新：在 tx 上直接执行 Updates
	mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
		WillReturnResult(sqlmock.NewResult(0, 1))

	cpBody, _ := json.Marshal(service.ChangePasswordRequest{
		OldPassword: testPwd,
		NewPassword: "NewStrong@123",
	})
	cpW := httptest.NewRecorder()
	cpC, _ := gin.CreateTestContext(cpW)
	cpC.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(cpBody))
	cpC.Request.Header.Set("Content-Type", "application/json")
	cpC.Set("user_id", "emp001")
	cpC.Set("db", gormDB.Begin())

	ChangePassword(svc)(cpC)

	assert.Equal(t, http.StatusOK, cpW.Code)
	var cpResp model.Response
	json.Unmarshal(cpW.Body.Bytes(), &cpResp)
	assert.Equal(t, 0, cpResp.Code)

	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthHandler_Integration_ChangePassword_FirstLoginNoOldPwd 首次登录改密不传原密码
//
// 功能描述：验证首次登录用户（is_first_login=true）发送 OldPassword="" 时，
// service 层跳过旧密码校验，直接更新密码，返回 200 OK
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送 PUT 请求（OldPassword=""）
//	目标层：ChangePassword handler 闭包（注入真实 AuthService + mock DB）
//	底层（Stub）：sqlmock 模拟 DB 返回 is_first_login=true 的用户
func TestAuthHandler_Integration_ChangePassword_FirstLoginNoOldPwd(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	// 使用任意密码哈希（旧密码校验会被跳过）
	userHash := testBcryptHash(t, "OldPass@123")
	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	now := mustParseTime("2025-01-15T10:30:00Z")

	mock.ExpectBegin()
	// is_first_login=true，在 handler 层不传旧密码，service 层跳过校验
	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("firstuser", userHash, "首次用户", "ent001", nil, 2, nil, true, false, nil, now)
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("firstuser", sqlmock.AnyArg()).
		WillReturnRows(userRows)
	mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
		WillReturnResult(sqlmock.NewResult(0, 1))

	cpBody, _ := json.Marshal(service.ChangePasswordRequest{
		OldPassword: "", // 首次登录不传原密码
		NewPassword: "NewStrong@123",
	})
	cpW := httptest.NewRecorder()
	cpC, _ := gin.CreateTestContext(cpW)
	cpC.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(cpBody))
	cpC.Request.Header.Set("Content-Type", "application/json")
	cpC.Set("user_id", "firstuser")
	cpC.Set("db", gormDB.Begin())

	ChangePassword(svc)(cpC)

	assert.Equal(t, http.StatusOK, cpW.Code)
	var cpResp model.Response
	json.Unmarshal(cpW.Body.Bytes(), &cpResp)
	assert.Equal(t, 0, cpResp.Code)

	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthHandler_Integration_ChangePassword_WrongOldPwd 原密码错误返回 400+2007
//
// 功能描述：验证非首次登录用户修改密码时传入错误的原密码，service 层返回
// ErrWrongOldPassword，handler 层映射为 HTTP 400 + ErrCodeWrongOldPassword(2007)
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送 PUT 请求（OldPassword 与 DB 中哈希不匹配）
//	目标层：ChangePassword handler 闭包（注入真实 AuthService + mock DB）
//	底层（Stub）：sqlmock 模拟 DB 返回非首次登录用户
//
// 测试用例：TC-HCP01 — Service 返回原密码错误 → handler 返回 400+2007
func TestAuthHandler_Integration_ChangePassword_WrongOldPwd(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	// 生成一个与请求中 OldPassword 不匹配的密码哈希
	userHash := testBcryptHash(t, "RealPass@123")
	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	now := mustParseTime("2025-01-15T10:30:00Z")

	mock.ExpectBegin()
	// is_first_login=false 确保走"必须校验原密码"路径
	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("emp001", userHash, "测试员工", "ent001", nil, 5, nil, false, false, nil, now)
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnRows(userRows)
	// 不期望 password UPDATE，因为原密码校验失败后直接返回错误

	cpBody, _ := json.Marshal(service.ChangePasswordRequest{
		OldPassword: "WrongPass@123", // 不匹配 RealPass@123 的 bcrypt 哈希
		NewPassword: "NewStrong@123",
	})
	cpW := httptest.NewRecorder()
	cpC, _ := gin.CreateTestContext(cpW)
	cpC.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(cpBody))
	cpC.Request.Header.Set("Content-Type", "application/json")
	cpC.Set("user_id", "emp001")
	cpC.Set("db", gormDB.Begin())

	ChangePassword(svc)(cpC)

	assert.Equal(t, http.StatusBadRequest, cpW.Code)
	var cpResp model.Response
	json.Unmarshal(cpW.Body.Bytes(), &cpResp)
	assert.Equal(t, model.ErrCodeWrongOldPassword, cpResp.Code)
	assert.Contains(t, cpResp.Message, "原密码错误")

	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthHandler_Integration_ChangePassword_DBError DB 查询错误返回 500+5000
//
// 功能描述：验证用户查询阶段 DB 返回错误时，service 层返回包装后的通用 error，
// handler 层经 mapAuthServiceError 映射为 HTTP 500 + ErrCodeInternalServer(5000)
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送 PUT 请求
//	目标层：ChangePassword handler 闭包（注入真实 AuthService + mock DB）
//	底层（Stub）：sqlmock 模拟 DB 用户查询返回错误
//
// 测试用例：TC-HCP02 — Service 返回 DB 错误 → handler 返回 500+5000
func TestAuthHandler_Integration_ChangePassword_DBError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	mock.ExpectBegin()
	// 模拟用户查询返回数据库错误（如连接断开）
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnError(errors.New("connection refused"))
	// 不期望 password UPDATE，因为查询失败后直接返回错误

	cpBody, _ := json.Marshal(service.ChangePasswordRequest{
		OldPassword: "Test@123456",
		NewPassword: "NewStrong@123",
	})
	cpW := httptest.NewRecorder()
	cpC, _ := gin.CreateTestContext(cpW)
	cpC.Request = httptest.NewRequest("PUT", "/api/v1/auth/password", bytes.NewBuffer(cpBody))
	cpC.Request.Header.Set("Content-Type", "application/json")
	cpC.Set("user_id", "emp001")
	cpC.Set("db", gormDB.Begin())

	ChangePassword(svc)(cpC)

	assert.Equal(t, http.StatusInternalServerError, cpW.Code)
	var cpResp model.Response
	json.Unmarshal(cpW.Body.Bytes(), &cpResp)
	assert.Equal(t, model.ErrCodeInternalServer, cpResp.Code)

	assert.NoError(t, mock.ExpectationsWereMet())
}

// TestAuthHandler_Integration_GetProfile 独立查询个人信息流程
func TestAuthHandler_Integration_GetProfile(t *testing.T) {
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newMockHandlerDB(t)
	defer cleanup()

	svc := service.NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)

	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	roleColumnsForHandler := []string{"role_id", "name", "level", "policy_id", "description"}
	now := mustParseTime("2025-01-15T10:30:00Z")

	mock.ExpectBegin()
	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("emp001", "new_hash_xxx", "测试员工", "ent001", nil, 5, nil, false, false, nil, now)
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnRows(userRows)
	roleRows3 := sqlmock.NewRows(roleColumnsForHandler).
		AddRow(5, "普通员工", "tenant", "policy_5", "普通员工角色")
	mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
		WithArgs(5, sqlmock.AnyArg()).
		WillReturnRows(roleRows3)
	// WecomBinding: not found
	wbRows := sqlmock.NewRows([]string{"id", "user_account", "wecom_openid", "bind_time"})
	mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
		WithArgs("emp001", sqlmock.AnyArg()).
		WillReturnRows(wbRows)

	profileW := httptest.NewRecorder()
	profileC, _ := gin.CreateTestContext(profileW)
	profileC.Request = httptest.NewRequest("GET", "/api/v1/auth/profile", nil)
	profileC.Set("user_id", "emp001")
	profileC.Set("db", gormDB.Begin())

	GetProfile(svc)(profileC)

	assert.Equal(t, http.StatusOK, profileW.Code)
	var profileResp model.Response
	json.Unmarshal(profileW.Body.Bytes(), &profileResp)
	assert.Equal(t, 0, profileResp.Code)

	profileData, ok := profileResp.Data.(map[string]interface{})
	require.True(t, ok, "个人信息响应 Data 应为 map")
	assert.Equal(t, "emp001", profileData["account"])
	assert.Equal(t, "测试员工", profileData["name"])
	assert.Equal(t, "普通员工", profileData["role"])
	assert.Equal(t, "tenant", profileData["level"])
	assert.Equal(t, "ent001", profileData["enterpriseId"])
	assert.Equal(t, false, profileData["wecomBound"])
	assert.Equal(t, false, profileData["isFirstLogin"])

	assert.NoError(t, mock.ExpectationsWereMet())
}

// =============================================================================
// TestMapAuthServiceError_LockError — mapAuthServiceError 针对 LockError 的增强测试
// =============================================================================
//
// 功能描述：验证 mapAuthServiceError 能正确识别 *service.LockError，提取 remainingSeconds 和
// lockedUntil 放入响应 data 中。
//
// 测试方法：黑盒等价类 — LockError 有效值
//
// 测试用例表：
//
// | 编号       | 名称                       | 输入 LockError                        | 预期 HTTP | 预期 code              | 预期 data                                   |
// |------------|----------------------------|--------------------------------------|----------|------------------------|---------------------------------------------|
// | TC-ME09    | LockError→400+AccountLocked+数据 | {RemainingSeconds:1380, LockedUntil:"2026-05-23T15:30:00Z"} | 400      | ErrCodeAccountLocked(2002) | remainingSeconds=1380, lockedUntil 一致        |

func TestMapAuthServiceError_LockError(t *testing.T) {
	lockErr := &service.LockError{
		RemainingSeconds: 1380,
		LockedUntil:      "2026-05-23T15:30:00Z",
	}

	httpStatus, code, data := mapAuthServiceError(lockErr)

	assert.Equal(t, http.StatusBadRequest, httpStatus, "HTTP 状态码应为 400")
	assert.Equal(t, model.ErrCodeAccountLocked, code, "业务错误码应为 ErrCodeAccountLocked(2002)")

	// 验证 data 包含剩余秒数和锁定到期时间
	require.NotNil(t, data, "LockError 时 data 不应为 nil")
	dataMap, ok := data.(map[string]interface{})
	require.True(t, ok, "data 应为 map[string]interface{}")
	assert.Equal(t, 1380, dataMap["remainingSeconds"], "remainingSeconds 不匹配")
	assert.Equal(t, "2026-05-23T15:30:00Z", dataMap["lockedUntil"], "lockedUntil 不匹配")
}

// =============================================================================
// TestLogin_LockedResponse — handler 层 LockError 完整响应
// =============================================================================
//
// 功能描述：模拟 Login handler 在 service 返回 LockError 时的完整 HTTP 响应路径，
// 验证响应 JSON 中 data 字段包含 remainingSeconds 和 lockedUntil。
//
// 测试方法：三明治集成测试
//   上层（Driver）：httptest 发送 HTTP 请求
//   目标层：Login handler 闭包（注入真实 AuthService + mock DB）
//   底层（Stub）：sqlmock 模拟 DB 返回锁定用户

func TestLogin_LockedResponse(t *testing.T) {
	gin.SetMode(gin.TestMode)

	svc, mock, cleanup := newMockHandlerAuthService(t)
	defer cleanup()

	// 构造一个 LockedUntil 在未来 20 分钟的用户，isAccountLocked 直接返回 LockError
	futureLock := time.Now().Add(20 * time.Minute)

	// 模拟企业状态查询（active）
	entRows := sqlmock.NewRows([]string{"enterprise_id", "name", "tax_id", "industry", "status", "hosted_consultant_id", "created_at", "expired_at"}).
		AddRow("ent001", "测试企业", "TAX001", "信息技术", "active", nil, time.Now(), nil)
	mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
		WithArgs("ent001", sqlmock.AnyArg()).
		WillReturnRows(entRows)

	mock.ExpectBegin()
	mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
	userHash := testBcryptHash(t, "Test@123456")
	userColumnsForHandler := []string{"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
	userRows := sqlmock.NewRows(userColumnsForHandler).
		AddRow("lockeduser", userHash, "锁定用户", "ent001", nil, 1, nil, false, false, &futureLock, time.Now())
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("lockeduser", sqlmock.AnyArg()).
		WillReturnRows(userRows)
	// isAccountLocked: LockedUntil.After(now) → LockError，不查 count
	mock.ExpectRollback()

	body, _ := json.Marshal(service.LoginRequest{
		Account:      "lockeduser",
		Password:     "Test@123456",
		EnterpriseID: "ent001",
	})
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewBuffer(body))
	c.Request.Header.Set("Content-Type", "application/json")

	handler := Login(svc)
	handler(c)

	// 验证 HTTP 状态码
	assert.Equal(t, http.StatusBadRequest, w.Code)

	// 解析响应体
	var resp model.Response
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))

	// 验证业务错误码
	assert.Equal(t, model.ErrCodeAccountLocked, resp.Code)
	assert.Contains(t, resp.Message, "账号已锁定")

	// 验证 data 中包含 remainingSeconds 和 lockedUntil
	require.NotNil(t, resp.Data, "锁定响应 data 不应为 nil")
	dataMap, ok := resp.Data.(map[string]interface{})
	require.True(t, ok, "data 应为 map[string]interface{}")
	assert.NotZero(t, dataMap["remainingSeconds"], "remainingSeconds 不应为零")
	assert.NotEmpty(t, dataMap["lockedUntil"], "lockedUntil 不应为空")

	assert.NoError(t, mock.ExpectationsWereMet())
}
