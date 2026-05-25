// 项目变更留痕集成测试
//
// 功能描述：通过构造完整 Gin 引擎 + 注册路由 + httptest 请求，验证 ChangeProject 和
// ChangeApproveProject 两个端点的端到端行为。
//
// 作者：易研智云团队
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送真实 HTTP 请求
//	目标层：Project Handler（闭包注入）+ ProjectService + Repository（全部真实代码）
//	底层（Stub）：sqlmock 模拟 MySQL 数据库（含每写操作的自动 BEGIN/COMMIT）
//
// 测试用例表：
//
//	TC-CL01 变更申请-修改end_date     — 结束日期变更，断言 200
//	TC-CL02 变更申请-修改budget_items — 预算明细变更，断言 200
//	TC-CL03 变更审批通过             — 应用 end_date 变更，断言 200
//	TC-CL04 变更审批驳回             — 记录驳回日志，断言 200
//	TC-CL05 非active状态变更申请     — 断言 400
//	TC-CL06 变更无差异               — end_date 与当前值相同，断言 400
//	TC-CL07 无待审批变更时审批       — 断言 400
//	TC-CL08 缺少reason字段           — handler 直接校验，断言 400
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
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// ==================== 变更路由注册 ====================

// setupChangeLogRouter 创建集成测试用 Gin 引擎并注册变更申请和变更审批路由
//
// 功能描述：注册 ChangeProject / ChangeApproveProject 端点，通过简化中间件注入
// db/user_id/role/level 上下文值。
func setupChangeLogRouter(svc *service.ProjectService, gormDB *gorm.DB) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	r.Use(func(c *gin.Context) {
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

		c.Set("db", gormDB)
		c.Next()
	})

	tenant := r.Group("/api/v1")
	{
		tenant.PUT("/projects/:project_id/change-request", ChangeProject(svc))
		tenant.PUT("/projects/:project_id/change-request-approve", ChangeApproveProject(svc))
	}

	return r
}

// ==================== 变更 Mock 辅助 ====================

var clBaseTime = time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
var clStartDate = time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
var clEndDate = time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

// clMockActiveProjectRow 构造 active 状态项目行数据（复用 projectColumns，endDate=2025-12-31）
func clMockActiveProjectRow(projectID uint64) *sqlmock.Rows {
	return sqlmock.NewRows(projectColumns).
		AddRow(projectID, "PRJ-001", "测试项目", "self_developed", 1000000.0, 100000.0,
			clStartDate, clEndDate, model.ProjectStatusActive, clBaseTime, clBaseTime)
}

// clMockProjectRowWithStatus 构造指定状态项目行数据（复用 projectColumns）
func clMockProjectRowWithStatus(projectID uint64, status string) *sqlmock.Rows {
	return sqlmock.NewRows(projectColumns).
		AddRow(projectID, "PRJ-001", "测试项目", "self_developed", 1000000.0, 0.0,
			clStartDate, clEndDate, status, clBaseTime, clBaseTime)
}

// clMockMemberRows 构造项目成员行数据（复用 memberColumns）
func clMockMemberRows(projectID uint64) *sqlmock.Rows {
	return sqlmock.NewRows(memberColumns).
		AddRow(1, projectID, "pm-001", "manager", clBaseTime)
}

// clMockEmptyChangeLogRows 构造空变更日志行（复用 changeLogColumns）
func clMockEmptyChangeLogRows() *sqlmock.Rows {
	return sqlmock.NewRows(changeLogColumns)
}

// clMockChangeRequestRows 构造包含 end_date 变更 + 原因汇总的 change_request 日志行
//
// 功能描述：模拟一次 end_date 变更申请产生的两条 change_log 记录
// （一条 field_name="end_date" 记录变更明细，一条 field_name=nil 记录变更原因）。
func clMockChangeRequestRows(projectID uint64, oldDate, newDate, reason string) *sqlmock.Rows {
	fnEndDate := "end_date"
	return sqlmock.NewRows(changeLogColumns).
		AddRow(10, projectID, "change_request", &fnEndDate, &oldDate, &newDate, "pm-001", clBaseTime).
		AddRow(11, projectID, "change_request", nil, &reason, nil, "pm-001", clBaseTime)
}

// ==================== Mock 期望辅助函数 ====================

