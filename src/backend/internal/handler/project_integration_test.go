// 项目管理集成测试
//
// 功能描述：通过构造完整 Gin 引擎 + 注册路由 + httptest 请求，验证 4 个项目 CRUD 端点的
// 端到端行为（HTTP 请求 → 路由 → 中间件逻辑 → Handler → Service → Repository → Mock DB）。
//
// 作者：易研智云团队
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送真实 HTTP 请求
//	目标层：Project Handler（闭包注入）+ ProjectService + Repository（全部真实代码）
//	底层（Stub）：sqlmock 模拟 MySQL 数据库（含每写操作的自动 BEGIN/COMMIT）
//
// 测试用例表（按端点分组）：
//
//	POST /api/v1/projects             — TC-IP01 正常创建, TC-IP02 编号重复, TC-IP03 必填字段缺失, TC-IP04 无效类型
//	GET  /api/v1/projects             — TC-IP05 分页查询, TC-IP06 带状态筛选
//	GET  /api/v1/projects/:project_id — TC-IP07 详情查询, TC-IP08 项目不存在
//	PUT  /api/v1/projects/:project_id — TC-IP09 正常编辑, TC-IP10 编辑不存在项目
package handler

import (
	"bytes"
	"encoding/json"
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

// setupProjectIntegrationRouter 创建集成测试用 Gin 引擎并注册所有项目 CRUD 路由
//
// 功能描述：手动构建 Gin 引擎并注册 4 个项目 CRUD 端点，通过简化中间件注入
// db / user_id / role / level 上下文值，模拟 AuthMiddleware + TenantMiddleware 已完成校验。
func setupProjectIntegrationRouter(svc *service.ProjectService, gormDB *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// 模拟 AuthMiddleware + TenantMiddleware 的简化中间件
	r.Use(func(c *gin.Context) {
		// 从请求头读取测试用户信息，未指定时默认 R1 角色
		userID := c.GetHeader("X-Test-User-ID")
		if userID == "" {
			userID = "pm-001"
		}
		c.Set("user_id", userID)

		role := c.GetHeader("X-Test-Role")
		if role == "" {
			role = "R1"
		}
		c.Set("role", role)

		level := c.GetHeader("X-Test-Level")
		if level == "" {
			level = "tenant"
		}
		c.Set("level", level)

		// 注入 sqlmock 的 gorm.DB，Handler 从 c.MustGet("db") 获取
		c.Set("db", gormDB)
		c.Next()
	})

	tenant := r.Group("/api/v1")
	{
		tenant.POST("/projects", CreateProject(svc))
		tenant.GET("/projects", ListProjects(svc))
		tenant.GET("/projects/:project_id", GetProject(svc))
		tenant.PUT("/projects/:project_id", UpdateProject(svc))
	}

	return r
}

// newProjectIntegrationMockDB 创建 sqlmock GORM DB（项目集成测试用）
//
// 功能描述：使用 sqlmock.New 创建 Mock SQL 连接，通过 mysql 驱动包装为 GORM 实例。
// 使用 QueryMatcherRegexp 模式以正则匹配 SQL 语句。
// 注意：不设置 SkipDefaultTransaction，让 GORM 自动为每个写操作包裹 BEGIN/COMMIT，
// 与生产行为一致。
func newProjectIntegrationMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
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

// projectIntegrationAssertResponse 断言项目集成测试的 JSON 响应
//
// @param t *testing.T 测试实例
// @param w *httptest.ResponseRecorder HTTP 响应记录器
// @param wantCode int 期望的业务错误码
// @param wantHTTPStatus int 期望的 HTTP 状态码
// @return model.Response 解析后的响应结构体
func projectIntegrationAssertResponse(t *testing.T, w *httptest.ResponseRecorder, wantCode int, wantHTTPStatus int) model.Response {
	t.Helper()
	assert.Equal(t, wantHTTPStatus, w.Code, "HTTP 状态码不匹配: 期望 %d, 实际 %d, body=%s", wantHTTPStatus, w.Code, w.Body.String())
	var resp model.Response
	err := json.Unmarshal(w.Body.Bytes(), &resp)
	require.NoError(t, err, "JSON 解析失败: %s", w.Body.String())
	assert.Equal(t, wantCode, resp.Code, "业务错误码不匹配: 期望 %d, 实际 %d, body=%s", wantCode, resp.Code, w.Body.String())
	return resp
}

// ==================== 共享的 mock 数据构造辅助 ====================

// projectColumns 项目表完整列名（与 GORM 查询返回顺序一致）
var projectColumns = []string{
	"project_id", "project_code", "name", "type", "budget_total",
	"used_budget", "start_date", "end_date", "status", "created_at", "updated_at",
}

// budgetColumns 预算明细表列名
var budgetColumns = []string{
	"id", "project_id", "category", "category_name", "amount",
	"calculation_basis", "created_at",
}

// memberColumns 项目成员表列名
var memberColumns = []string{
	"id", "project_id", "user_account", "role", "created_at",
}

// changeLogColumns 变更日志表列名
var changeLogColumns = []string{
	"id", "project_id", "change_type", "field_name", "old_value",
	"new_value", "operator_account", "created_at",
}

// mockBudgetRows 创建项目的预算明细 mock 行数据（2 条）
func mockBudgetRows(projectID uint64) *sqlmock.Rows {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	return sqlmock.NewRows(budgetColumns).
		AddRow(1, projectID, "personnel", "人员人工费用", 600000.0, "10人*6月*10000", now).
		AddRow(2, projectID, "direct_input", "直接投入费用", 400000.0, "设备采购", now)
}

// =============================================================================
// POST /api/v1/projects — 创建项目集成测试
// =============================================================================

func TestProjectIntegration_CreateProject(t *testing.T) {
	t.Run("TC-IP01-正常创建项目返回201", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. CheckCodeExists — SELECT count(*) FROM `project` WHERE project_code = ?
		mock.ExpectQuery("count\\(\\*\\) FROM.*project.*project_code").
			WithArgs("PRJ-001").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

		// 2. projectRepo.Create — GORM 自动 BEGIN → INSERT → COMMIT
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO.*project").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		// 3. budgetRepo.BatchCreate — GORM 自动 BEGIN → INSERT → COMMIT
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO.*project_budget").
			WillReturnResult(sqlmock.NewResult(2, 2))
		mock.ExpectCommit()

		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"projectCode": "PRJ-001",
			"name":        "测试项目",
			"type":        "self_developed",
			"startDate":   "2025-06-01",
			"endDate":     "2025-12-31",
			"budgetItems": []map[string]interface{}{
				{"category": "personnel", "amount": 600000.0, "calculationBasis": "10人*6月*10000"},
				{"category": "direct_input", "amount": 400000.0, "calculationBasis": "设备采购"},
			},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		var resp model.Response
		err := json.Unmarshal(w.Body.Bytes(), &resp)
		require.NoError(t, err)
		assert.Equal(t, model.SuccessCode, resp.Code)
		data, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "Data 应为 map")
		assert.NotEmpty(t, data["projectId"])
		assert.Equal(t, "PRJ-001", data["projectCode"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-IP02-编号重复创建返回409", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// CheckCodeExists 返回重复
		mock.ExpectQuery("count\\(\\*\\) FROM.*project.*project_code").
			WithArgs("PRJ-001").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"projectCode": "PRJ-001",
			"name":        "重复项目",
			"type":        "self_developed",
			"startDate":   "2025-06-01",
			"endDate":     "2025-12-31",
			"budgetItems": []map[string]interface{}{
				{"category": "personnel", "amount": 500000.0, "calculationBasis": "测试"},
			},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectCodeDuplicate, http.StatusConflict)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-IP03-缺少必填字段空name返回400", func(t *testing.T) {
		gormDB, _, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"projectCode": "PRJ-001",
			"name":        "",
			"type":        "self_developed",
			"startDate":   "2025-06-01",
			"endDate":     "2025-12-31",
			"budgetItems": []map[string]interface{}{
				{"category": "personnel", "amount": 500000.0, "calculationBasis": "测试"},
			},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
	})

	t.Run("TC-IP04-无效项目类型返回400", func(t *testing.T) {
		gormDB, _, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// handler 层通过（type 非空），但 service 层 type 枚举校验失败，不进入 DB
		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"projectCode": "PRJ-002",
			"name":        "无效类型项目",
			"type":        "invalid_type",
			"startDate":   "2025-06-01",
			"endDate":     "2025-12-31",
			"budgetItems": []map[string]interface{}{
				{"category": "personnel", "amount": 500000.0, "calculationBasis": "测试"},
			},
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/projects", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
	})
}

