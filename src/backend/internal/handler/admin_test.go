// 系统管理处理器单元测试
//
// 功能描述：覆盖 admin.go 中 mapUserServiceError 及 4 个闭包注入 handler
// （CreateUser、ListUsers、UpdateUser、DisableUser）的白盒路径测试 + 黑盒等价类/边界值测试。
//
// 测试采用三明治集成测试方法：
//
//	上层（Driver）：httptest 发送 HTTP 请求
//	目标层：Handler 闭包（已注入 UserService + mock DB）
//	底层（Stub）：sqlmock 模拟数据库
//
// 作者：易研智云团队
//
// mapUserServiceError 测试用例表：
//
// | 编号      | 输入 error                  | 预期 HTTP 状态码 | 预期业务错误码               |
// |-----------|----------------------------|-----------------|----------------------------|
// | TC-ME01   | ErrAccountExists            | 400             | ErrCodeAccountExists       |
// | TC-ME02   | ErrRoleNotFound             | 400             | ErrCodeRoleNotFound        |
// | TC-ME03   | ErrInvalidRole              | 400             | ErrCodeInvalidRole         |
// | TC-ME04   | ErrCannotDisableSelf        | 400             | ErrCodeCannotDisableR5Admin |$
// | TC-ME05   | ErrCannotDisableR5Admin     | 400             | ErrCodeCannotDisableR5Admin |
// | TC-ME06   | ErrUserNotFound             | 400             | ErrCodeUserNotFound        |
// | TC-ME07   | ErrInvalidStatus            | 400             | ErrCodeParamValidation     |
// | TC-ME08   | ErrWeakPassword             | 400             | ErrCodeWeakPassword        |
// | TC-ME09   | 其他普通 error              | 500             | ErrCodeInternalServer      |
//
// Handler CreateUser 测试用例表：
//
// | 编号      | 名称                    | 预期 HTTP | 预期 code               |
// |-----------|------------------------|----------|--------------------------|
// | TC-HC01   | P1-成功 201             | 201      | 0 (成功)                |
// | TC-HC02   | P2-无效JSON             | 400      | ErrCodeParamValidation   |
// | TC-HC03   | P2-缺少必填字段         | 400      | ErrCodeParamValidation   |
// | TC-HC04   | P2-账号已存在           | 400      | ErrCodeAccountExists      |
//
// Handler ListUsers 测试用例表：
//
// | 编号      | 名称                    | 预期 HTTP | 预期 code               |
// |-----------|------------------------|----------|--------------------------|
// | TC-HL01   | P1-默认分页             | 200      | 0 (成功)                |
// | TC-HL02   | P2-无效 page 参数       | 200      | 0（使用默认值）          |
// | TC-HL03   | P2-查询错误             | 500      | ErrCodeInternalServer     |
//
// Handler UpdateUser 测试用例表：
//
// | 编号      | 名称                    | 预期 HTTP | 预期 code               |
// |-----------|------------------------|----------|--------------------------|
// | TC-HU01   | P1-更新成功             | 200      | 0 (成功)                |
// | TC-HU02   | P2-无字段更新           | 400      | ErrCodeParamValidation   |
// | TC-HU03   | P2-无效JSON             | 400      | ErrCodeParamValidation   |
// | TC-HU04   | P2-用户不存在           | 400      | ErrCodeUserNotFound       |
// | TC-HU05   | P2-缺少账号参数         | 400      | ErrCodeParamValidation    |
// | TC-HU06   | P2-角色不存在(roleID)   | 400      | ErrCodeRoleNotFound       |
// | TC-HU07   | P2-分配平台级角色       | 400      | ErrCodeInvalidRole         |
//
// Handler DisableUser 测试用例表：
//
// | 编号      | 名称                    | 预期 HTTP | 预期 code               |
// |-----------|------------------------|----------|--------------------------|
// | TC-HD01   | P1-禁用成功             | 200      | 0 (成功)                |
// | TC-HD02   | P1-启用成功             | 200      | 0 (成功)                |
// | TC-HD03   | P2-缺少 isDisabled      | 400      | ErrCodeParamValidation   |
// | TC-HD04   | P2-无效JSON             | 400      | ErrCodeParamValidation   |
// | TC-HD05   | P2-不能禁用自己         | 400      | ErrCodeCannotDisableSelf  |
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
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// ==================== Handler 测试辅助函数 ====================

// newAdminMockHandlerDB 创建 admin handler 测试用的 sqlmock GORM DB，
// 设置 SkipDefaultTransaction=true，因为 UserService 不使用显式事务
func newAdminMockHandlerDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("创建 GORM DB 失败: %v", err)
	}

	return gormDB, mock, func() { sqlDB.Close() }
}

