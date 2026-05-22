// 企业仓储单元测试
//
// 功能描述：覆盖 EnterpriseRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法两个分支：成功/失败）
//	黑盒 — 等价类划分（找到/未找到、有数据/空数据）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// enterpriseColumns 返回 Enterprise 表全部 gorm 列名
func enterpriseColumns() []string {
	return []string{
		"enterprise_id", "name", "tax_id", "industry", "status",
		"hosted_consultant_id", "created_at", "expired_at",
	}
}

// =============================================================================
// TestEnterpriseRepo_FindByID — 根据 ID 查找企业
// =============================================================================

// TestEnterpriseRepo_FindByID 覆盖 FindByID 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM First 返回记录 → 返回 *Enterprise + nil error
//	P2 — GORM First 返回 ErrRecordNotFound → 返回 nil + error
//
// 注意：First(&ent, id) 中 id 为字符串时，GORM 将其作为内联 SQL 条件直接拼入
//
//	WHERE 子句（如 WHERE ent001），而非参数化主键查询。LIMIT 1 作为参数传递。
func TestEnterpriseRepo_FindByID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string // 测试用例名称
		id        string // 查询 ID
		mockSetup func(mock sqlmock.Sqlmock)
		wantEnt   *model.Enterprise
		wantErr   bool
	}{
		{
			name: "找到企业-P1正常路径",
			id:   "ent001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent001", "测试企业", "TAX001", "IT", "active",
						nil, now, nil)
				// GORM First(&ent, id) 实际生成：
				//   SELECT * FROM `enterprise` WHERE ent001
				//   ORDER BY `enterprise`.`enterprise_id` LIMIT ?
				// id 被内联为原始 SQL 条件，LIMIT 1 作为唯一参数
				mock.ExpectQuery("ent001").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantEnt: &model.Enterprise{
				EnterpriseID: "ent001", Name: "测试企业", TaxID: "TAX001",
				Industry: "IT", Status: "active", CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "企业不存在-P2异常路径",
			id:   "ent999",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns())
				mock.ExpectQuery("ent999").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantEnt: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			got, err := repo.FindByID(tt.id)

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, got, "企业对象应为 nil")
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantEnt.EnterpriseID, got.EnterpriseID)
				assert.Equal(t, tt.wantEnt.Name, got.Name)
				assert.Equal(t, tt.wantEnt.TaxID, got.TaxID)
				assert.Equal(t, tt.wantEnt.Industry, got.Industry)
				assert.Equal(t, tt.wantEnt.Status, got.Status)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestEnterpriseRepo_FindByCode — 根据编码查找企业
// =============================================================================

// TestEnterpriseRepo_FindByCode 覆盖 FindByCode 方法的两条路径
//
// 白盒路径：
//
//	P1 — WHERE code = ? 命中 → 返回企业
//	P2 — 未命中 → gorm.ErrRecordNotFound
//
// 注意：Where("code = ?", code).First() 中 code 作为参数化值传递，
//
//	同时 First() 额外附加 LIMIT 1 参数
func TestEnterpriseRepo_FindByCode(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		code      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantEnt   *model.Enterprise
		wantErr   bool
	}{
		{
			name: "找到企业-P1正常路径",
			code: "CODE001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent002", "代码企业", "TAX002", "Finance", "active",
						nil, now, nil)
				// GORM Where("code = ?", code).First() 生成:
				//   SELECT * FROM `enterprise` WHERE code = ?
				//   ORDER BY `enterprise`.`enterprise_id` LIMIT ?
				// 参数：[code值, LIMIT 1]
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*code").
					WithArgs("CODE001", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantEnt: &model.Enterprise{
				EnterpriseID: "ent002", Name: "代码企业", TaxID: "TAX002",
				Industry: "Finance", Status: "active", CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "企业不存在-P2异常路径",
			code: "NONEXIST",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns())
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*code").
					WithArgs("NONEXIST", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantEnt: nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			got, err := repo.FindByCode(tt.code)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantEnt.EnterpriseID, got.EnterpriseID)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestEnterpriseRepo_List — 分页查询企业列表
// =============================================================================

// TestEnterpriseRepo_List 覆盖 List 方法的三条路径
//
// 白盒路径：
//
//	P1 — Count 成功 + Find 返回记录 → 正常分页结果
//	P2 — Count 成功 + Find 返回空 → 空列表
//	P3 — Count 失败 → 返回 error
//
// 循环覆盖：0 次迭代（空结果）、多次迭代（2 条记录）
func TestEnterpriseRepo_List(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		page      int
		pageSize  int
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantTotal int64
		wantErr   bool
	}{
		{
			name:     "正常分页-P1有数据",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// GORM Count: SELECT count(*) FROM `enterprise`
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				// GORM Find: SELECT * FROM `enterprise`
				//   ORDER BY created_at DESC LIMIT 10
				//   注意：offset=0 时 GORM 省略 OFFSET 子句
				dataRows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil).
					AddRow("ent002", "企业B", "TAX002", "Finance", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   2,
			wantTotal: 2,
			wantErr:   false,
		},
		{
			name:     "空结果-P2空列表",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns())
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   false,
		},
		{
			name:     "Count失败-P3异常路径",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnError(errors.New("database connection lost"))
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			got, total, err := repo.List(tt.page, tt.pageSize)
			if tt.wantErr {
				assert.Error(t, err)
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
// TestEnterpriseRepo_Create — 创建企业
// =============================================================================

// TestEnterpriseRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：GORM 默认会在单条 Create 外包裹事务（BEGIN/COMMIT 或 BEGIN/ROLLBACK）
func TestEnterpriseRepo_Create(t *testing.T) {
	now := fixedTime()
	ent := &model.Enterprise{
		EnterpriseID: "ent003", Name: "新企业", TaxID: "TAX003",
		Industry: "Education", Status: "active", CreatedAt: now,
	}

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "创建成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM Create 生成 INSERT INTO `enterprise` (...) VALUES (...)
				mock.ExpectExec("INSERT INTO .*enterprise").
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
				mock.ExpectExec("INSERT INTO .*enterprise").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("duplicate key error"))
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
			repo := NewEnterpriseRepo(gormDB)
			err := repo.Create(ent)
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
// TestEnterpriseRepo_UpdateStatus — 更新企业状态
// =============================================================================

// TestEnterpriseRepo_UpdateStatus 覆盖 UpdateStatus 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Update 成功 → 返回 nil
//	P2 — GORM Update 失败 → 返回 error
//
// 注意：GORM 默认包裹事务
func TestEnterpriseRepo_UpdateStatus(t *testing.T) {
	tests := []struct {
		name      string
		id        uint64
		status    int
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name:   "更新成功-P1正常路径",
			id:     1,
			status: 2,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM Update 生成 UPDATE `enterprise` SET `status`=? WHERE id = ?
				mock.ExpectExec("UPDATE .*enterprise.*SET").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:   "更新失败-P2异常路径（无匹配行）",
			id:     999,
			status: 2,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnError(errors.New("no rows affected"))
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
			repo := NewEnterpriseRepo(gormDB)
			err := repo.UpdateStatus(tt.id, tt.status)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
