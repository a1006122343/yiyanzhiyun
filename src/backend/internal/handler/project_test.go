// 项目管理处理器单元测试
//
// 功能描述：覆盖 project.go 中 mapProjectServiceError 及 4 个闭包注入 handler
// （CreateProject、ListProjects、GetProject、UpdateProject）的白盒路径测试 +
// 黑盒等价类/边界值测试。
//
// 测试采用三明治集成测试方法：
//
//	上层（Driver）：httptest 发送 HTTP 请求
//	目标层：Handler 闭包（已注入 ProjectService + SQLite DB）
//	底层（Stub）：SQLite 内存数据库（真实 GORM 操作）
//
// 作者：易研智云团队
//
// mapProjectServiceError 测试用例表：
//
// | 编号      | 输入 error                        | 预期 HTTP 状态码 | 预期业务错误码                |
// |-----------|----------------------------------|-----------------|-----------------------------|
// | TC-ME01   | ErrProjectCodeDuplicate          | 409             | ErrCodeProjectCodeDuplicate  |
// | TC-ME02   | ErrProjectNotFound               | 404             | ErrCodeNotFound              |
// | TC-ME03   | ErrProjectNotActive              | 400             | ErrCodeProjectInvalidState   |
// | TC-ME04   | ErrInvalidDates                  | 400             | ErrCodeParamValidation       |
// | TC-ME05   | ErrNoBudgetItems                 | 400             | ErrCodeParamValidation       |
// | TC-ME06   | ErrInvalidProjectType            | 400             | ErrCodeParamValidation       |
// | TC-ME07   | ErrInvalidBudgetCategory         | 400             | ErrCodeParamValidation       |
// | TC-ME08   | 普通错误                          | 500             | ErrCodeInternalServer        |
//
// Handler CreateProject 测试用例表：
//
// | 编号      | 名称                         | 预期 HTTP | 预期 code                     |
// |-----------|-----------------------------|----------|-------------------------------|
// | TC-HC01   | P1-成功创建 201              | 201      | 0 (成功)                      |
// | TC-HC02   | P2-无效JSON                  | 400      | ErrCodeParamValidation         |
// | TC-HC03   | P2-缺少必填字段(空编码)       | 400      | ErrCodeParamValidation         |
// | TC-HC04   | P2-缺少日期字段              | 400      | ErrCodeParamValidation         |
// | TC-HC05   | P2-空预算明细                | 400      | ErrCodeParamValidation         |
// | TC-HC06   | P2-无效项目类型              | 400      | ErrCodeParamValidation         |
// | TC-HC07   | P2-编号重复 409              | 409      | ErrCodeProjectCodeDuplicate    |
//
// Handler ListProjects 测试用例表：
//
// | 编号      | 名称                         | 预期 HTTP | 预期 code                     |
// |-----------|-----------------------------|----------|-------------------------------|
// | TC-HL01   | P1-默认分页                  | 200      | 0 (成功)                      |
// | TC-HL02   | P1-指定分页参数               | 200      | 0 (成功)                      |
// | TC-HL03   | P1-带筛选参数                | 200      | 0 (成功)                      |
//
// Handler GetProject 测试用例表：
//
// | 编号      | 名称                         | 预期 HTTP | 预期 code                     |
// |-----------|-----------------------------|----------|-------------------------------|
// | TC-HG01   | P1-成功获取详情               | 200      | 0 (成功)                      |
// | TC-HG02   | P2-无效project_id            | 400      | ErrCodeParamValidation         |
// | TC-HG03   | P2-项目不存在 404            | 404      | ErrCodeNotFound                |
//
// Handler UpdateProject 测试用例表：
//
// | 编号      | 名称                         | 预期 HTTP | 预期 code                     |
// |-----------|-----------------------------|----------|-------------------------------|
// | TC-HU01   | P1-更新成功                   | 200      | 0 (成功)                      |
// | TC-HU02   | P2-无效project_id            | 400      | ErrCodeParamValidation         |
// | TC-HU03   | P2-无效JSON                  | 400      | ErrCodeParamValidation         |
// | TC-HU04   | P2-无更新字段                | 400      | ErrCodeParamValidation         |
// | TC-HU05   | P2-项目不存在 404            | 404      | ErrCodeNotFound                |
// | TC-HU06   | P2-项目非active状态 400      | 400      | ErrCodeProjectInvalidState     |
package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// ==================== Handler 测试辅助函数 ====================

// setupProjectHandlerDB 创建项目 handler 测试用的 SQLite 内存数据库
//
// 功能描述：创建纯内存 SQLite 数据库并自动迁移 project 和 project_budget 表，
// 返回 GORM 实例和清理函数。每个子测试调用此函数以确保数据隔离。
//
// @param t *testing.T 测试实例
// @return *gorm.DB GORM 数据库实例
// @return func() 清理函数
func setupProjectHandlerDB(t *testing.T) (*gorm.DB, func()) {
	t.Helper()
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("创建内存 SQLite 失败: %v", err)
	}

	if err := gormDB.AutoMigrate(&model.Project{}, &model.ProjectBudget{}, &model.ProjectAttachment{}, &model.ProjectChangeLog{}, &model.ProjectMember{}); err != nil {
		t.Fatalf("AutoMigrate 失败: %v", err)
	}

	cleanup := func() {
		sqlDB, _ := gormDB.DB()
		if sqlDB != nil {
			sqlDB.Close()
		}
	}
	return gormDB, cleanup
}

