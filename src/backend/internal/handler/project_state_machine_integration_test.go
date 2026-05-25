// 项目状态机集成测试
//
// 功能描述：通过构造完整 Gin 引擎 + 注册路由 + httptest 请求，验证 4 个状态操作端点的
// 端到端行为（Suspend/Resume/ApplyComplete/Accept），覆盖正常流转、幂等、非法转换、并发冲突等场景。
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
//	TC-SM01 正常暂停         — active → suspended，断言 200 + status="suspended"
//	TC-SM02 正常恢复         — suspended → active，断言 200 + status="active"
//	TC-SM03 申请结项（无文件）— active → pending_acceptance，断言 200
//	TC-SM04 验收通过         — pending_acceptance → completed，断言 200 + status="completed"
//	TC-SM05 验收驳回         — pending_acceptance → active，断言 200 + status="active"
//	TC-SM06 非法流转         — active 状态调用 AcceptProject，断言 400
//	TC-SM07 终态不可变更     — completed 状态调用 SuspendProject，断言 400
//	TC-SM08 幂等操作         — 已是 suspended 再次暂停，断言 200（直接返回）
//	TC-SM09 并发冲突         — UpdateStatusAtomic 返回 rowsAffected=0，断言 400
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

// ==================== 状态机路由注册 ====================

// setupStateMachineRouter 创建集成测试用 Gin 引擎并注册状态操作路由
//
// 功能描述：注册 Suspend/Resume/ApplyComplete/Accept 四个状态操作端点，
// 通过简化中间件注入 db/user_id/role/level 上下文值。
func setupStateMachineRouter(svc *service.ProjectService, gormDB *gorm.DB) *gin.Engine {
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
		tenant.PUT("/projects/:project_id/suspend", SuspendProject(svc))
		tenant.PUT("/projects/:project_id/resume", ResumeProject(svc))
		tenant.PUT("/projects/:project_id/apply-complete", CompleteProject(svc, "/tmp/test-uploads", 50))
		tenant.PUT("/projects/:project_id/accept", AcceptProject(svc))
	}

	return r
}

// ==================== 状态机 Mock 辅助 ====================

var smBaseTime = time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
var smStartDate = time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
var smEndDate = time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC)

// smMockProjectRow 构造项目行数据（状态可定制，复用 projectColumns）
func smMockProjectRow(projectID uint64, status string) *sqlmock.Rows {
	return sqlmock.NewRows(projectColumns).
		AddRow(projectID, "PRJ-001", "测试项目", "self_developed", 1000000.0, 100000.0,
			smStartDate, smEndDate, status, smBaseTime, smBaseTime)
}

// smMockMemberRows 构造成员 mock 行数据（复用 memberColumns）
func smMockMemberRows(projectID uint64) *sqlmock.Rows {
	return sqlmock.NewRows(memberColumns).
		AddRow(1, projectID, "pm-001", "manager", smBaseTime)
}

// smMockEmptyChangeLogRows 构造空变更日志行（复用 changeLogColumns）
func smMockEmptyChangeLogRows() *sqlmock.Rows {
	return sqlmock.NewRows(changeLogColumns)
}

// smExpectFindByID 期望一次 FindByID 查询
func smExpectFindByID(mock sqlmock.Sqlmock, projectID uint64, rows *sqlmock.Rows) {
	mock.ExpectQuery("SELECT \\* FROM.*project.*project_id.*ORDER BY.*LIMIT").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnRows(rows)
}

// smExpectUpdateStatusAtomic 期望一次 UpdateStatusAtomic（含 BEGIN/COMMIT）
//
// GORM Update("status", toStatus) 生成:
//
//	UPDATE `project` SET `status`=?,`updated_at`=? WHERE project_id = ? AND status = ?
func smExpectUpdateStatusAtomic(mock sqlmock.Sqlmock, rowsAffected int64) {
	mock.ExpectBegin()
	mock.ExpectExec("UPDATE.*project.*SET.*status.*WHERE.*project_id.*AND.*status").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, rowsAffected))
	mock.ExpectCommit()
}