// =============================================================================
// GET /api/v1/projects — 项目列表集成测试
// =============================================================================

func TestProjectIntegration_ListProjects(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	startDate := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

	t.Run("TC-IP05-正常分页查询返回列表", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. COUNT 查询（无筛选条件，无 WithArgs）
		mock.ExpectQuery("count\\(\\*\\) FROM .*project").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

		// 2. 分页查询 — 仅 LIMIT 被参数化
		mock.ExpectQuery("SELECT \\* FROM .*project.*created_at DESC").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns).
				AddRow(1, "PRJ-001", "项目A", "self_developed", 1000000.0, 100000.0,
					startDate, endDate, "active", now, now).
				AddRow(2, "PRJ-002", "项目B", "commissioned", 500000.0, 0.0,
					startDate, endDate, "pending_approval", now, now))

		r := setupProjectIntegrationRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects?page=1&pageSize=20", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(2), data["total"])
		list := data["list"].([]interface{})
		assert.Len(t, list, 2)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-IP06-带状态筛选参数查询返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. COUNT 查询（带 status WHERE，1 个 arg）
		mock.ExpectQuery("count\\(\\*\\) FROM .*project.*status").
			WithArgs("active").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		// 2. 分页查询（带 status WHERE + LIMIT，2 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project.*status.*created_at DESC").
			WithArgs("active", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns).
				AddRow(1, "PRJ-001", "项目A", "self_developed", 1000000.0, 100000.0,
					startDate, endDate, "active", now, now))

		r := setupProjectIntegrationRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects?status=active", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(1), data["total"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// GET /api/v1/projects/:project_id — 项目详情集成测试