// setupProjectContext 创建已注入 DB 和 user_id 的 gin.Context
//
// 功能描述：创建 Gin TestMode Context，设置必要的上下文键值（db、user_id），
// 模拟 TenantMiddleware + AuthMiddleware 的注入行为。
//
// @param t *testing.T 测试实例
// @param method string HTTP 方法
// @param path string 请求路径
// @param body []byte 请求体
// @param db *gorm.DB GORM 数据库实例
// @return *gin.Context gin 上下文
// @return *httptest.ResponseRecorder 响应记录器
func setupProjectContext(t *testing.T, method, path string, body []byte, db *gorm.DB) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, bytes.NewBuffer(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", "test-operator")
	c.Set("db", db)

	return c, w
}

// seedProjectViaService 通过 service 层在测试数据库中创建项目
//
// 功能描述：用于 handler 测试的前置数据准备，返回新创建项目的 ID。
//
// @param t *testing.T 测试实例
// @param db *gorm.DB 数据库实例
// @param code string 项目编号
// @return uint64 项目 ID
func seedProjectViaService(t *testing.T, db *gorm.DB, code string) uint64 {
	t.Helper()
	svc := service.NewProjectService()
	req := service.CreateProjectRequest{
		ProjectCode: code,
		Name:        "测试项目",
		Type:        model.ProjectTypeSelfDev,
		StartDate:   "2025-01-01",
		EndDate:     "2025-12-31",
		BudgetItems: []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 100000, CalculationBasis: "人工"},
			{Category: model.BudgetCategoryDesign, Amount: 50000, CalculationBasis: "设计"},
		},
	}
	resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
	require.NoError(t, err, "seedProjectViaService 创建项目失败")
	require.NotNil(t, resp)

	// CreateProject 初始状态为 pending_approval，设置为 active 以适配大多数 handler 测试场景
	err = db.Model(&model.Project{}).Where("project_id = ?", resp.ProjectID).
		Update("status", model.ProjectStatusActive).Error
	require.NoError(t, err, "seedProjectViaService 设置 active 状态失败")

	return resp.ProjectID
}

// setProjectStatus 通过 GORM 直接修改项目状态（绕过 service 层校验）
//
// 功能描述：用于创建非 active 状态的项目，测试状态校验逻辑。
//
// @param t *testing.T 测试实例
// @param db *gorm.DB 数据库实例
// @param projectID uint64 项目 ID
// @param status string 目标状态
func setProjectStatus(t *testing.T, db *gorm.DB, projectID uint64, status string) {
	t.Helper()
	err := db.Model(&model.Project{}).Where("project_id = ?", projectID).
		Update("status", status).Error
	require.NoError(t, err, "setProjectStatus 失败")
}

// =============================================================================
// TestMapProjectServiceErrorHandler — 错误映射函数
// =============================================================================

func TestMapProjectServiceErrorHandler(t *testing.T) {
	tests := []struct {
		name           string
		err            error
		wantHTTPStatus int
		wantCode       int
	}{
		{"TC-ME01-ErrProjectCodeDuplicate->409+4104", service.ErrProjectCodeDuplicate, http.StatusConflict, model.ErrCodeProjectCodeDuplicate},
		{"TC-ME02-ErrProjectNotFound->404", service.ErrProjectNotFound, http.StatusNotFound, model.ErrCodeNotFound},
		{"TC-ME03-ErrProjectNotActive->400+4101", service.ErrProjectNotActive, http.StatusBadRequest, model.ErrCodeProjectInvalidState},
		{"TC-ME04-ErrInvalidDates->400+1001", service.ErrInvalidDates, http.StatusBadRequest, model.ErrCodeParamValidation},
		{"TC-ME05-ErrNoBudgetItems->400+1001", service.ErrNoBudgetItems, http.StatusBadRequest, model.ErrCodeParamValidation},
		{"TC-ME06-ErrInvalidProjectType->400+1001", service.ErrInvalidProjectType, http.StatusBadRequest, model.ErrCodeParamValidation},
		{"TC-ME07-ErrInvalidBudgetCategory->400+1001", service.ErrInvalidBudgetCategory, http.StatusBadRequest, model.ErrCodeParamValidation},
		{"TC-ME08-普通错误->500+5000", errors.New("something went wrong"), http.StatusInternalServerError, model.ErrCodeInternalServer},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			httpStatus, code := mapProjectServiceError(tt.err)
			assert.Equal(t, tt.wantHTTPStatus, httpStatus, "HTTP 状态码不匹配")
			assert.Equal(t, tt.wantCode, code, "业务错误码不匹配")
		})
	}
}