// clExpectFindByID 期望一次 FindByID 查询
func clExpectFindByID(mock sqlmock.Sqlmock, projectID uint64, rows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project.*project_id.*ORDER BY.*LIMIT").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)
}

// clExpectChangeLogCreate 期望一次 changeLogRepo.Create（含 BEGIN/COMMIT）
func clExpectChangeLogCreate(mock sqlmock.Sqlmock, lastInsertID int64) {
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO.*project_change_log").
		WillReturnResult(sqlmock.NewResult(lastInsertID, 1))
	mock.ExpectCommit()
}

// clExpectBudgetFindByProjectID 期望一次 budgetRepo.FindByProjectID（复用 mockBudgetRows）
func clExpectBudgetFindByProjectID(mock sqlmock.Sqlmock, projectID uint64) {
	mock.ExpectQuery("SELECT \\* FROM.*project_budget.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(mockBudgetRows(projectID))
}

// clExpectChangeLogFindByProjectID 期望一次 changeLogRepo.FindByProjectID（全部日志，按 created_at DESC）
func clExpectChangeLogFindByProjectID(mock sqlmock.Sqlmock, projectID uint64, rows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project_change_log.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(rows)
}

// clExpectFullAssociations 期望完整的关联三连查询（用于变更后返回详情）
func clExpectFullAssociations(mock sqlmock.Sqlmock, projectID uint64, changeLogRows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project_budget.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(mockBudgetRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_member.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(clMockMemberRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_change_log.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(changeLogRows)
}

// clExpectFindByProjectIDAndType 期望一次 FindByProjectIDAndType 查询（按 created_at ASC 排序）
func clExpectFindByProjectIDAndType(mock sqlmock.Sqlmock, projectID uint64, changeType string, rows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project_change_log.*project_id.*AND.*change_type.*ORDER BY").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)
}

// clExpectProjectUpdates 期望一次 projectRepo.Updates（含 BEGIN/COMMIT）
//
// GORM Updates(map) 在 Model(&model.Project{}) 模式下会自动追加 updated_at 列，生成:
//
//	UPDATE `project` SET `end_date`=?,`updated_at`=? WHERE project_id = ?
//
// WithArgs 使用 sqlmock.AnyArg() 匹配 3 个参数（end_date值、updated_at、project_id）。
func clExpectProjectUpdates(mock sqlmock.Sqlmock, rowsAffected int64) {
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE.*project.*SET.*WHERE.*project_id").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, rowsAffected))
	mock.ExpectCommit()
}

// =============================================================================
// 变更留痕集成测试集合
// =============================================================================

func TestProjectIntegration_ChangeLog(t *testing.T) {
	t.Run("TC-CL01-变更申请修改end_date返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApplyChange: req.BudgetItems=nil, req.EndDate="2026-06-30"

		// 1. projectRepo.FindByID → active（endDate=2025-12-31）
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. req.BudgetItems == nil → 不查预算

		// 3. req.EndDate != nil → 解析 "2026-06-30" → 与当前 "2025-12-31" 不同 → hasDiff=true
		//    changeLogRepo.Create(field_name="end_date" change_request)
		clExpectChangeLogCreate(mock, 1)

		// 4. req.NewManagerAccount == nil → 跳过

		// 5. hasDiff=true → changeLogRepo.Create(原因汇总记录)
		clExpectChangeLogCreate(mock, 2)

		// 6. 重新查询 project 详情（状态不变）
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 7. 关联查询（预算+成员+变更日志）
		clExpectFullAssociations(mock, 1, clMockEmptyChangeLogRows())

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"endDate": "2026-06-30",
			"reason":  "项目延期至次年6月",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL02-变更申请修改budget_items返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApplyChange: req.BudgetItems 有变更, req.EndDate=nil

		// 1. projectRepo.FindByID → active
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. req.BudgetItems != nil → budgetRepo.FindByProjectID → 当前预算（2项）
		clExpectBudgetFindByProjectID(mock, 1)

		// 3. 对比当前预算和新预算 → 不同 → hasDiff=true
		//    changeLogRepo.Create(field_name="budget_items" change_request)
		clExpectChangeLogCreate(mock, 1)

		// 4. req.EndDate == nil → 跳过

		// 5. hasDiff=true → changeLogRepo.Create(原因汇总记录)
		clExpectChangeLogCreate(mock, 2)

		// 6. 重新查询 project
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 7. 关联查询
		clExpectFullAssociations(mock, 1, clMockEmptyChangeLogRows())

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"budgetItems": []map[string]interface{}{
				{"category": "personnel", "amount": 700000.0, "calculationBasis": "11人*6月*10606"},
			},
			"reason": "人员增加，预算调整",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL03-变更审批通过应用end_date变更返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		oldDate := "2025-12-31"
		newDate := "2026-06-30"
		reason := "项目延期至次年6月"

		// ApproveChange(approved=true):

		// 1. projectRepo.FindByID → active（确认存在）
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. changeLogRepo.FindByProjectIDAndType(1, "change_request")
		//    返回两条：end_date 变更 + 原因汇总（按 created_at ASC）
		crs1 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectFindByProjectIDAndType(mock, 1, "change_request", crs1)

		// 3. changeLogRepo.FindByProjectID → 全部日志（无 change_approve/reject 记录，通过检查）
		crs2 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectChangeLogFindByProjectID(mock, 1, crs2)

		// 4. approved=true → 遍历 change_requests：
		//    - 跳过 field_name=nil（原因记录）
		//    - field_name="end_date" → projectRepo.Updates(1, {"end_date": newDate})
		clExpectProjectUpdates(mock, 1)

		// 5. changeLogRepo.Create(change_approve)
		clExpectChangeLogCreate(mock, 12)

		// 6. 重新查询 project
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 7. 关联查询
		crs3 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectFullAssociations(mock, 1, crs3)

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": true,
			"comment":  "同意延期",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request-approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL04-变更审批驳回返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		oldDate := "2025-12-31"
		newDate := "2026-06-30"
		reason := "项目延期至次年6月"

		// ApproveChange(approved=false):

		// 1. projectRepo.FindByID → active
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. FindByProjectIDAndType → 返回变更请求记录
		crs1 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectFindByProjectIDAndType(mock, 1, "change_request", crs1)

		// 3. FindByProjectID → 全部日志（无已审批记录）
		crs2 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectChangeLogFindByProjectID(mock, 1, crs2)

		// 4. approved=false → 仅记录 changeLogRepo.Create(change_approve_reject)
		clExpectChangeLogCreate(mock, 12)

		// 5. 重新查询
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 6. 关联查询
		crs3 := clMockChangeRequestRows(1, oldDate, newDate, reason)
		clExpectFullAssociations(mock, 1, crs3)

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": false,
			"comment":  "延期理由不充分，不予批准",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request-approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL05-非active状态变更申请返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApplyChange: FindByID → pending_approval（非 active）

		// 1. projectRepo.FindByID → pending_approval
		clExpectFindByID(mock, 1, clMockProjectRowWithStatus(1, model.ProjectStatusPendingApproval))

		// 2. project.Status != active → ErrProjectNotActive

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"endDate": "2026-06-30",
			"reason":  "尝试对未审批项目申请变更",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectInvalidState, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL06-变更无差异end_date与当前值相同返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApplyChange: req.EndDate="2025-12-31"（与当前 endDate 相同）

		// 1. projectRepo.FindByID → active（endDate=2025-12-31）
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. req.BudgetItems == nil → 跳过

		// 3. req.EndDate="2025-12-31" → 解析→与当前相同 → hasDiff 保持 false

		// 4. req.NewManagerAccount == nil → 跳过

		// 5. hasDiff=false → ErrChangeNoDiff

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"endDate": "2025-12-31",
			"reason":  "日期未变，应报无差异",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL07-无待审批变更时审批返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApproveChange: FindByProjectIDAndType 返回空

		// 1. projectRepo.FindByID → active（确认存在）
		clExpectFindByID(mock, 1, clMockActiveProjectRow(1))

		// 2. changeLogRepo.FindByProjectIDAndType → 空结果
		clExpectFindByProjectIDAndType(mock, 1, "change_request", clMockEmptyChangeLogRows())

		// 3. len(changeRequests)==0 → ErrChangeNoDiff

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": true,
			"comment":  "无变更可审批",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request-approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CL08-请求体缺少reason字段返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// handler 层直接校验 reason 非空 → 400，不进入 DB

		r := setupChangeLogRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"endDate": "2026-06-30",
			// reason 缺失
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/change-request", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