// setupAdminTestContext 创建测试用的 Gin Context（已注入 user_id, enterprise_id, db）
func setupAdminTestContext(t *testing.T, method, path string, body []byte) (*gin.Context, *httptest.ResponseRecorder, sqlmock.Sqlmock, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	gormDB, mock, cleanup := newAdminMockHandlerDB(t)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, bytes.NewBuffer(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "admin-001")
	c.Set("enterprise_id", "ent001")
	c.Set("db", gormDB)

	return c, w, mock, cleanup
}

// adminUserColumns 返回 User 表 GORM 列名（handler 测试用）
func adminUserColumns() []string {
	return []string{"account", "password_hash", "name", "enterprise_id", "department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
}

// =============================================================================
// TestMapUserServiceError — 错误映射函数
// =============================================================================

func TestMapUserServiceError(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantHTTPStatus int
		wantCode       int
	}{
		{"TC-ME01-ErrAccountExists→400+4501", service.ErrAccountExists, http.StatusBadRequest, model.ErrCodeAccountExists},
		{"TC-ME02-ErrRoleNotFound→400+4502", service.ErrRoleNotFound, http.StatusBadRequest, model.ErrCodeRoleNotFound},
		{"TC-ME03-ErrInvalidRole→400+4503", service.ErrInvalidRole, http.StatusBadRequest, model.ErrCodeInvalidRole},
		{"TC-ME04-ErrCannotDisableSelf→400+4504", service.ErrCannotDisableSelf, http.StatusBadRequest, model.ErrCodeCannotDisableSelf},
		{"TC-ME05-ErrCannotDisableR5Admin→400+4507", service.ErrCannotDisableR5Admin, http.StatusBadRequest, model.ErrCodeCannotDisableR5Admin},
		{"TC-ME06-ErrUserNotFound→400+4505", service.ErrUserNotFound, http.StatusBadRequest, model.ErrCodeUserNotFound},
		{"TC-ME07-ErrInvalidStatus→400+1001", service.ErrInvalidStatus, http.StatusBadRequest, model.ErrCodeParamValidation},
		{"TC-ME08-ErrWeakPassword→400+2006", service.ErrWeakPassword, http.StatusBadRequest, model.ErrCodeWeakPassword},
		{"TC-ME09-普通错误→500+5000", errors.New("something went wrong"), http.StatusInternalServerError, model.ErrCodeInternalServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpStatus, code := mapUserServiceError(tt.err)
			assert.Equal(t, tt.wantHTTPStatus, httpStatus, "HTTP 状态码不匹配")
			assert.Equal(t, tt.wantCode, code, "业务错误码不匹配")
		})
	}
}

// =============================================================================
// TestHandler_CreateUser
// =============================================================================