// =============================================================================
// TestHandler_CreateProject — 创建项目 Handler
// =============================================================================

func TestHandler_CreateProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HC01-成功创建201", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "PRJ-HC01",
			Name:        "测试项目",
			Type:        model.ProjectTypeSelfDev,
			StartDate:   "2025-01-01",
			EndDate:     "2025-12-31",
			BudgetItems: []service.BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 100000, CalculationBasis: "人工"},
			},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusCreated, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NotNil(t, resp.Data)

		// 验证响应数据中包含项目 ID
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.NotZero(t, dataMap["projectId"])
		assert.Equal(t, "PRJ-HC01", dataMap["projectCode"])
		assert.Equal(t, "pending_approval", dataMap["status"])
	})

	t.Run("TC-HC02-无效JSON", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body := []byte("not json")
		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC03-缺少必填字段(空编码)", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "   ", // TrimSpace 后为空
			Name:        "测试",
			Type:        model.ProjectTypeSelfDev,
			StartDate:   "2025-01-01",
			EndDate:     "2025-12-31",
			BudgetItems: []service.BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
			},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC04-缺少日期字段", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "PRJ-HC04",
			Name:        "测试",
			Type:        model.ProjectTypeSelfDev,
			StartDate:   "", // 空日期
			EndDate:     "", // 空日期
			BudgetItems: []service.BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
			},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC05-空预算明细", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "PRJ-HC05",
			Name:        "测试",
			Type:        model.ProjectTypeSelfDev,
			StartDate:   "2025-01-01",
			EndDate:     "2025-12-31",
			BudgetItems: []service.BudgetItemRequest{},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC06-无效项目类型", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "PRJ-HC06",
			Name:        "测试",
			Type:        "invalid_type", // 非合法类型
			StartDate:   "2025-01-01",
			EndDate:     "2025-12-31",
			BudgetItems: []service.BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
			},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HC07-编号重复409", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		// 先创建一个项目
		seedProjectViaService(t, db, "PRJ-DUP")

		body, _ := json.Marshal(service.CreateProjectRequest{
			ProjectCode: "PRJ-DUP", // 重复编号
			Name:        "重复项目",
			Type:        model.ProjectTypeSelfDev,
			StartDate:   "2025-01-01",
			EndDate:     "2025-12-31",
			BudgetItems: []service.BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
			},
		})

		c, w := setupProjectContext(t, "POST", "/api/v1/projects", body, db)
		CreateProject(svc)(c)

		assert.Equal(t, http.StatusConflict, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectCodeDuplicate, resp.Code)
	})
}

// =============================================================================
// TestHandler_ListProjects — 项目列表 Handler
// =============================================================================

func TestHandler_ListProjects(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HL01-默认分页", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		// 前置：创建 2 个项目
		seedProjectViaService(t, db, "PRJ-HL01-A")
		seedProjectViaService(t, db, "PRJ-HL01-B")

		c, w := setupProjectContext(t, "GET", "/api/v1/projects", nil, db)
		ListProjects(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		assert.NotNil(t, resp.Data)

		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, float64(2), dataMap["total"])

		list, ok := dataMap["list"].([]interface{})
		require.True(t, ok, "list 应为 JSON array")
		assert.Len(t, list, 2)
	})

	t.Run("TC-HL02-指定分页参数", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		seedProjectViaService(t, db, "PRJ-HL02-A")
		seedProjectViaService(t, db, "PRJ-HL02-B")
		seedProjectViaService(t, db, "PRJ-HL02-C")

		path := "/api/v1/projects?page=1&pageSize=2"
		c, w := setupProjectContext(t, "GET", path, nil, db)
		ListProjects(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)

		dataMap := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(3), dataMap["total"])
		assert.Equal(t, float64(1), dataMap["page"])
		assert.Equal(t, float64(2), dataMap["pageSize"])

		list := dataMap["list"].([]interface{})
		assert.Len(t, list, 2) // pageSize=2
	})

	t.Run("TC-HL03-带筛选参数", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		seedProjectViaService(t, db, "PRJ-HL03-A")

		path := "/api/v1/projects?page=1&pageSize=20&status=active&keyword=PRJ-HL03-A"
		c, w := setupProjectContext(t, "GET", path, nil, db)
		ListProjects(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)

		dataMap := resp.Data.(map[string]interface{})
		list := dataMap["list"].([]interface{})
		// 应至少找到 1 个匹配
		assert.GreaterOrEqual(t, len(list), 1)
	})

	t.Run("TC-HL04-DB-error-500", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		// Drop project table to trigger DB error in ListProjects
		db.Exec("DROP TABLE project")

		path := "/api/v1/projects?page=1&pageSize=20"
		c, w := setupProjectContext(t, "GET", path, nil, db)
		ListProjects(svc)(c)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeInternalServer, resp.Code)
	})
}

// =============================================================================
// TestHandler_GetProject — 项目详情 Handler
// =============================================================================

