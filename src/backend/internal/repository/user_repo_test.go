// 用户仓储单元测试
//
// 功能描述：覆盖 UserRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法两个分支：成功/失败，路径覆盖率 100%）
//	黑盒 — 等价类划分（找到/未找到、有数据/空数据）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//	特色 — UserRepo 使用 Table() 实现租户 schema 隔离，sqlmock 需匹配跨库表名
package repository

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// userColumns 返回 User 表全部 gorm 列名
func userColumns() []string {
	return []string{
		"account", "password_hash", "name", "enterprise_id",
		"department", "role_id", "wecom_openid",
		"is_first_login", "is_disabled", "locked_until", "created_at",
	}
}

// testSchema 测试用租户 schema 名称
const testSchema = "tenant_001"

// =============================================================================
// TestUserRepo_FindByAccount — 根据账号查找用户（平台库）
// =============================================================================

// TestUserRepo_FindByAccount 覆盖 FindByAccount 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Where("account = ?").First() 返回用户 → *User + nil error
//	P2 — GORM First 未命中 → nil + gorm.ErrRecordNotFound
func TestUserRepo_FindByAccount(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name      string
		account   string
		mockSetup func(mock sqlmock.Sqlmock)
		wantUser  *model.User
		wantErr   bool
	}{
		{
			name:    "找到用户-P1正常路径",
			account: "admin",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns()).
					AddRow("admin", "hash123", "管理员", "ent001", nil, 1, nil, true, false, nil, now)
				// GORM Where("account = ?").First() 生成带 LIMIT ? 的查询
				// 参数：[account值, LIMIT 1]
				mock.ExpectQuery("account").
					WithArgs("admin", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantUser: &model.User{
				Account: "admin", PasswordHash: "hash123", Name: "管理员",
				EnterpriseID: "ent001", RoleID: 1, IsFirstLogin: true, IsDisabled: false,
				CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name:    "用户不存在-P2异常路径",
			account: "nonexist",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns())
				mock.ExpectQuery("account").
					WithArgs("nonexist", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantUser: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewUserRepo(gormDB)
			got, err := repo.FindByAccount(tt.account)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantUser.Account, got.Account)
				assert.Equal(t, tt.wantUser.Name, got.Name)
				assert.Equal(t, tt.wantUser.EnterpriseID, got.EnterpriseID)
				assert.Equal(t, tt.wantUser.RoleID, got.RoleID)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestUserRepo_FindByID — 根据 ID 查找用户（租户库，使用 Table()）
// =============================================================================

// TestUserRepo_FindByID 覆盖 FindByID 方法的两条路径
//
// 白盒路径：
//
//	P1 — Table(schema.user) + Where("id = ?").First() 返回用户 → *User + nil
//	P2 — 未命中 → nil + gorm.ErrRecordNotFound
//
// 关键：验证 Table() 方法正确拼接了 schema 前缀，sqlmock 需匹配跨库表名
func TestUserRepo_FindByID(t *testing.T) {
	now := fixedTime()
	schema := testSchema

	tests := []struct {
		name      string
		id        uint64
		mockSetup func(mock sqlmock.Sqlmock)
		wantUser  *model.User
		wantErr   bool
	}{
		{
			name: "找到用户-P1正常路径（租户库Table查询）",
			id:   1,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns()).
					AddRow("user001", "hash456", "张三", "ent001", nil, 2, nil, true, false, nil, now)
				// GORM Table("tenant_001.user").Where("id = ?", id).First(&user)
				// 参数：[id值, LIMIT 1]
				mock.ExpectQuery("tenant_001").
					WithArgs(uint64(1), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantUser: &model.User{
				Account: "user001", Name: "张三", EnterpriseID: "ent001",
				RoleID: 2, IsFirstLogin: true, CreatedAt: now,
			},
			wantErr: false,
		},
		{
			name: "用户不存在-P2异常路径",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns())
				mock.ExpectQuery("tenant_001").
					WithArgs(uint64(999), sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantUser: nil,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()
			tt.mockSetup(mock)
			repo := NewUserRepo(gormDB)
			got, err := repo.FindByID(schema, tt.id)
			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantUser.Account, got.Account)
				assert.Equal(t, tt.wantUser.Name, got.Name)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestUserRepo_ListByEnterprise — 查询企业下所有用户（租户库）
// =============================================================================

// TestUserRepo_ListByEnterprise 覆盖 ListByEnterprise 方法的三条路径
//
// 白盒路径：
//
//	P1 — Find 返回记录 → 用户列表 + nil
//	P2 — Find 返回空 → 空列表 + nil
//	P3 — Find 失败 → nil + error
//
// 循环覆盖：0 次迭代（空结果）、多次迭代（2 条记录）
func TestUserRepo_ListByEnterprise(t *testing.T) {
	now := fixedTime()
	schema := testSchema

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantErr   bool
	}{
		{
			name: "有结果-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns()).
					AddRow("user001", "hash1", "张三", "ent001", nil, 1, nil, true, false, nil, now).
					AddRow("user002", "hash2", "李四", "ent001", nil, 2, nil, false, false, nil, now)
				// GORM Table("tenant_001.user").Order("created_at DESC").Find(&users)
				mock.ExpectQuery("tenant_001.*created_at DESC").
					WillReturnRows(rows)
			},
			wantLen: 2,
			wantErr: false,
		},
		{
			name: "空结果-P2边界值（企业无用户）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(userColumns())
				mock.ExpectQuery("tenant_001.*created_at DESC").
					WillReturnRows(rows)
			},
			wantLen: 0,
			wantErr: false,
		},
		{
			name: "数据库错误-P3异常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("tenant_001.*created_at DESC").
					WillReturnError(errors.New("schema does not exist"))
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
			repo := NewUserRepo(gormDB)
			got, err := repo.ListByEnterprise(schema)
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
// TestUserRepo_Create — 创建用户（租户库，使用 Table()）
// =============================================================================

// TestUserRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 关键：验证 INSERT INTO tenant_001.user 的表名拼接
func TestUserRepo_Create(t *testing.T) {
	now := fixedTime()
	schema := testSchema
	user := &model.User{
		Account: "newuser", PasswordHash: "hash_new", Name: "新用户",
		EnterpriseID: "ent001", RoleID: 3,
		IsFirstLogin: true, IsDisabled: false, CreatedAt: now,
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
				// GORM Table("tenant_001.user").Create(user)
				// User 有 11 个字段，全部包含在 INSERT 中
				mock.ExpectExec("tenant_001").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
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
			name: "创建失败-P2异常路径（主键冲突）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("tenant_001").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("duplicate entry for key 'PRIMARY'"))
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
			repo := NewUserRepo(gormDB)
			err := repo.Create(schema, user)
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
// TestUserRepo_Update — 更新用户（租户库，使用 Table() + Save()）
// =============================================================================

// TestUserRepo_Update 覆盖 Update 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Save 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Save 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// Save 生成 UPDATE 语句，包含全部字段 SET + WHERE account = ?
func TestUserRepo_Update(t *testing.T) {
	now := fixedTime()
	schema := testSchema
	user := &model.User{
		Account: "existinguser", PasswordHash: "hash_updated", Name: "已更新用户",
		EnterpriseID: "ent001", RoleID: 2,
		IsFirstLogin: false, IsDisabled: false, CreatedAt: now,
	}

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "更新成功-P1正常路径",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM Table("tenant_001.user").Save(user)
				// Save 生成 UPDATE 含全部 11 个字段
				mock.ExpectExec("tenant_001").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "更新失败-P2异常路径（目标记录不存在）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("tenant_001").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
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
			repo := NewUserRepo(gormDB)
			err := repo.Update(schema, user)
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
// TestUserRepo_Delete — 删除用户（租户库，使用 Table()）
// =============================================================================

// TestUserRepo_Delete 覆盖 Delete 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Delete 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Delete 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：GORM 的 Delete 不会因为 0 行受影响而返回 error（除非有硬删除回调）
func TestUserRepo_Delete(t *testing.T) {
	schema := testSchema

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
				// GORM Table("tenant_001.user").Where("id = ?", id).Delete()
				mock.ExpectExec("tenant_001").
					WithArgs(sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "删除失败-P2异常路径（数据库连接断开）",
			id:   999,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("tenant_001").
					WithArgs(sqlmock.AnyArg()).
					WillReturnError(errors.New("connection refused"))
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
			repo := NewUserRepo(gormDB)
			err := repo.Delete(schema, tt.id)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