// smExpectAssociations 期望预算 + 成员 + 变更日志的三连查询（复用 mockBudgetRows）
func smExpectAssociations(mock sqlmock.Sqlmock, projectID uint64) {
	mock.ExpectQuery("SELECT \\* FROM.*project_budget.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(mockBudgetRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_member.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(smMockMemberRows(projectID))
	mock.ExpectQuery("SELECT \\* FROM.*project_change_log.*project_id.*ORDER BY").
		WithArgs(sqlmock.AnyArg()).
		WillReturnRows(smMockEmptyChangeLogRows())
}

// =============================================================================
// 状态机集成测试集合
// =============================================================================

func TestProjectIntegration_StateMachine(t *testing.T) {
	t.Run("TC-SM01-正常暂停active到suspended返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. transitionStatus → FindByID → active 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 2. Status != target → isValidProjectStatusTransition(active,suspended)=true
		//    → UpdateStatusAtomic(1,active,suspended) → rowsAffected=1
		smExpectUpdateStatusAtomic(mock, 1)

		// 3. 重新查询 → suspended 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusSuspended))

		// 4. 预算+成员+变更日志
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/suspend", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusSuspended, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM02-正常恢复suspended到active返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → suspended 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusSuspended))

		// 2. UpdateStatusAtomic(suspended→active) → rowsAffected=1
		smExpectUpdateStatusAtomic(mock, 1)

		// 3. 重新查询 → active 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 4. 关联查询
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/resume", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM03-申请结项无文件active到pending_acceptance返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// ApplyComplete 不使用 transitionStatus，直接调用 repo

		// 1. projectRepo.FindByID → active 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 2. 文件列表为空 → 跳过文件处理
		// 3. UpdateStatusAtomic(active→pending_acceptance) → rowsAffected=1
		smExpectUpdateStatusAtomic(mock, 1)

		// 4. 重新查询 → pending_acceptance
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusPendingAcceptance))

		// 5. 关联查询
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/apply-complete", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusPendingAcceptance, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM04-验收通过pending_acceptance到completed返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// AcceptProject(accepted=true)

		// 1. FindByID → pending_acceptance 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusPendingAcceptance))

		// 2. accepted=true → UpdateStatusAtomic(pending_acceptance→completed) → rowsAffected=1
		smExpectUpdateStatusAtomic(mock, 1)

		// 3. changeLogRepo.Create(change_type="accept")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO.*project_change_log").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		// 4. 重新查询 → completed
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusCompleted))

		// 5. 关联查询（含 changeLog）
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"accepted": true,
			"comment":  "验收通过，质量达标",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/accept", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusCompleted, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM05-验收驳回pending_acceptance到active返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// AcceptProject(accepted=false)

		// 1. FindByID → pending_acceptance 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusPendingAcceptance))

		// 2. accepted=false → UpdateStatusAtomic(pending_acceptance→active) → rowsAffected=1
		smExpectUpdateStatusAtomic(mock, 1)

		// 3. changeLogRepo.Create(change_type="reject_acceptance")
		mock.ExpectBegin()
		mock.ExpectExec("INSERT INTO.*project_change_log").
			WillReturnResult(sqlmock.NewResult(2, 1))
		mock.ExpectCommit()

		// 4. 重新查询 → active
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 5. 关联查询
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"accepted": false,
			"comment":  "验收不通过，需整改",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/accept", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusActive, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM06-非法流转active状态调用验收返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// AcceptProject on active project → 状态不匹配

		// 1. FindByID → active 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 2. AcceptProject 检查 project.Status != pending_acceptance → ErrInvalidStateTransition
		//    不进入后续 DB 操作

		r := setupStateMachineRouter(svc, gormDB)

		body, _ := json.Marshal(map[string]interface{}{
			"accepted": true,
			"comment":  "尝试验收进行中的项目",
		})
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/accept", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectInvalidState, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM07-终态completed不可变更返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// SuspendProject on completed → 终态不可变更

		// 1. FindByID → completed 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusCompleted))

		// 2. transitionStatus: completed != suspended → 继续
		// 3. isValidProjectStatusTransition(completed, suspended) → from==completed → false
		//    → ErrInvalidStateTransition

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/suspend", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectInvalidState, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM08-幂等操作已是suspended再次暂停返回200", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// transitionStatus 发现 project.Status == targetStatus → 幂等直接返回

		// 1. FindByID → suspended 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusSuspended))

		// 2. project.Status == targetStatus("suspended") → 直接返回详情，不更新
		// 3. 关联查询（幂等分支仍然查询关联数据）
		smExpectAssociations(mock, 1)

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/suspend", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		resp := projectIntegrationAssertResponse(t, w, model.SuccessCode, http.StatusOK)
		data := resp.Data.(map[string]interface{})
		assert.Equal(t, model.ProjectStatusSuspended, data["status"])
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SM09-并发冲突UpdateStatusAtomic返回0行返回400", func(t *testing.T) {
		gormDB, mock, cleanup := newProjectIntegrationMockDB(t)
		defer cleanup()
		svc := service.NewProjectService()

		// 1. FindByID → active 状态
		smExpectFindByID(mock, 1, smMockProjectRow(1, model.ProjectStatusActive))

		// 2. isValidProjectStatusTransition(active,suspended)=true
		// 3. UpdateStatusAtomic → rowsAffected=0（并发冲突）
		smExpectUpdateStatusAtomic(mock, 0)

		// 4. rowsAffected==0 → ErrInvalidStateTransition，不继续查询

		r := setupStateMachineRouter(svc, gormDB)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects/1/suspend", nil)
		req.Header.Set("X-Test-Role", "R1")
		r.ServeHTTP(w, req)

		projectIntegrationAssertResponse(t, w, model.ErrCodeProjectInvalidState, http.StatusBadRequest)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