func TestHandler_GetProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HG01-成功获取详情", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HG01")

		path := fmt.Sprintf("/api/v1/projects/%d", projectID)
		c, w := setupProjectContext(t, "GET", path, nil, db)
		// 需要在 gin.Context 中设置 URL 参数
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		GetProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)

		dataMap := resp.Data.(map[string]interface{})
		assert.Equal(t, float64(projectID), dataMap["projectId"])
		assert.Equal(t, "PRJ-HG01", dataMap["projectCode"])
		assert.NotNil(t, dataMap["budgetItems"])
	})

	t.Run("TC-HG02-无效project_id格式", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		path := "/api/v1/projects/not-a-number"
		c, w := setupProjectContext(t, "GET", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "not-a-number"}}
		GetProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HG03-项目不存在404", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		path := "/api/v1/projects/99999"
		c, w := setupProjectContext(t, "GET", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		GetProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})
}

// =============================================================================
// TestHandler_UpdateProject — 编辑项目 Handler
// =============================================================================

func TestHandler_UpdateProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HU01-更新成功", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HU01")

		body, _ := json.Marshal(service.UpdateProjectRequest{
			Name: stringPtrHandler("更新后的项目名称"),
		})

		path := fmt.Sprintf("/api/v1/projects/%d", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)

		dataMap := resp.Data.(map[string]interface{})
		assert.Equal(t, "更新后的项目名称", dataMap["name"])
	})

	t.Run("TC-HU02-无效project_id格式", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.UpdateProjectRequest{
			Name: stringPtrHandler("更新名"),
		})

		path := "/api/v1/projects/bad-id"
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "bad-id"}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU03-无效JSON", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HU03")

		body := []byte("not json")
		path := fmt.Sprintf("/api/v1/projects/%d", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU04-无更新字段", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HU04")

		// 所有字段为 nil 的 UpdateProjectRequest
		body, _ := json.Marshal(service.UpdateProjectRequest{})

		path := fmt.Sprintf("/api/v1/projects/%d", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HU05-项目不存在404", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.UpdateProjectRequest{
			Name: stringPtrHandler("更新名"),
		})

		path := "/api/v1/projects/99999"
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HU06-项目非active状态", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HU06")
		setProjectStatus(t, db, projectID, model.ProjectStatusSuspended)

		body, _ := json.Marshal(service.UpdateProjectRequest{
			Name: stringPtrHandler("尝试修改暂停项目"),
		})

		path := fmt.Sprintf("/api/v1/projects/%d", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		UpdateProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)

		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})
}

// =============================================================================
// TestHandler_SuspendProject — 暂停项目 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 前置条件               | 预期HTTP | 预期Code |
// |----------|---------------------|----------------------|---------|---------|
// | TC-HS01  | 正常暂停             | active项目            | 200     | 0       |
// | TC-HS02  | 无效project_id       | abc                  | 400     | 1001    |
// | TC-HS03  | 项目不存在            | ID=99999             | 404     | 1002    |
// | TC-HS04  | 状态不允许            | pending_acceptance项目 | 400     | 4104    |

func TestHandler_SuspendProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HS01-正常暂停", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HS01")
		path := fmt.Sprintf("/api/v1/projects/%d/suspend", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		SuspendProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})

	t.Run("TC-HS02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/abc/suspend", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		SuspendProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HS03-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/99999/suspend", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		SuspendProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HS04-状态不允许", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HS04")
		setProjectStatus(t, db, projectID, model.ProjectStatusPendingAcceptance)

		path := fmt.Sprintf("/api/v1/projects/%d/suspend", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		SuspendProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})
}

// =============================================================================
// TestHandler_ResumeProject — 恢复项目 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 前置条件               | 预期HTTP | 预期Code |
// |----------|---------------------|----------------------|---------|---------|
// | TC-HR01  | 正常恢复             | suspended项目         | 200     | 0       |
// | TC-HR02  | 无效project_id       | abc                  | 400     | 1001    |
// | TC-HR03  | 项目不存在            | ID=99999             | 404     | 1002    |
// | TC-HR04  | 从pending_acceptance恢复成功            | pending_acceptance项目 | 200     | 0       |

func TestHandler_ResumeProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HR01-正常恢复", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HR01")
		setProjectStatus(t, db, projectID, model.ProjectStatusSuspended)

		path := fmt.Sprintf("/api/v1/projects/%d/resume", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ResumeProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})

	t.Run("TC-HR02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/abc/resume", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		ResumeProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HR03-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/99999/resume", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		ResumeProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HR04-从pending_acceptance恢复成功", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HR04")
		setProjectStatus(t, db, projectID, model.ProjectStatusPendingAcceptance)

		path := fmt.Sprintf("/api/v1/projects/%d/resume", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ResumeProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})
}

// =============================================================================
// TestHandler_CompleteProject — 申请结项 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 前置条件               | 预期HTTP | 预期Code |
// |----------|---------------------|----------------------|---------|---------|
// | TC-HCMP01| 正常申请结项          | active项目            | 200     | 0       |
// | TC-HCMP02| 无效project_id       | abc                  | 400     | 1001    |
// | TC-HCMP03| 项目不存在            | ID=99999             | 404     | 1002    |
// | TC-HCMP04| 状态不允许            | suspended项目         | 400     | 4104    |

