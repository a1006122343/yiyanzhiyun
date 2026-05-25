// 项目审批流程集成测试
//
// 功能描述：通过构造完整 Gin 引擎 + 注册路由 + httptest 请求，验证 ApproveProject 端点的
// 端到端行为（审批通过/驳回/非法状态/不存在/参数缺失）。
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
//	TC-AP01 审批通过         — pending_approval → active，断言 200 + status="active"
//	TC-AP02 审批驳回         — pending_approval 驳回保持原状态，断言 200 + status="pending_approval"
//	TC-AP03 非待审批状态审批 — active 状态审批失败，断言 400
//	TC-AP04 项目不存在       — 断言 404
//	TC-AP05 缺少 approved 字段 — handler 直接校验，断言 400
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

// ==================== 审批路由注册 ====================

// setupApprovalRouter 创建集成测试用 Gin 引擎并注册审批路由
//
// 功能描述：注册 ApproveProject 端点，通过简化中间件注入 db/user_id/role/level 上下文值。
func setupApprovalRouter(svc *service.ProjectService, gormDB *gorm.DB) *gin.Engine {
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
		tenant.PUT("/projects/:project_id/approve", ApproveProject(svc))
	}

	return r
}

// ==================== 审批 Mock 辅助 ====================

var apBaseTime = time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
var apStartDate = time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
var apEndDate = time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

// apMockProjectRow 构造项目行数据（复用 projectColumns）
func apMockProjectRow(projectID uint64, status string) *sqlmock.Rows {
	return sqlmock.NewRows(projectColumns).
		AddRow(projectID, "PRJ-001", "测试项目", "self_developed", 1000000.0, 0.0,
			apStartDate, apEndDate, status, apBaseTime, apBaseTime)
}

// apMockMemberRows 构造项目成员行数据（复用 memberColumns）
func apMockMemberRows(projectID uint64) *sqlmock.Rows {
	return sqlmock.NewRows(memberColumns).
		AddRow(1, projectID, "pm-001", "manager", apBaseTime)
}

// apMockEmptyChangeLogRows 构造空变更日志行（复用 changeLogColumns）
func apMockEmptyChangeLogRows() *sqlmock.Rows {
	return sqlmock.NewRows(changeLogColumns)
}

// apExpectFindByID 期望一次 FindByID 查询
func apExpectFindByID(mock sqlmock.Sqlmock, projectID uint64, rows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project.*project_id.*ORDER BY.*LIMIT").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)
}

// apExpectUpdateStatusAtomic 期望一次 UpdateStatusAtomic（含 BEGIN/COMMIT）
//
// GORM Update("status", toStatus) 生成:
//
//	UPDATE `project` SET `status`=?,`updated_at`=? WHERE project_id = ? AND status = ?
func apExpectUpdateStatusAtomic(mock sqlmock.Sqlmock, rowsAffected int64) {
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE.*project.*SET.*status.*WHERE.*project_id.*AND.*status").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, rowsAffected))
	mock.ExpectCommit()
}

// apExpectChangeLogCreate 期望一次 changeLogRepo.Create（含 BEGIN/COMMIT）
func apExpectChangeLogCreate(mock sqlmock.Sqlmock, lastInsertID int64) {
	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO.*project_change_log").
		WillReturnResult(sqlmock.NewResult(lastInsertID, 1))
	mock.ExpectCommit()
}

// apExpectAssociations 期望预算 + 成员 + 变更日志的三连查询（复用 mockBudgetRows）
func apExpectAssociations(mock sqlmock.Sqlmock, projectID uint64) {
	mock.ExpectQuery("SELECT \\* FROM.*project_budget.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(mockBudgetRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_member.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(apMockMemberRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_change_log.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(apMockEmptyChangeLogRows())
}

// =============================================================================
// 审批流程集成测试集合
// =============================================================================

func TestProjectIntegration_Approval(t *testing.T) {
	t.Run("TC-AP01-审批通过pending_approval到active返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → pending_approval 状态
		apExpectFindByID(mock, 1, apMockProjectRow(1, model.ProjectStatusPendingApproval))

		// 2. approved=true → UpdateStatusAtomic(pending_approval→active) → rowsAffected=1
		apExpectUpdateStatusAtomic(mock, 1)

		// 3. changeLogRepo.Create(change_type="approve", operator_account="pm-001")
		apExpectChangeLogCreate(mock, 1)

		// 4. 重新查询 → active 状态
		apExpectFindByID(mock, 1, apMockProjectRow(1, model.ProjectStatusActive))

		// 5. 关联查询
		apExpectAssociations(mock, 1)

		r := setupApprovalRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": true,
			"comment":  "审批通过，准予立项",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-User-ID", "pm-001")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-AP02-审批驳回保持pending_approval状态返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → pending_approval 状态
		apExpectFindByID(mock, 1, apMockProjectRow(1, model.ProjectStatusPendingApproval))

		// 2. approved=false → 不调用 UpdateStatusAtomic，跳过状态更新

		// 3. changeLogRepo.Create(change_type="reject")
		apExpectChangeLogCreate(mock, 1)

		// 4. 重新查询 → 状态保持 pending_approval
		apExpectFindByID(mock, 1, apMockProjectRow(1, model.ProjectStatusPendingApproval))

		// 5. 关联查询
		apExpectAssociations(mock, 1)

		r := setupApprovalRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": false,
			"comment":  "材料不完整，请补充后重新提交",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusPendingApproval, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-AP03-非待审批状态审批返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → active 状态（非 pending_approval）
		apExpectFindByID(mock, 1, apMockProjectRow(1, model.ProjectStatusActive))

		// 2. ApproveProject 检查 project.Status != pending_approval → ErrInvalidStateTransition

		r := setupApprovalRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": true,
			"comment":  "尝试审批进行中的项目",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectInvalidState, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-AP04-审批不存在的项目返回404", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → 空结果 → gorm.ErrRecordNotFound
		mock.ExpectQuery("SELECT \\* FROM.*project.*project_id.*ORDER BY.*LIMIT").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(projectColumns))

		r := setupApprovalRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"approved": true,
			"comment":  "审批不存在的项目",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/999/approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeNotFound, http.StatusNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-AP05-请求体缺少approved字段返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// handler 层直接校验 body 中是否包含 "approved" 字段 → 400
		// 不进入 DB 层

		r := setupApprovalRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"comment": "没有 approved 字段的请求",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/approve", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeParamValidation, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