// =============================================================================

func TestProjectIntegration_GetProject(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	startDate := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

	t.Run("TC-IP07-正常获取项目详情包含关联数据", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. projectRepo.FindByID — First() 含 LIMIT 参数化（2 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns).
				AddRow(1, "PRJ-001", "测试项目", "self_developed", 1000000.0, 0.0,
					startDate, endDate, "active", now, now))

		// 2. budgetRepo.FindByProjectID — Find() 无 LIMIT（1 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project_budget.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(mockBudgetRows(1))

		// 3. memberRepo.FindByProjectID — Find() 无 LIMIT（1 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project_member.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(memberColumns).AddRow(1, 1, "pm-001", "manager", now))

		// 4. changeLogRepo.FindByProjectID — Find() 无 LIMIT（1 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project_change_log.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(changeLogColumns))

		r := setupProjectIntegrationRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects/1", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(1), data["projectId"])
		assert.Equal(t, "PRJ-001", data["projectCode"])
		assert.NotNil(t, data["budgetItems"])
		assert.NotNil(t, data["members"])
		assert.NotNil(t, data["changeLogs"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-IP08-项目不存在返回404", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// FindByID 返回空行 → gorm.ErrRecordNotFound
		mock.ExpectQuery("SELECT \\* FROM .*project.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns))

		r := setupProjectIntegrationRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects/999", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// PUT /api/v1/projects/:project_id — 编辑项目集成测试
// =============================================================================

func TestProjectIntegration_UpdateProject(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	startDate := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

	t.Run("TC-IP09-正常编辑项目更新name返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. projectRepo.FindByID — 查询项目（状态为 active）
		mock.ExpectQuery("SELECT \\* FROM .*project.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns).
				AddRow(1, "PRJ-001", "旧名称", "self_developed", 1000000.0, 0.0,
					startDate, endDate, "active", now, now))

		// 2. projectRepo.Updates — GORM 自动 BEGIN → UPDATE → COMMIT
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE .*project.*SET.*project_id").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		// 3. projectRepo.FindByID — 重新查询最新数据（2 个 arg：id + limit）
		mock.ExpectQuery("SELECT \\* FROM .*project.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns).
				AddRow(1, "PRJ-001", "新名称", "self_developed", 1000000.0, 0.0,
					startDate, endDate, "active", now, now))

		// 4. budgetRepo.FindByProjectID — 查询预算明细（1 个 arg）
		mock.ExpectQuery("SELECT \\* FROM .*project_budget.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(mockBudgetRows(1))

		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"name": "新名称",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, "新名称", data["name"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-IP10-编辑不存在的项目返回404", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// FindByID 返回空行 → gorm.ErrRecordNotFound
		mock.ExpectQuery("SELECT \\* FROM .*project.*project_id.*ORDER BY").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns))

		r := setupProjectIntegrationRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"name": "新名称",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/999", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