func TestHandler_CompleteProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HCMP01-正常申请结项", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCMP01")
		path := fmt.Sprintf("/api/v1/projects/%d/complete", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		CompleteProject(svc, "/tmp/test-uploads", 10)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})

	t.Run("TC-HCMP02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/abc/complete", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		CompleteProject(svc, "/tmp/test-uploads", 10)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HCMP03-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/99999/complete", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		CompleteProject(svc, "/tmp/test-uploads", 10)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HCMP04-状态不允许", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCMP04")
		setProjectStatus(t, db, projectID, model.ProjectStatusSuspended)

		path := fmt.Sprintf("/api/v1/projects/%d/complete", projectID)
		c, w := setupProjectContext(t, "POST", path, nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		CompleteProject(svc, "/tmp/test-uploads", 10)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})
}

// =============================================================================
// TestHandler_AcceptProject — 验收项目 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 前置条件               | 预期HTTP | 预期Code |
// |----------|---------------------|----------------------|---------|---------|
// | TC-HA01  | 正常验收             | pending_acceptance项目 | 200     | 0       |
// | TC-HA02  | 无效project_id       | abc                  | 400     | 1001    |
// | TC-HA03  | 项目不存在            | ID=99999             | 404     | 1002    |
// | TC-HA04  | 状态不允许            | active项目            | 400     | 4104    |

func TestHandler_AcceptProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HA01-正常验收", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HA01")
		setProjectStatus(t, db, projectID, model.ProjectStatusPendingAcceptance)

		body, _ := json.Marshal(map[string]interface{}{"accepted": true, "comment": ""})
		path := fmt.Sprintf("/api/v1/projects/%d/accept", projectID)
		c, w := setupProjectContext(t, "POST", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		AcceptProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})

	t.Run("TC-HA02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{"accepted": true, "comment": ""})
		c, w := setupProjectContext(t, "POST", "/api/v1/projects/abc/accept", body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		AcceptProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HA03-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(map[string]interface{}{"accepted": true, "comment": ""})
		c, w := setupProjectContext(t, "POST", "/api/v1/projects/99999/accept", body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		AcceptProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HA04-状态不允许", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HA04")

		body, _ := json.Marshal(map[string]interface{}{"accepted": true, "comment": ""})
		path := fmt.Sprintf("/api/v1/projects/%d/accept", projectID)
		c, w := setupProjectContext(t, "POST", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		AcceptProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})
}

// =============================================================================
// TestHandler_UploadAttachment — 上传附件 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                 | 前置条件               | 文件           | 预期HTTP | 预期Code |
// |-----------|---------------------|----------------------|---------------|---------|---------|
// | TC-HUA01  | 正常上传              | active项目            | PDF文件        | 200     | 0       |
// | TC-HUA02  | 无效project_id       | abc                  | PDF文件        | 400     | 1001    |
// | TC-HUA03  | 项目不存在            | ID=99999             | PDF文件        | 404     | 1002    |
// | TC-HUA04  | 无文件上传            | active项目            | 无             | 400     | 1001    |
// | TC-HUA05  | 无效文件类型           | active项目            | text/plain     | 400     | 1001    |

