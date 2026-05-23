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
//	P1 — WHERE enterprise_id = ? 命中 → 返回 *Enterprise + nil error
//	P2 — 未命中 → gorm.ErrRecordNotFound
//
// 注意：First() 额外附加 ORDER BY enterprise_id 和 LIMIT 1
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
				// GORM Where("enterprise_id = ?", id).First() 生成:
				//   SELECT * FROM `enterprise` WHERE enterprise_id = ?
				//   ORDER BY `enterprise`.`enterprise_id` LIMIT ?
				// 参数：[id值, LIMIT 1]
				mock.ExpectQuery("enterprise_id").
					WithArgs("ent001", sqlmock.AnyArg()).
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
				mock.ExpectQuery("enterprise_id").
					WithArgs("ent999", sqlmock.AnyArg()).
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
// TestEnterpriseRepo_FindByTaxID — 根据统一社会信用代码查找企业
// =============================================================================

// TestEnterpriseRepo_FindByTaxID 覆盖 FindByTaxID 方法的两条路径
//
// 白盒路径：
//
//	P1 — WHERE tax_id = ? 命中 → 返回企业
//	P2 — 未命中 → gorm.ErrRecordNotFound
//
// 注意：Where("tax_id = ?", taxID).First() 中 taxID 作为参数化值传递，
//
//	同时 First() 额外附加 LIMIT 1 参数
func TestEnterpriseRepo_FindByTaxID(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		taxID     string
		mockSetup func(mock sqlmock.Sqlmock)
		wantEnt   *model.Enterprise
		wantErr   bool
	}{
		{
			name:  "找到企业-P1正常路径",
			taxID: "TAX001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent002", "代码企业", "TAX001", "Finance", "active",
						nil, now, nil)
				// GORM Where("tax_id = ?", taxID).First() 生成:
				//   SELECT * FROM `enterprise` WHERE tax_id = ?
				//   ORDER BY `enterprise`.`enterprise_id` LIMIT ?
				// 参数：[taxID值, LIMIT 1]
				mock.ExpectQuery("tax_id").
					WithArgs("TAX001", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantEnt: &model.Enterprise{
				EnterpriseID: "ent002", Name: "代码企业", TaxID: "TAX001",
				Industry: "Finance", Status: "active", CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name:  "企业不存在-P2异常路径",
			taxID: "NONEXIST",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumns())
				mock.ExpectQuery("tax_id").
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
			got, err := repo.FindByTaxID(tt.taxID)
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
// TestEnterpriseRepo_ListWithFilter — 按条件分页查询
// =============================================================================

// TestEnterpriseRepo_ListWithFilter 覆盖 ListWithFilter 的路径和筛选组合
//
// 白盒路径：
//
//	P1 — Count 成功 + Find 返回记录 → 正常结果
//	P2 — Count 失败 → 返回 error
//
// 黑盒等价类：无筛选 / 仅 status / 仅 keyword / 双筛选 / 空结果
func TestEnterpriseRepo_ListWithFilter(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		page      int
		pageSize  int
		status    string
		keyword   string
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantTotal int64
		wantErr   bool
	}{
		{
			name:     "无筛选-两条记录",
			page:     1,
			pageSize: 10,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
				// 无 WHERE 条件
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil).
					AddRow("ent002", "企业B", "TAX002", "Finance", "active", nil, now, nil)
				// 无 WHERE 条件，仅 ORDER BY + LIMIT
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   2,
			wantTotal: 2,
			wantErr:   false,
		},
		{
			name:     "仅status筛选-有结果",
			page:     1,
			pageSize: 10,
			status:   "active",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("active").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("active", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantErr:   false,
		},
		{
			name:     "仅keyword模糊搜索-有结果",
			page:     1,
			pageSize: 10,
			status:   "",
			keyword:  "测试",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*\\(name LIKE").
					WithArgs("%测试%", "%测试%").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent003", "测试企业", "TAX003", "Education", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*\\(name LIKE.*created_at DESC").
					WithArgs("%测试%", "%测试%", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantErr:   false,
		},
		{
			name:     "双筛选-status+keyword",
			page:     1,
			pageSize: 10,
			status:   "active",
			keyword:  "科技",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*status.*\\(name LIKE").
					WithArgs("active", "%科技%", "%科技%").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns()).
					AddRow("ent004", "科技有限公司", "TAX004", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*status.*\\(name LIKE.*created_at DESC").
					WithArgs("active", "%科技%", "%科技%", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantErr:   false,
		},
		{
			name:     "空结果-筛选无匹配",
			page:     1,
			pageSize: 10,
			status:   "archived",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("archived").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumns())
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("archived", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			got, total, err := repo.ListWithFilter(tt.page, tt.pageSize, tt.status, tt.keyword)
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
// TestEnterpriseRepo_ExistsByTaxID — 检查社会信用代码是否存在
// =============================================================================

// TestEnterpriseRepo_ExistsByTaxID 覆盖 ExistsByTaxID 方法的三条路径
//
// 白盒路径：
//
//	P1 — Count 返回 > 0 → 返回 true + nil
//	P2 — Count 返回 0 → 返回 false + nil
//	P3 — Count 数据库错误 → 返回 false + error
func TestEnterpriseRepo_ExistsByTaxID(t *testing.T) {
	tests := []struct {
		name      string
		taxID     string
		mockSetup func(mock sqlmock.Sqlmock)
		wantExist bool
		wantErr   bool
	}{
		{
			name:  "已存在-P1返回true",
			taxID: "TAX001",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(countRows)
			},
			wantExist: true,
			wantErr:   false,
		},
		{
			name:  "不存在-P2返回false",
			taxID: "TAX999",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*tax_id").
					WithArgs("TAX999").
					WillReturnRows(countRows)
			},
			wantExist: false,
			wantErr:   false,
		},
		{
			name:  "数据库错误-P3异常路径",
			taxID: "TAX500",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*tax_id").
					WithArgs("TAX500").
					WillReturnError(errors.New("database connection lost"))
			},
			wantExist: false,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			got, err := repo.ExistsByTaxID(tt.taxID)
			if tt.wantErr {
				assert.Error(t, err)
				assert.False(t, got, "出错时 exist 应为 false")
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.wantExist, got)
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
// 注意：GORM 默认包裹事务；WHERE 条件使用 enterprise_id（字符串主键）
func TestEnterpriseRepo_UpdateStatus(t *testing.T) {
	tests := []struct {
		name         string
		enterpriseID string
		status       string
		mockSetup    func(mock sqlmock.Sqlmock)
		wantErr      bool
	}{
		{
			name:         "更新成功-P1正常路径",
			enterpriseID: "ent001",
			status:       "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM Model().Where("enterprise_id = ?", ...).Update("status", ...) 生成:
				//   UPDATE `enterprise` SET `status`=? WHERE enterprise_id = ?
				// 参数：[status值, enterpriseID值]
				mock.ExpectExec("UPDATE .*enterprise.*SET").
					WithArgs("suspended", "ent001").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name:         "更新失败-P2异常路径（无匹配行）",
			enterpriseID: "ent999",
			status:       "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET").
					WithArgs("suspended", "ent999").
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
			err := repo.UpdateStatus(tt.enterpriseID, tt.status)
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
// TestEnterpriseRepo_UpdateStatusAtomic — 原子更新企业状态（防 TOCTOU）
// =============================================================================

// TestEnterpriseRepo_UpdateStatusAtomic 覆盖 UpdateStatusAtomic 方法的三条路径
//
// 白盒路径：
//
//	P1 — WHERE enterprise_id = ? AND status = ? 命中 → RowsAffected=1, nil
//	P2 — 前置条件不满足（status 不匹配或 ID 不存在）→ RowsAffected=0, nil
//	P3 — 数据库错误 → RowsAffected=0, error
//
// 测试用例表：
//
// | 编号    | 名称              | 路径        | fromStatus  | toStatus     | 预期 (rowsAffected, err) |
// |---------|------------------|------------|-------------|-------------|--------------------------|
// | TC-C1-01 | P1-正常更新       | P1 主路径    | "active"    | "suspended" | (1, nil)                 |
// | TC-C1-02 | P2-状态不匹配     | P2 分支      | "active"    | "suspended" | (0, nil)                 |
// | TC-C1-03 | P3-数据库错误     | P3 分支      | "active"    | "suspended" | (0, error)               |
func TestEnterpriseRepo_UpdateStatusAtomic(t *testing.T) {
	tests := []struct {
		name         string
		enterpriseID string
		fromStatus   string
		toStatus     string
		mockSetup    func(mock sqlmock.Sqlmock)
		wantRows     int64
		wantErr      bool
	}{
		{
			name:         "TC-C1-01-P1-正常更新",
			enterpriseID: "ent001",
			fromStatus:   "active",
			toStatus:     "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM UPDATE with WHERE enterprise_id = ? AND status = ?
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status.*WHERE enterprise_id.*AND status").
					WithArgs("suspended", "ent001", "active").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantRows: 1,
			wantErr:  false,
		},
		{
			name:         "TC-C1-02-P2-状态不匹配-RowsAffected=0",
			enterpriseID: "ent001",
			fromStatus:   "active",
			toStatus:     "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status.*WHERE enterprise_id.*AND status").
					WithArgs("suspended", "ent001", "active").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
			},
			wantRows: 0,
			wantErr:  false,
		},
		{
			name:         "TC-C1-03-P3-数据库错误",
			enterpriseID: "ent001",
			fromStatus:   "active",
			toStatus:     "suspended",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status.*WHERE enterprise_id.*AND status").
					WithArgs("suspended", "ent001", "active").
					WillReturnError(errors.New("database connection lost"))
				mock.ExpectRollback()
			},
			wantRows: 0,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewEnterpriseRepo(gormDB)
			rows, err := repo.UpdateStatusAtomic(tt.enterpriseID, tt.fromStatus, tt.toStatus)
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantRows, rows, "RowsAffected 不匹配")
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