func TestHandler_CreateUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("TC-HC01-创建用户成功201", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "POST", "/admin/users", nil)
		defer cleanup()

		// 查重 → 不存在
		userRows := sqlmock.NewRows(adminUserColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 查角色 → tenant
		roleRows := sqlmock.NewRows([]string{"role_id", "name", "level", "policy_id", "description"}).
			AddRow(1, "管理员", "tenant", "policy_1", "管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		// 插入用户
		mock.ExpectExec("INSERT INTO .*user").
			WillReturnResult(sqlmock.NewResult(1, 1))

		body, _ := json.Marshal(map[string]interface{}{
			"account":    "newuser",
			"name":       "新用户",
			"department": "研发部",
			"roleId":     1,
		})
		c.Request = httptest.NewRequest("POST", "/admin/users", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		svc := service.NewUserService(nil)
		handler := CreateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusCreated, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NotNil(t, resp.Data)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HC02-无效JSON", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "POST", "/admin/users", []byte("not json"))
		defer cleanup()

		svc := service.NewUserService(nil)
		handler := CreateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC03-缺少必填字段(空账号)", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "POST", "/admin/users", nil)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{
			"account":    "",
			"name":       "新用户",
			"department": "研发部",
			"roleId":     1,
		})
		c.Request = httptest.NewRequest("POST", "/admin/users", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		svc := service.NewUserService(nil)
		handler := CreateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC04-账号已存在", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "POST", "/admin/users", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("existing", "hash", "已有用户", "ent001", nil, 1, nil, true, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("existing", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		body, _ := json.Marshal(map[string]interface{}{
			"account":    "existing",
			"name":       "用户",
			"department": "研发部",
			"roleId":     1,
		})
		c.Request = httptest.NewRequest("POST", "/admin/users", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")

		svc := service.NewUserService(nil)
		handler := CreateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeAccountExists, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================

// =============================================================================
// TestHandler_ListUsers
// =============================================================================

func TestHandler_ListUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("TC-HL01-默认分页", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "GET", "/admin/users", nil)
		defer cleanup()

		now := time.Now()
		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(2)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user").
			WillReturnRows(countRows)

		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, now).
			AddRow("user2", "hash", "用户2", "ent001", nil, 2, nil, true, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		svc := service.NewUserService(nil)
		handler := ListUsers(svc)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HL02-page参数无效使用默认值", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "GET", "/admin/users?page=abc&pageSize=xyz", nil)
		defer cleanup()

		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(0)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user").
			WillReturnRows(countRows)

		userRows := sqlmock.NewRows(adminUserColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		svc := service.NewUserService(nil)
		handler := ListUsers(svc)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HL03-查询错误", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "GET", "/admin/users", nil)
		defer cleanup()

		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user").
			WillReturnError(errors.New("db error"))

		svc := service.NewUserService(nil)
		handler := ListUsers(svc)
		handler(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestHandler_UpdateUser
// =============================================================================

func TestHandler_UpdateUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("TC-HU01-更新成功", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "旧名字", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*name").
			WithArgs("新名字", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		body, _ := json.Marshal(map[string]interface{}{
			"name": "新名字",
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HU02-无字段更新", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1", nil)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU03-无效JSON", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1", nil)
		defer cleanup()

		c.Request = httptest.NewRequest("PUT", "/admin/users/user1", bytes.NewBufferString("bad json"))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU05-缺少账号参数", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/", nil)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{
			"name": "新名字",
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		// 不设置 c.Params，c.Param("account") 返回 ""

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU06-角色不存在(roleID)", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 角色不存在
		roleRows := sqlmock.NewRows([]string{"role_id", "name", "level", "policy_id", "description"})
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(99, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		body, _ := json.Marshal(map[string]interface{}{
			"roleId": 99,
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeRoleNotFound, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HU07-分配平台级角色", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 平台级角色
		roleRows := sqlmock.NewRows([]string{"role_id", "name", "level", "policy_id", "description"}).
			AddRow(0, "平台管理员", "platform", "policy_0", "平台管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(0, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		body, _ := json.Marshal(map[string]interface{}{
			"roleId": 0,
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeInvalidRole, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HU04-用户不存在", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/ghost", nil)
		defer cleanup()

		userRows := sqlmock.NewRows(adminUserColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("ghost", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		body, _ := json.Marshal(map[string]interface{}{
			"name": "新名字",
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/ghost", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "ghost"}}

		svc := service.NewUserService(nil)
		handler := UpdateUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeUserNotFound, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestHandler_DisableUser
// =============================================================================

func TestHandler_DisableUser(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("TC-HD01-禁用成功", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1/disable", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*is_disabled").
			WithArgs(true, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		body, _ := json.Marshal(map[string]interface{}{
			"isDisabled": true,
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1/disable", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := DisableUser(svc)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HD02-启用成功", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1/disable", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, true, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*is_disabled").
			WithArgs(false, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		body, _ := json.Marshal(map[string]interface{}{
			"isDisabled": false,
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1/disable", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := DisableUser(svc)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-HD03-缺少isDisabled字段", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1/disable", nil)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{})
		c.Request = httptest.NewRequest("PUT", "/admin/users/user1/disable", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := DisableUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HD04-无效JSON", func(t *testing.T) {
		c, w, _, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/user1/disable", nil)
		defer cleanup()

		c.Request = httptest.NewRequest("PUT", "/admin/users/user1/disable", bytes.NewBufferString("bad json"))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "user1"}}

		svc := service.NewUserService(nil)
		handler := DisableUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HD05-不能禁用自己", func(t *testing.T) {
		c, w, mock, cleanup := setupAdminTestContext(t, "PUT", "/admin/users/admin-001/disable", nil)
		defer cleanup()

		now := time.Now()
		userRows := sqlmock.NewRows(adminUserColumns()).
			AddRow("admin-001", "hash", "管理员", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("admin-001", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		body, _ := json.Marshal(map[string]interface{}{
			"isDisabled": true,
		})
		c.Request = httptest.NewRequest("PUT", "/admin/users/admin-001/disable", bytes.NewBuffer(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "account", Value: "admin-001"}}

		svc := service.NewUserService(nil)
		handler := DisableUser(svc)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeCannotDisableSelf, resp.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