func TestHandler_UploadAttachment(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HUA01-正常上传", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HUA01")

		// 创建临时上传目录
		uploadDir, err := os.MkdirTemp("", "test-handler-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		// 手工构造 multipart/form-data 请求体（设置正确的 Content-Type）
		boundary := "testBoundary12345"
		content := make([]byte, 512)
		body := &bytes.Buffer{}
		body.WriteString(fmt.Sprintf("--%s\r\n", boundary))
		body.WriteString(`Content-Disposition: form-data; name="file"; filename="report.pdf"` + "\r\n")
		body.WriteString("Content-Type: application/pdf\r\n")
		body.WriteString("\r\n")
		body.Write(content)
		body.WriteString(fmt.Sprintf("\r\n--%s--\r\n", boundary))

		path := fmt.Sprintf("/api/v1/projects/%d/attachments", projectID)
		req := httptest.NewRequest("POST", path, body)
		req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("user_id", "test-operator")
		c.Set("db", db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}

		handler := UploadAttachment(svc, uploadDir, 5)
		handler(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
	})

	t.Run("TC-HUA02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		uploadDir, err := os.MkdirTemp("", "test-handler-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		c, w := setupProjectContext(t, "POST", "/api/v1/projects/abc/attachments", nil, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		handler := UploadAttachment(svc, uploadDir, 5)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HUA03-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		uploadDir, err := os.MkdirTemp("", "test-handler-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, _ := writer.CreateFormFile("file", "test.pdf")
		part.Write(make([]byte, 512))
		writer.Close()

		req := httptest.NewRequest("POST", "/api/v1/projects/99999/attachments", body)
		req.Header.Set("Content-Type", writer.FormDataContentType())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("user_id", "test-operator")
		c.Set("db", db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}

		handler := UploadAttachment(svc, uploadDir, 5)
		handler(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HUA04-无文件上传", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HUA04")
		uploadDir, err := os.MkdirTemp("", "test-handler-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		// 不创建任何 form file
		writer.Close()

		path := fmt.Sprintf("/api/v1/projects/%d/attachments", projectID)
		req := httptest.NewRequest("POST", path, body)
		req.Header.Set("Content-Type", writer.FormDataContentType())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("user_id", "test-operator")
		c.Set("db", db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}

		handler := UploadAttachment(svc, uploadDir, 5)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HUA05-无效文件类型", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HUA05")
		uploadDir, err := os.MkdirTemp("", "test-handler-upload-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		body := &bytes.Buffer{}
		writer := multipart.NewWriter(body)
		part, err := writer.CreateFormFile("file", "notes.txt")
		require.NoError(t, err)
		part.Write([]byte("hello world"))
		writer.Close()

		path := fmt.Sprintf("/api/v1/projects/%d/attachments", projectID)
		req := httptest.NewRequest("POST", path, body)
		req.Header.Set("Content-Type", writer.FormDataContentType())

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Set("user_id", "test-operator")
		c.Set("db", db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}

		handler := UploadAttachment(svc, uploadDir, 5)
		handler(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})
}

// =============================================================================
// TestHandler_DownloadAttachment — 下载附件 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                     | 前置条件                | 预期HTTP | 预期行为              |
// |-----------|-------------------------|------------------------|---------|----------------------|
// | TC-HDA01  | 正常下载附件              | 附件存在且归属匹配        | 200     | Content-Type正确       |
// | TC-HDA02  | 无效project_id           | abc / 1                | 400     | 1001                 |
// | TC-HDA03  | 无效attachment_id        | 1 / abc                | 400     | 1001                 |
// | TC-HDA04  | 附件不存在                | 1 / 99999              | 404     | 1002                 |
// | TC-HDA05  | 附件归属不匹配            | 附件属项目A,请求项目B     | 404     | 1002                 |

func TestHandler_DownloadAttachment(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HDA01-正常下载附件", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HDA01")
		uploadDir, err := os.MkdirTemp("", "test-handler-download-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		// 通过 service 层上传附件
		fileHeader, cleanupFile := createTestFileHandler(t, "report.pdf", "application/pdf", make([]byte, 512))
		defer cleanupFile()
		att, upErr := svc.UploadAttachment(t.Context(), db, projectID, fileHeader, "test-operator", uploadDir, 5)
		require.NoError(t, upErr)

		path := fmt.Sprintf("/api/v1/projects/%d/attachments/%d", projectID, att.ID)
		c, w := setupProjectContext(t, "GET", path, nil, db)
		c.Params = gin.Params{
			{Key: "project_id", Value: fmt.Sprintf("%d", projectID)},
			{Key: "attachment_id", Value: fmt.Sprintf("%d", att.ID)},
		}
		DownloadAttachment(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "application/pdf", w.Result().Header.Get("Content-Type"))
		assert.Contains(t, w.Result().Header.Get("Content-Disposition"), "inline")
		assert.Contains(t, w.Result().Header.Get("Content-Disposition"), "report.pdf")
	})

	t.Run("TC-HDA02-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "GET", "/api/v1/projects/abc/attachments/1", nil, db)
		c.Params = gin.Params{
			{Key: "project_id", Value: "abc"},
			{Key: "attachment_id", Value: "1"},
		}
		DownloadAttachment(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HDA03-无效attachment_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		c, w := setupProjectContext(t, "GET", "/api/v1/projects/1/attachments/abc", nil, db)
		c.Params = gin.Params{
			{Key: "project_id", Value: "1"},
			{Key: "attachment_id", Value: "abc"},
		}
		DownloadAttachment(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HDA04-附件不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HDA04")
		path := fmt.Sprintf("/api/v1/projects/%d/attachments/99999", projectID)
		c, w := setupProjectContext(t, "GET", path, nil, db)
		c.Params = gin.Params{
			{Key: "project_id", Value: fmt.Sprintf("%d", projectID)},
			{Key: "attachment_id", Value: "99999"},
		}
		DownloadAttachment(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HDA05-附件归属不匹配", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectIDA := seedProjectViaService(t, db, "PRJ-HDA05-A")
		uploadDir, err := os.MkdirTemp("", "test-handler-download-*")
		require.NoError(t, err)
		defer os.RemoveAll(uploadDir)

		fileHeader, cleanupFile := createTestFileHandler(t, "a.pdf", "application/pdf", make([]byte, 512))
		defer cleanupFile()
		att, upErr := svc.UploadAttachment(t.Context(), db, projectIDA, fileHeader, "test-operator", uploadDir, 5)
		require.NoError(t, upErr)

		projectIDB := seedProjectViaService(t, db, "PRJ-HDA05-B")

		path := fmt.Sprintf("/api/v1/projects/%d/attachments/%d", projectIDB, att.ID)
		c, w := setupProjectContext(t, "GET", path, nil, db)
		c.Params = gin.Params{
			{Key: "project_id", Value: fmt.Sprintf("%d", projectIDB)},
			{Key: "attachment_id", Value: fmt.Sprintf("%d", att.ID)},
		}
		DownloadAttachment(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})
}

// =============================================================================
// TestHandler_ApproveProject — 审批项目 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                 | 前置条件                     | 预期HTTP | 预期Code                     | 预期status         |
// |-----------|---------------------|----------------------------|---------|-----------------------------|--------------------|
// | TC-HAPP01 | 审批通过              | pending_approval项目         | 200     | 0                           | "active"           |
// | TC-HAPP02 | 审批驳回              | pending_approval项目         | 200     | 0                           | "pending_approval" |
// | TC-HAPP03 | 无效project_id       | abc                        | 400     | ErrCodeParamValidation       | —                  |
// | TC-HAPP04 | 项目不存在            | ID=99999                   | 404     | ErrCodeNotFound              | —                  |
// | TC-HAPP05 | 非待审批状态          | active项目                  | 400     | ErrCodeProjectInvalidState   | —                  |

func TestHandler_ApproveProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HAPP01-审批通过", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HAPP01")
		// seedProjectViaService 强制设为 active，需回退到 pending_approval 以测试审批功能
		setProjectStatus(t, db, projectID, model.ProjectStatusPendingApproval)

		body := `{"approved":true,"comment":"审批通过"}`
		path := fmt.Sprintf("/api/v1/projects/%d/approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ApproveProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, "active", dataMap["status"])
	})

	t.Run("TC-HAPP02-审批驳回", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HAPP02")
		setProjectStatus(t, db, projectID, model.ProjectStatusPendingApproval)

		body := `{"approved":false,"comment":"审批驳回-信息不全"}`
		path := fmt.Sprintf("/api/v1/projects/%d/approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ApproveProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, model.ProjectStatusPendingApproval, dataMap["status"])
	})

	t.Run("TC-HAPP03-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body := `{"approved":true,"comment":""}`
		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/abc/approve", []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		ApproveProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HAPP04-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body := `{"approved":true,"comment":""}`
		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/99999/approve", []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		ApproveProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HAPP05-非待审批状态拒绝", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HAPP05")
		// 项目已处于 active 状态，不可审批

		body := `{"approved":true,"comment":""}`
		path := fmt.Sprintf("/api/v1/projects/%d/approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ApproveProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})
}

// =============================================================================
// TestHandler_ChangeProject — 项目变更申请 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 前置条件             | 预期HTTP | 预期Code                     |
// |----------|---------------------|--------------------|---------|-----------------------------|
// | TC-HCP01 | 正常变更申请          | active项目+budget变更 | 200     | 0                           |
// | TC-HCP02 | 空reason拒绝          | reason=""           | 400     | ErrCodeParamValidation       |
// | TC-HCP03 | 非active状态拒绝      | suspended项目        | 400     | ErrCodeProjectInvalidState   |
// | TC-HCP04 | 项目不存在            | ID=99999            | 404     | ErrCodeNotFound              |
// | TC-HCP05 | 无效project_id       | abc                 | 400     | ErrCodeParamValidation       |

func TestHandler_ChangeProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HCP01-正常变更申请", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCP01")

		// 构造与原始预算有差异的变更请求（人员费从 100000 调到 200000）
		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 200000, CalculationBasis: "人工"},
			{Category: model.BudgetCategoryDesign, Amount: 50000, CalculationBasis: "设计"},
		}
		req := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "预算金额调整",
		}
		body, _ := json.Marshal(req)

		path := fmt.Sprintf("/api/v1/projects/%d/change-request", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, "active", dataMap["status"])
	})

	t.Run("TC-HCP02-空reason拒绝", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCP02")

		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 300000, CalculationBasis: "人工"},
		}
		req := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "", // 空 reason
		}
		body, _ := json.Marshal(req)

		path := fmt.Sprintf("/api/v1/projects/%d/change-request", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HCP03-非active状态拒绝", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCP03")
		setProjectStatus(t, db, projectID, model.ProjectStatusSuspended)

		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 300000, CalculationBasis: "人工"},
		}
		req := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "暂停项目变更",
		}
		body, _ := json.Marshal(req)

		path := fmt.Sprintf("/api/v1/projects/%d/change-request", projectID)
		c, w := setupProjectContext(t, "PUT", path, body, db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeProjectInvalidState, resp.Code)
	})

	t.Run("TC-HCP04-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
		}
		req := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "变更原因",
		}
		body, _ := json.Marshal(req)

		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/99999/change-request", body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		ChangeProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HCP05-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body, _ := json.Marshal(service.ChangeRequestRequest{
			Reason: "原因",
		})

		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/abc/change-request", body, db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		ChangeProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})
}

