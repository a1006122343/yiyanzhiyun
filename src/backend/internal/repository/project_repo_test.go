// 项目相关仓储单元测试
//
// 功能描述：覆盖 ProjectRepo、ProjectBudgetRepo、ProjectAttachmentRepo、
//
//	ProjectChangeLogRepo、ProjectMemberRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
//
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法至少覆盖正常路径+异常路径）
//	黑盒 — 等价类划分（找到/未找到、有数据/空数据）+ 边界值分析（page/size边界）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//	特色 — 项目仓储直接使用 DB()，不涉及租户 Schema 切换，sqlmock 匹配简单表名
package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// =============================================================================
// GORM 列名辅助函数 — 与 model 结构体字段对应（snake_case）
// =============================================================================

// projectColumns 返回 Project 表的 GORM 列名（共 11 列）
func projectColumns() []string {
	return []string{
		"project_id", "project_code", "name", "type",
		"budget_total", "used_budget", "start_date", "end_date",
		"status", "created_at", "updated_at",
	}
}

// projectBudgetColumns 返回 ProjectBudget 表的 GORM 列名（共 7 列）
func projectBudgetColumns() []string {
	return []string{
		"id", "project_id", "category", "category_name",
		"amount", "calculation_basis", "created_at",
	}
}

// projectAttachmentColumns 返回 ProjectAttachment 表的 GORM 列名（共 9 列）
func projectAttachmentColumns() []string {
	return []string{
		"id", "project_id", "filename", "original_name",
		"file_path", "file_size", "mime_type", "uploaded_by", "created_at",
	}
}

// projectChangeLogColumns 返回 ProjectChangeLog 表的 GORM 列名（共 8 列）
func projectChangeLogColumns() []string {
	return []string{
		"id", "project_id", "change_type", "field_name",
		"old_value", "new_value", "operator_account", "created_at",
	}
}

// projectMemberColumns 返回 ProjectMember 表的 GORM 列名（共 5 列）
func projectMemberColumns() []string {
	return []string{
		"id", "project_id", "user_account", "role", "created_at",
	}
}

// newTestProject 创建测试用项目对象（ProjectID=0，由 GORM 自动生成）
func newTestProject() *model.Project {
	now := fixedTime()
	return &model.Project{
		ProjectCode: "PRJ-001",
		Name:        "测试项目",
		Type:        model.ProjectTypeSelfDev,
		BudgetTotal: 100000.00,
		StartDate:   now,
		EndDate:     now,
		Status:      model.ProjectStatusActive,
		CreatedAt:   now,
	}
}

// =============================================================================
// TestProjectRepo_Create — 创建项目
// =============================================================================

// TestProjectRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：ProjectID 为 autoIncrement，零值时 GORM 不会将其写入 INSERT（共 10 个参数）
func TestProjectRepo_Create(t *testing.T) {
	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project` (project_code,name,type,budget_total,used_budget,
				//   start_date,end_date,status,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)
				// ProjectID 为零值时不会出现在 INSERT 中 → 共 10 个参数
				mock.ExpectExec("INSERT INTO.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "创建失败-P2异常路径（数据库错误）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("duplicate entry for key 'project.project_code'"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			// 每次测试使用全新的 Project 对象，避免前一个用例污染 ProjectID
			project := newTestProject()
			err := repo.Create(project)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_FindByID — 根据项目 ID 查找项目
// =============================================================================

// TestProjectRepo_FindByID 覆盖 FindByID 方法的两条路径
//
// 白盒路径：
//
//	P1 — Where("project_id = ?").First() 返回项目 → *Project + nil
//	P2 — First 未命中 → nil + gorm.ErrRecordNotFound
func TestProjectRepo_FindByID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		id        uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantProj  *model.Project
		wantErr   bool
	}{
		{
			name: "找到项目-P1正常路径",
			id:   1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "测试项目", "self_developed",
						100000.00, 0.00, now, now, "active", now, now)
				// GORM Where("project_id = ?").First(): 参数为 [id, LIMIT 1]
				mock.ExpectQuery("project_id").
					WithArgs(uint64(1), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantProj: &model.Project{
				ProjectID: 1, ProjectCode: "PRJ-001", Name: "测试项目",
				Type: "self_developed", BudgetTotal: 100000.00,
				StartDate: now, EndDate: now, Status: "active",
				CreatedAt: now, UpdatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "项目不存在-P2异常路径",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectColumns())
				mock.ExpectQuery("project_id").
					WithArgs(uint64(999), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantProj: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			got, err := repo.FindByID(tt.id)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantProj.ProjectID, got.ProjectID)
				assert.Equal(t, tt.wantProj.ProjectCode, got.ProjectCode)
				assert.Equal(t, tt.wantProj.Name, got.Name)
				assert.Equal(t, tt.wantProj.Status, got.Status)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_FindByCode — 根据项目编号查找项目
// =============================================================================

// TestProjectRepo_FindByCode 覆盖 FindByCode 方法的两条路径
//
// 白盒路径：
//
//	P1 — Where("project_code = ?").First() 返回项目 → *Project + nil
//	P2 — First 未命中 → nil + gorm.ErrRecordNotFound
func TestProjectRepo_FindByCode(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		code      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantProj  *model.Project
		wantErr   bool
	}{
		{
			name: "找到项目-P1正常路径",
			code: "PRJ-001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "测试项目", "self_developed",
						100000.00, 0.00, now, now, "active", now, now)
				// GORM Where("project_code = ?").First(): 参数为 [code, LIMIT 1]
				mock.ExpectQuery("project_code").
					WithArgs("PRJ-001", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantProj: &model.Project{
				ProjectID: 1, ProjectCode: "PRJ-001", Name: "测试项目",
				Type: "self_developed", BudgetTotal: 100000.00,
				StartDate: now, EndDate: now, Status: "active",
				CreatedAt: now, UpdatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "项目不存在-P2异常路径",
			code: "NONEXIST",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectColumns())
				mock.ExpectQuery("project_code").
					WithArgs("NONEXIST", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantProj: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			got, err := repo.FindByCode(tt.code)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantProj.ProjectCode, got.ProjectCode)
				assert.Equal(t, tt.wantProj.Name, got.Name)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_CheckCodeExists — 检查项目编号是否存在
// =============================================================================

// TestProjectRepo_CheckCodeExists 覆盖 CheckCodeExists 方法的三条路径
//
// 白盒路径：
//
//	P1 — Count > 0 → true + nil（编号已存在）
//	P2 — Count = 0 → false + nil（编号不存在）
//	P3 — Count 失败 → false + error（数据库错误）
func TestProjectRepo_CheckCodeExists(t *testing.T) {
	tests := []struct {
		name       string
		code       string
		mockSetup  func(mock sqlmock.Sqlmock)
		wantExists bool
		wantErr    bool
	}{
		{
			name: "编号已存在-P1正常路径",
			code: "PRJ-001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1))
				// GORM Model(&Project{}).Where("project_code = ?").Count()
				mock.ExpectQuery("count\\(\\*\\)").
					WithArgs("PRJ-001").
					WillReturnRows(countRows)
			},
			wantExists: true,
			wantErr:    false,
		},
		{
			name: "编号不存在-P2正常路径（count=0）",
			code: "NEW-CODE",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0))
				mock.ExpectQuery("count\\(\\*\\)").
					WithArgs("NEW-CODE").
					WillReturnRows(countRows)
			},
			wantExists: false,
			wantErr:    false,
		},
		{
			name: "数据库错误-P3异常路径",
			code: "PRJ-001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\)").
					WithArgs("PRJ-001").
					WillReturnError(errors.New("table does not exist"))
			},
			wantExists: false,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			exists, err := repo.CheckCodeExists(tt.code)
			if tt.wantErr {
				assert.Error(t, err)
				assert.False(t, exists)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantExists, exists)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_ListWithFilter — 按条件分页查询项目列表
// =============================================================================

// TestProjectRepo_ListWithFilter 覆盖 ListWithFilter 方法的七条路径
//
// 白盒路径：
//
//	P1 — 无筛选条件，Count + Find 正常返回 → 项目列表 + total + nil
//	P2 — 有筛选条件，正常返回 → 项目列表 + total + nil
//	P3 — 无筛选条件，空结果 → 空列表 + total=0 + nil（边界值）
//	P4 — 全筛选条件组合 → 项目列表 + total + nil
//	P5 — Count 失败 → nil + 0 + error
//	P6 — Find 失败 → nil + 0 + error
//	P7 — page/pageSize 边界值保护（page=0→1, pageSize=0→20）
//
// 注意：GORM v1.31.x 在 Offset(0) 时不生成 OFFSET 子句，仅 LIMIT ?
func TestProjectRepo_ListWithFilter(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name        string
		page        int
		pageSize    int
		status      string
		projectType string
		keyword     string
		mockSetup   func(mock sqlmock.Sqlmock)
		wantLen     int
		wantTotal   int64
		wantErr     bool
	}{
		{
			name:        "无筛选条件-有结果-P1正常路径",
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(3))
				mock.ExpectQuery("count\\(\\*\\)").
					WillReturnRows(countRows)
				// offset=0 时不生成 OFFSET 子句，仅 LIMIT ? → 1 个参数
				projRows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "项目A", "self_developed",
						100000.00, 5000.00, now, now, "active", now, now).
					AddRow(uint64(2), "PRJ-002", "项目B", "commissioned",
						200000.00, 0.00, now, now, "pending_approval", now, now).
					AddRow(uint64(3), "PRJ-003", "项目C", "cooperative",
						150000.00, 80000.00, now, now, "active", now, now)
				mock.ExpectQuery("created_at DESC").
					WithArgs(20).
					WillReturnRows(projRows)
			},
			wantLen:   3,
			wantTotal: 3,
			wantErr:   false,
		},
		{
			name:        "status筛选-有结果-P2条件过滤路径",
			page:        1,
			pageSize:    20,
			status:      "active",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(2))
				mock.ExpectQuery("count\\(\\*\\)").
					WithArgs("active").
					WillReturnRows(countRows)
				projRows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "项目A", "self_developed",
						100000.00, 5000.00, now, now, "active", now, now).
					AddRow(uint64(3), "PRJ-003", "项目C", "cooperative",
						150000.00, 80000.00, now, now, "active", now, now)
				// WHERE status = ? ... LIMIT ? → 2 个参数（status + limit）
				mock.ExpectQuery("created_at DESC").
					WithArgs("active", 20).
					WillReturnRows(projRows)
			},
			wantLen:   2,
			wantTotal: 2,
			wantErr:   false,
		},
		{
			name:        "无筛选条件-空结果-P3边界值（无数据）",
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(0))
				mock.ExpectQuery("count\\(\\*\\)").
					WillReturnRows(countRows)
				projRows := sqlmock.NewRows(projectColumns())
				mock.ExpectQuery("created_at DESC").
					WithArgs(20).
					WillReturnRows(projRows)
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   false,
		},
		{
			name:        "全筛选条件-有结果-P4组合过滤路径",
			page:        1,
			pageSize:    10,
			status:      "active",
			projectType: "self_developed",
			keyword:     "项目",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1))
				// WHERE status = ? AND type = ? AND (project_code LIKE ? OR name LIKE ?)
				mock.ExpectQuery("count\\(\\*\\)").
					WithArgs("active", "self_developed", "%项目%", "%项目%").
					WillReturnRows(countRows)
				projRows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "测试项目", "self_developed",
						100000.00, 5000.00, now, now, "active", now, now)
				// WHERE ... LIMIT ? → 5 个参数（4 个 WHERE + 1 个 limit）
				mock.ExpectQuery("created_at DESC").
					WithArgs("active", "self_developed", "%项目%", "%项目%", 10).
					WillReturnRows(projRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantErr:   false,
		},
		{
			name:        "数据库错误-Count失败-P5异常路径",
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\)").
					WillReturnError(errors.New("connection refused"))
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   true,
		},
		{
			name:        "数据库错误-Find失败-P6异常路径",
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(3))
				mock.ExpectQuery("count\\(\\*\\)").
					WillReturnRows(countRows)
				mock.ExpectQuery("created_at DESC").
					WithArgs(20).
					WillReturnError(errors.New("read timeout"))
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   true,
		},
		{
			name:        "page和pageSize边界值保护-P7边界值",
			page:        0,
			pageSize:    0,
			status:      "",
			projectType: "",
			keyword:     "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// page=0→1, pageSize=0→20（内部边界值保护），offset=0
				countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(int64(1))
				mock.ExpectQuery("count\\(\\*\\)").
					WillReturnRows(countRows)
				projRows := sqlmock.NewRows(projectColumns()).
					AddRow(uint64(1), "PRJ-001", "项目A", "self_developed",
						100000.00, 0.00, now, now, "active", now, now)
				// 经边界值保护后 pageSize = 20，仅 LIMIT ?
				mock.ExpectQuery("created_at DESC").
					WithArgs(20).
					WillReturnRows(projRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			got, total, err := repo.ListWithFilter(tt.page, tt.pageSize, tt.status, tt.projectType, tt.keyword)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
				assert.Equal(t, int64(0), total)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
				assert.Equal(t, tt.wantTotal, total)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_Updates — 按项目 ID 部分更新项目字段
// =============================================================================

// TestProjectRepo_Updates 覆盖 Updates 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Updates 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Updates 失败（事务 Begin→Exec→Rollback） → 返回 error
func TestProjectRepo_Updates(t *testing.T) {
	updates := map[string]interface{}{
		"name":   "更新后的项目名",
		"status": "completed",
	}

	tests := []struct {
		name      string
		id        uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "更新成功-P1正常路径",
			id:   1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// UPDATE `project` SET `name`=?,`status`=?,`updated_at`=? WHERE project_id = ?
				// 参数：name, status, updated_at, id = 4 个
				mock.ExpectExec("UPDATE.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "更新失败-P2异常路径（数据库错误）",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("record not found"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			err := repo.Updates(tt.id, updates)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectRepo_UpdateStatusAtomic — 原子更新项目状态
// =============================================================================

// TestProjectRepo_UpdateStatusAtomic 覆盖 UpdateStatusAtomic 方法的三条路径
//
// 白盒路径：
//
//	P1 — RowsAffected = 1（状态更新成功） → 1 + nil
//	P2 — RowsAffected = 0（并发冲突，前置条件不满足） → 0 + nil
//	P3 — GORM Update 失败（数据库错误） → 0 + error
func TestProjectRepo_UpdateStatusAtomic(t *testing.T) {
	tests := []struct {
		name             string
		id               uint64
		fromStatus       string
		toStatus         string
		mockSetup        func(mock sqlmock.Sqlmock)
		wantRowsAffected int64
		wantErr          bool
	}{
		{
			name:       "更新成功-P1正常路径（RowsAffected=1）",
			id:         1,
			fromStatus: "active",
			toStatus:   "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// UPDATE `project` SET `status`=?,`updated_at`=? WHERE project_id = ? AND status = ?
				// 参数：toStatus, updatedAt, id, fromStatus = 4 个
				mock.ExpectExec("UPDATE.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantRowsAffected: 1,
			wantErr:          false,
		},
		{
			name:       "并发冲突-P2前置条件不满足（RowsAffected=0）",
			id:         1,
			fromStatus: "active",
			toStatus:   "completed",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
			},
			wantRowsAffected: 0,
			wantErr:          false,
		},
		{
			name:       "数据库错误-P3异常路径",
			id:         1,
			fromStatus: "active",
			toStatus:   "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE.*`project`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("connection lost"))
				mock.ExpectRollback()
			},
			wantRowsAffected: 0,
			wantErr:          true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectRepo(gormDB)
			rowsAffected, err := repo.UpdateStatusAtomic(tt.id, tt.fromStatus, tt.toStatus)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantRowsAffected, rowsAffected)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectBudgetRepo_BatchCreate — 批量创建预算明细
// =============================================================================

// TestProjectBudgetRepo_BatchCreate 覆盖 BatchCreate 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：ID 为 autoIncrement，零值时不会写入 INSERT（共 6 个参数）
func TestProjectBudgetRepo_BatchCreate(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "批量创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project_budget` (project_id,category,category_name,amount,calculation_basis,created_at) VALUES (?,?,?,?,?,?)
				// ID 为零值时不会出现在 INSERT 中 → 共 6 个参数
				mock.ExpectExec("INSERT INTO.*`project_budget`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "批量创建失败-P2异常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_budget`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("foreign key constraint fails"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectBudgetRepo(gormDB)
			// 每次测试使用全新切片，避免前一个用例污染 ID
			items := []model.ProjectBudget{
				{
					ProjectID:        1,
					Category:         model.BudgetCategoryPersonnel,
					CategoryName:     "人员人工费用",
					Amount:           50000.00,
					CalculationBasis: "2人*25000元/月",
					CreatedAt:        now,
				},
			}
			err := repo.BatchCreate(items)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectBudgetRepo_FindByProjectID — 根据项目 ID 查询预算明细
// =============================================================================

// TestProjectBudgetRepo_FindByProjectID 覆盖 FindByProjectID 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 预算列表 + nil
//	P2 — Find 返回空 → 空列表 + nil（边界值：项目无预算）
//	P3 — Find 失败 → nil + error
func TestProjectBudgetRepo_FindByProjectID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		projectID uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantErr   bool
	}{
		{
			name:      "有结果-P1正常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectBudgetColumns()).
					AddRow(uint64(1), uint64(1), "personnel", "人员人工费用", 50000.00, "2人*25000", now).
					AddRow(uint64(2), uint64(1), "equipment_trial", "装备调试费用", 30000.00, "设备租赁", now)
				// GORM Where("project_id = ?").Order("id ASC").Find()
				mock.ExpectQuery("project_budget").
					WithArgs(uint64(1)).
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name:      "空结果-P2边界值（项目无预算）",
			projectID: 999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectBudgetColumns())
				mock.ExpectQuery("project_budget").
					WithArgs(uint64(999)).
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name:      "数据库错误-P3异常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("project_budget").
					WithArgs(uint64(1)).
					WillReturnError(errors.New("table read error"))
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectBudgetRepo(gormDB)
			got, err := repo.FindByProjectID(tt.projectID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectBudgetRepo_DeleteByProjectID — 根据项目 ID 删除预算明细
// =============================================================================

// TestProjectBudgetRepo_DeleteByProjectID 覆盖 DeleteByProjectID 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Delete 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Delete 失败（事务 Begin→Exec→Rollback） → 返回 error
func TestProjectBudgetRepo_DeleteByProjectID(t *testing.T) {
	tests := []struct {
		name      string
		projectID uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name:      "删除成功-P1正常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DELETE FROM `project_budget` WHERE project_id = ?
				mock.ExpectExec("DELETE FROM.*`project_budget`").
					WithArgs(sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(0, 3))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:      "删除失败-P2异常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("DELETE FROM.*`project_budget`").
					WithArgs(sqlmock.AnyArg()).
					WillReturnError(errors.New("lock wait timeout"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectBudgetRepo(gormDB)
			err := repo.DeleteByProjectID(tt.projectID)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectAttachmentRepo_Create — 创建附件记录
// =============================================================================

// TestProjectAttachmentRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：ID 为 autoIncrement，零值时不会写入 INSERT（共 8 个参数）
func TestProjectAttachmentRepo_Create(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project_attachment` (project_id,filename,original_name,
				//   file_path,file_size,mime_type,uploaded_by,created_at) VALUES (?,?,?,?,?,?,?,?)
				// ID 为零值时不会出现在 INSERT 中 → 共 8 个参数
				mock.ExpectExec("INSERT INTO.*`project_attachment`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "创建失败-P2异常路径（数据库错误）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_attachment`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("disk full"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectAttachmentRepo(gormDB)
			// 每次测试使用全新对象
			attachment := &model.ProjectAttachment{
				ProjectID:    1,
				Filename:     "budget_report_uuid.pdf",
				OriginalName: "预算报告.pdf",
				FilePath:     "/uploads/projects/1/budget_report_uuid.pdf",
				FileSize:     204800,
				MimeType:     "application/pdf",
				UploadedBy:   "admin",
				CreatedAt:    now,
			}
			err := repo.Create(attachment)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectAttachmentRepo_FindByProjectID — 根据项目 ID 查询附件列表
// =============================================================================

// TestProjectAttachmentRepo_FindByProjectID 覆盖 FindByProjectID 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 附件列表 + nil
//	P2 — Find 返回空 → 空列表 + nil（边界值：项目无附件）
//	P3 — Find 失败 → nil + error
func TestProjectAttachmentRepo_FindByProjectID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		projectID uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantErr   bool
	}{
		{
			name:      "有结果-P1正常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectAttachmentColumns()).
					AddRow(uint64(1), uint64(1), "report.pdf", "报告.pdf", "/uploads/report.pdf", int64(102400), "application/pdf", "admin", now).
					AddRow(uint64(2), uint64(1), "image.png", "图片.png", "/uploads/image.png", int64(51200), "image/png", "admin", now)
				// GORM Where("project_id = ?").Order("id ASC").Find()
				mock.ExpectQuery("project_attachment").
					WithArgs(uint64(1)).
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name:      "空结果-P2边界值（项目无附件）",
			projectID: 999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectAttachmentColumns())
				mock.ExpectQuery("project_attachment").
					WithArgs(uint64(999)).
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name:      "数据库错误-P3异常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("project_attachment").
					WithArgs(uint64(1)).
					WillReturnError(errors.New("table corrupted"))
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectAttachmentRepo(gormDB)
			got, err := repo.FindByProjectID(tt.projectID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectAttachmentRepo_FindByID — 根据附件 ID 查找附件
// =============================================================================

// TestProjectAttachmentRepo_FindByID 覆盖 FindByID 方法的两条路径
//
// 白盒路径：
//
//	P1 — Where("id = ?").First() 返回附件 → *ProjectAttachment + nil
//	P2 — First 未命中 → nil + gorm.ErrRecordNotFound
func TestProjectAttachmentRepo_FindByID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		id        uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantAtt   *model.ProjectAttachment
		wantErr   bool
	}{
		{
			name: "找到附件-P1正常路径",
			id:   1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectAttachmentColumns()).
					AddRow(uint64(1), uint64(1), "report.pdf", "报告.pdf", "/uploads/report.pdf", int64(102400), "application/pdf", "admin", now)
				// GORM Where("id = ?").First(): 参数为 [id, LIMIT 1]
				mock.ExpectQuery("project_attachment").
					WithArgs(uint64(1), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantAtt: &model.ProjectAttachment{
				ID: 1, ProjectID: 1, Filename: "report.pdf", OriginalName: "报告.pdf",
				FilePath: "/uploads/report.pdf", FileSize: 102400,
				MimeType: "application/pdf", UploadedBy: "admin", CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "附件不存在-P2异常路径",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectAttachmentColumns())
				mock.ExpectQuery("project_attachment").
					WithArgs(uint64(999), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantAtt: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectAttachmentRepo(gormDB)
			got, err := repo.FindByID(tt.id)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantAtt.ID, got.ID)
				assert.Equal(t, tt.wantAtt.Filename, got.Filename)
				assert.Equal(t, tt.wantAtt.OriginalName, got.OriginalName)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectAttachmentRepo_DeleteByID — 根据附件 ID 删除附件
// =============================================================================

// TestProjectAttachmentRepo_DeleteByID 覆盖 DeleteByID 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Delete 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Delete 失败（事务 Begin→Exec→Rollback） → 返回 error
func TestProjectAttachmentRepo_DeleteByID(t *testing.T) {
	tests := []struct {
		name      string
		id        uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "删除成功-P1正常路径",
			id:   1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// DELETE FROM `project_attachment` WHERE id = ?
				mock.ExpectExec("DELETE FROM.*`project_attachment`").
					WithArgs(sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "删除失败-P2异常路径",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("DELETE FROM.*`project_attachment`").
					WithArgs(sqlmock.AnyArg()).
					WillReturnError(errors.New("permission denied"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectAttachmentRepo(gormDB)
			err := repo.DeleteByID(tt.id)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectChangeLogRepo_Create — 创建变更日志记录
// =============================================================================

// TestProjectChangeLogRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：ID 为 autoIncrement，零值时不会写入 INSERT（共 7 个参数）
func TestProjectChangeLogRepo_Create(t *testing.T) {
	now := fixedTime()
	fieldName := "name"
	oldVal := "旧名称"
	newVal := "新名称"

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project_change_log` (project_id,change_type,field_name,
				//   old_value,new_value,operator_account,created_at) VALUES (?,?,?,?,?,?,?)
				// ID 为零值时不会出现在 INSERT 中 → 共 7 个参数
				mock.ExpectExec("INSERT INTO.*`project_change_log`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "创建失败-P2异常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_change_log`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("foreign key violation"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectChangeLogRepo(gormDB)
			// 每次测试使用全新对象
			changeLog := &model.ProjectChangeLog{
				ProjectID:       1,
				ChangeType:      "field_update",
				FieldName:       &fieldName,
				OldValue:        &oldVal,
				NewValue:        &newVal,
				OperatorAccount: "admin",
				CreatedAt:       now,
			}
			err := repo.Create(changeLog)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectChangeLogRepo_FindByProjectID — 根据项目 ID 查询变更日志
// =============================================================================

// TestProjectChangeLogRepo_FindByProjectID 覆盖 FindByProjectID 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 变更日志列表 + nil
//	P2 — Find 返回空 → 空列表 + nil（边界值：项目无变更记录）
//	P3 — Find 失败 → nil + error
func TestProjectChangeLogRepo_FindByProjectID(t *testing.T) {
	now := fixedTime()
	fieldName := "status"
	oldVal := "active"
	newVal := "suspended"

	tests := []struct {
		name      string
		projectID uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantErr   bool
	}{
		{
			name:      "有结果-P1正常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectChangeLogColumns()).
					AddRow(uint64(1), uint64(1), "status_change", &fieldName, &oldVal, &newVal, "admin", now).
					AddRow(uint64(2), uint64(1), "field_update", &fieldName, &oldVal, &newVal, "admin", now)
				// GORM Where("project_id = ?").Order("created_at DESC").Find()
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(1)).
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name:      "空结果-P2边界值（项目无变更记录）",
			projectID: 999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectChangeLogColumns())
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(999)).
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name:      "数据库错误-P3异常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(1)).
					WillReturnError(errors.New("index corruption"))
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectChangeLogRepo(gormDB)
			got, err := repo.FindByProjectID(tt.projectID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectChangeLogRepo_FindByProjectIDAndType — 根据项目 ID 和类型查询变更日志
// =============================================================================

// TestProjectChangeLogRepo_FindByProjectIDAndType 覆盖 FindByProjectIDAndType 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 变更日志列表 + nil
//	P2 — Find 返回空 → 空列表 + nil（边界值：无匹配记录）
//	P3 — Find 失败 → nil + error
func TestProjectChangeLogRepo_FindByProjectIDAndType(t *testing.T) {
	now := fixedTime()
	fieldName := "budget_total"
	oldVal := "100000.00"
	newVal := "150000.00"

	tests := []struct {
		name       string
		projectID  uint64
		changeType string
		mockSetup  func(mock sqlmock.Sqlmock)
		wantLen    int
		wantErr    bool
	}{
		{
			name:       "有结果-P1正常路径",
			projectID:  1,
			changeType: "budget_change",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectChangeLogColumns()).
					AddRow(uint64(1), uint64(1), "budget_change", &fieldName, &oldVal, &newVal, "admin", now)
				// GORM Where("project_id = ? AND change_type = ?").Order("created_at ASC").Find()
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(1), "budget_change").
					WillReturnRows(rows)
			},
			wantLen: 1,
			wantErr: false,
		},
		{
			name:       "空结果-P2边界值（无匹配记录）",
			projectID:  1,
			changeType: "nonexistent_type",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectChangeLogColumns())
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(1), "nonexistent_type").
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name:       "数据库错误-P3异常路径",
			projectID:  1,
			changeType: "budget_change",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("project_change_log").
					WithArgs(uint64(1), "budget_change").
					WillReturnError(errors.New("read error"))
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectChangeLogRepo(gormDB)
			got, err := repo.FindByProjectIDAndType(tt.projectID, tt.changeType)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectMemberRepo_Create — 创建项目成员记录
// =============================================================================

// TestProjectMemberRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：ID 为 autoIncrement，零值时不会写入 INSERT（共 4 个参数）
func TestProjectMemberRepo_Create(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project_member` (project_id,user_account,role,created_at) VALUES (?,?,?,?)
				// ID 为零值时不会出现在 INSERT 中 → 共 4 个参数
				mock.ExpectExec("INSERT INTO.*`project_member`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "创建失败-P2异常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_member`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("duplicate entry"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectMemberRepo(gormDB)
			// 每次测试使用全新对象
			member := &model.ProjectMember{
				ProjectID:   1,
				UserAccount: "user001",
				Role:        "member",
				CreatedAt:   now,
			}
			err := repo.Create(member)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectMemberRepo_FindByProjectID — 根据项目 ID 查询成员列表
// =============================================================================

// TestProjectMemberRepo_FindByProjectID 覆盖 FindByProjectID 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 成员列表 + nil
//	P2 — Find 返回空 → 空列表 + nil（边界值：项目无成员）
//	P3 — Find 失败 → nil + error
func TestProjectMemberRepo_FindByProjectID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		projectID uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantErr   bool
	}{
		{
			name:      "有结果-P1正常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectMemberColumns()).
					AddRow(uint64(1), uint64(1), "user001", "manager", now).
					AddRow(uint64(2), uint64(1), "user002", "member", now)
				// GORM Where("project_id = ?").Order("id ASC").Find()
				mock.ExpectQuery("project_member").
					WithArgs(uint64(1)).
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name:      "空结果-P2边界值（项目无成员）",
			projectID: 999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(projectMemberColumns())
				mock.ExpectQuery("project_member").
					WithArgs(uint64(999)).
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name:      "数据库错误-P3异常路径",
			projectID: 1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("project_member").
					WithArgs(uint64(1)).
					WillReturnError(errors.New("table lock timeout"))
			},
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectMemberRepo(gormDB)
			got, err := repo.FindByProjectID(tt.projectID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.Len(t, got, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestProjectMemberRepo_UpsertManager — 创建或更新项目经理记录
// =============================================================================

// TestProjectMemberRepo_UpsertManager 覆盖 UpsertManager 方法的三条路径
//
// 白盒路径：
//
//	P1 — INSERT 新经理记录成功（无冲突） → 返回 nil
//	P2 — 冲突时 UPDATE 已有经理记录的 user_account 成功 → 返回 nil
//	P3 — INSERT ... ON DUPLICATE KEY UPDATE 失败 → 返回 error
//
// 注意：MySQL ON DUPLICATE KEY UPDATE 在插入时返回 RowsAffected=1，
// 在更新时返回 RowsAffected=2，均视为成功（无 error）。
// UpsertManager 内部构建 member 对象不含 ID，INSERT 共 4 个参数。
func TestProjectMemberRepo_UpsertManager(t *testing.T) {
	tests := []struct {
		name        string
		projectID   uint64
		userAccount string
		mockSetup   func(mock sqlmock.Sqlmock)
		wantErr     bool
	}{
		{
			name:        "插入新经理-P1正常路径（无冲突，RowsAffected=1）",
			projectID:   1,
			userAccount: "manager001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// INSERT INTO `project_member` (project_id,user_account,role,created_at)
				// VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE `user_account`=VALUES(`user_account`)
				// 共 4 个参数
				mock.ExpectExec("INSERT INTO.*`project_member`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:        "更新已有经理-P2冲突更新路径（RowsAffected=2）",
			projectID:   1,
			userAccount: "new_manager002",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_member`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(0, 2))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:        "数据库错误-P3异常路径",
			projectID:   1,
			userAccount: "manager003",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*`project_member`").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("unique constraint violation"))
				mock.ExpectRollback()
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewProjectMemberRepo(gormDB)
			err := repo.UpsertManager(tt.projectID, tt.userAccount)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