// =============================================================================
// TestHandler_ChangeApproveProject — 变更审批 Handler
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                 | 前置条件                               | 预期HTTP | 预期Code                     |
// |-----------|---------------------|--------------------------------------|---------|-----------------------------|
// | TC-HCAP01 | 变更审批通过          | 有 change_request 记录的项目            | 200     | 0                           |
// | TC-HCAP02 | 变更审批驳回          | 有 change_request 记录的项目            | 200     | 0                           |
// | TC-HCAP03 | 无待审批变更          | active项目（无 change_request 记录）    | 400     | ErrCodeParamValidation       |
// | TC-HCAP04 | 项目不存在            | ID=99999                              | 404     | ErrCodeNotFound              |
// | TC-HCAP05 | 无效project_id       | abc                                   | 400     | ErrCodeParamValidation       |

func TestHandler_ChangeApproveProject(t *testing.T) {
	svc := service.NewProjectService()

	t.Run("TC-HCAP01-变更审批通过", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCAP01")

		// 先通过 service 层直接提交变更申请（创建 change_request 记录）
		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 200000, CalculationBasis: "人工"},
			{Category: model.BudgetCategoryDesign, Amount: 50000, CalculationBasis: "设计"},
		}
		applyChangeReq := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "变更审批测试",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, applyChangeReq, "test-operator")
		require.NoError(t, err, "ApplyChange 创建变更申请失败")

		body := `{"approved":true,"comment":"同意变更"}`
		path := fmt.Sprintf("/api/v1/projects/%d/change-approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeApproveProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, "active", dataMap["status"])
	})

	t.Run("TC-HCAP02-变更审批驳回", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCAP02")

		budgetItems := []service.BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 300000, CalculationBasis: "人工"},
		}
		applyChangeReq := service.ChangeRequestRequest{
			BudgetItems: &budgetItems,
			Reason:      "驳回测试",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, applyChangeReq, "test-operator")
		require.NoError(t, err, "ApplyChange 创建变更申请失败")

		body := `{"approved":false,"comment":"驳回变更"}`
		path := fmt.Sprintf("/api/v1/projects/%d/change-approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeApproveProject(svc)(c)

		assert.Equal(t, http.StatusOK, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.SuccessCode, resp.Code)
		dataMap, ok := resp.Data.(map[string]interface{})
		require.True(t, ok, "data 应为 JSON object")
		assert.Equal(t, "active", dataMap["status"])
	})

	t.Run("TC-HCAP03-无待审批变更", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		projectID := seedProjectViaService(t, db, "PRJ-HCAP03")
		// 项目为 active 但无 change_request 记录，变更审批应拒绝

		body := `{"approved":true,"comment":""}`
		path := fmt.Sprintf("/api/v1/projects/%d/change-approve", projectID)
		c, w := setupProjectContext(t, "PUT", path, []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: fmt.Sprintf("%d", projectID)}}
		ChangeApproveProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})

	t.Run("TC-HCAP04-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body := `{"approved":true,"comment":""}`
		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/99999/change-approve", []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: "99999"}}
		ChangeApproveProject(svc)(c)

		assert.Equal(t, http.StatusNotFound, w.Code)
		var resp model.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Equal(t, model.ErrCodeNotFound, resp.Code)
	})

	t.Run("TC-HCAP05-无效project_id", func(t *testing.T) {
		db, cleanup := setupProjectHandlerDB(t)
		defer cleanup()

		body := `{"approved":true,"comment":""}`
		c, w := setupProjectContext(t, "PUT", "/api/v1/projects/abc/change-approve", []byte(body), db)
		c.Params = gin.Params{{Key: "project_id", Value: "abc"}}
		ChangeApproveProject(svc)(c)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var resp model.Response
		json.Unmarshal(w.Body.Bytes(), &resp)
		assert.Equal(t, model.ErrCodeParamValidation, resp.Code)
	})
}

// ==================== 测试辅助函数 ====================

// stringPtrHandler 返回字符串指针，用于构建 UpdateProjectRequest
//
// @param s string 字符串值
// @return *string 字符串指针
func stringPtrHandler(s string) *string {
	return &s
}

// createTestFileHandler 创建测试用 multipart.FileHeader（Handler 层版本）
//
// 功能描述：为 handler 层附件测试创建合法的文件上传 header。
// 与 service 层的 createTestFileHeader 功能相同，但放在 handler 包以避免循环引用。
//
// @param t *testing.T 测试实例
// @param filename string 文件名
// @param mimeType string MIME 类型
// @param content []byte 文件内容
// @return *multipart.FileHeader 文件头
// @return func() 清理函数
func createTestFileHandler(t *testing.T, filename, mimeType string, content []byte) (*multipart.FileHeader, func()) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", filename)
	require.NoError(t, err, "创建 form file 失败")
	_, err = part.Write(content)
	require.NoError(t, err, "写入文件内容失败")
	writer.Close()

	req := httptest.NewRequest("POST", "/upload", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	err = req.ParseMultipartForm(32 << 20)
	require.NoError(t, err, "解析 multipart form 失败")

	file, header, err := req.FormFile("file")
	require.NoError(t, err, "获取 FormFile 失败")
	file.Close()

	header.Header.Set("Content-Type", mimeType)

	return header, func() {
		req.MultipartForm.RemoveAll()
	}
}
