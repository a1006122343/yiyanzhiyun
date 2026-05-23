// 企微绑定仓储单元测试
//
// 功能描述：覆盖 WecomBindingRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法两个分支：成功/失败）
//	黑盒 — 等价类划分（已绑定/未绑定）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//
// 测试用例表：
//
// FindByOpenID:
//
//	| 编号     | 名称               | 路径       | openID              | 预期结果              |
//	|----------|--------------------|-----------|---------------------|----------------------|
//	| TC-WB1-01 | P1-找到绑定         | P1 主路径   | "oABC123"           | binding!=nil, err=nil |
//	| TC-WB1-02 | P2-未找到绑定       | P2 分支    | "oNOTEXIST"         | binding=nil, err=RecordNotFound |
//	| TC-WB1-03 | P3-数据库错误       | P3 异常分支 | "oERR"              | binding=nil, err!=nil |
//
// FindByUserAccountWithTx:
//
//	| 编号     | 名称               | 路径       | 预期结果              |
//	|----------|--------------------|-----------|----------------------|
//	| TC-WB2-01 | P1-事务中找到绑定   | P1 主路径   | binding!=nil, err=nil |
//	| TC-WB2-02 | P2-事务中未找到绑定 | P2 分支    | binding=nil, err=RecordNotFound |
//	| TC-WB2-03 | P3-事务中数据库错误  | P3 异常分支 | binding=nil, err!=nil |
package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// wecomBindingColumns 返回 WecomBinding 表 GORM 列名
func wecomBindingColumns() []string {
	return []string{"id", "user_account", "wecom_openid", "bind_time"}
}

// =============================================================================
// TestWecomBindingRepo_FindByOpenID — 根据企微 OpenID 查询绑定
// =============================================================================

func TestWecomBindingRepo_FindByOpenID(t *testing.T) {
	schema := "tenant_ent001"
	now := fixedTime()

	tests := []struct {
		name        string
		openID      string
		mockSetup   func(mock sqlmock.Sqlmock)
		wantAccount string
		wantErr     bool
		wantNil     bool // 期望返回 nil binding
	}{
		{
			name:   "TC-WB1-01-P1-找到绑定",
			openID: "oABC123",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// GORM First（读操作）不自动包裹事务
				rows := sqlmock.NewRows(wecomBindingColumns()).
					AddRow(uint64(1), "testuser", "oABC123", now)
				mock.ExpectQuery("SELECT.*FROM.*wecom_binding.*WHERE").
					WillReturnRows(rows)
			},
			wantAccount: "testuser",
			wantErr:     false,
			wantNil:     false,
		},
		{
			name:   "TC-WB1-02-P2-未找到绑定",
			openID: "oNOTEXIST",
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(wecomBindingColumns())
				mock.ExpectQuery("SELECT.*FROM.*wecom_binding.*WHERE").
					WillReturnRows(rows)
			},
			wantAccount: "",
			wantErr:     true,
			wantNil:     true,
		},
		{
			name:   "TC-WB1-03-P3-数据库错误",
			openID: "oERR",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT.*FROM.*wecom_binding.*WHERE").
					WillReturnError(errors.New("database connection lost"))
			},
			wantAccount: "",
			wantErr:     true,
			wantNil:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			repo := NewWecomBindingRepo(gormDB)
			got, err := repo.FindByOpenID(schema, tt.openID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantAccount, got.UserAccount)
				assert.Equal(t, tt.openID, got.WecomOpenID)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestWecomBindingRepo_FindByUserAccountWithTx — 事务内按账号查询绑定
// =============================================================================

func TestWecomBindingRepo_FindByUserAccountWithTx(t *testing.T) {
	now := fixedTime()

	tests := []struct {
		name       string
		mockSetup  func(mock sqlmock.Sqlmock)
		wantOpenID string
		wantErr    bool
		wantNil    bool
	}{
		{
			name: "TC-WB2-01-P1-事务中找到绑定",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// tx.Where("user_account = ?", account).First() generates:
				// SELECT * FROM `wecom_binding` WHERE user_account = ? ORDER BY `wecom_binding`.`id` LIMIT ?
				rows := sqlmock.NewRows(wecomBindingColumns()).
					AddRow(uint64(1), "testuser", "oXYZ789", now)
				mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
					WithArgs("testuser", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantOpenID: "oXYZ789",
			wantErr:    false,
			wantNil:    false,
		},
		{
			name: "TC-WB2-02-P2-事务中未找到绑定",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				rows := sqlmock.NewRows(wecomBindingColumns())
				mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
					WithArgs("nouser", sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantOpenID: "",
			wantErr:    true,
			wantNil:    true,
		},
		{
			name: "TC-WB2-03-P3-事务中数据库错误",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
					WithArgs("testuser", sqlmock.AnyArg()).
					WillReturnError(errors.New("query timeout"))
			},
			wantOpenID: "",
			wantErr:    true,
			wantNil:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			tx := gormDB.Begin()
			repo := NewWecomBindingRepo(gormDB)
			account := "testuser"
			if tt.wantNil && tt.name == "TC-WB2-02-P2-事务中未找到绑定" {
				account = "nouser"
			}
			got, err := repo.FindByUserAccountWithTx(tx, account)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, got)
			} else {
				assert.NoError(t, err)
				assert.NotNil(t, got)
				assert.Equal(t, tt.wantOpenID, got.WecomOpenID)
			}
		})
	}
}

// =============================================================================
// TestWecomBindingRepo_FindByOpenID_Boundary — 边界值测试
// =============================================================================

func TestWecomBindingRepo_FindByOpenID_Boundary(t *testing.T) {
	schema := "tenant_ent001"

	t.Run("空OpenID仍可查询", func(t *testing.T) {
		gormDB, mock, cleanup := newMockGormDB(t)
		defer cleanup()

		rows := sqlmock.NewRows(wecomBindingColumns())
		mock.ExpectQuery("SELECT.*FROM.*wecom_binding.*WHERE").
			WillReturnRows(rows)

		repo := NewWecomBindingRepo(gormDB)
		got, err := repo.FindByOpenID(schema, "")
		assert.Error(t, err) // gorm.ErrRecordNotFound
		assert.Nil(t, got)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("特殊字符OpenID仍可查询", func(t *testing.T) {
		gormDB, mock, cleanup := newMockGormDB(t)
		defer cleanup()

		now := fixedTime()
		rows := sqlmock.NewRows(wecomBindingColumns()).
			AddRow(uint64(1), "specialuser", "o_ABC-123@test", now)
		mock.ExpectQuery("SELECT.*FROM.*wecom_binding.*WHERE").
			WillReturnRows(rows)

		repo := NewWecomBindingRepo(gormDB)
		got, err := repo.FindByOpenID(schema, "o_ABC-123@test")
		assert.NoError(t, err)
		assert.NotNil(t, got)
		assert.Equal(t, "o_ABC-123@test", got.WecomOpenID)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// TestWecomBindingRepo_FindByUserAccountWithTx_Boundary 事务内按账号查询边界值测试
func TestWecomBindingRepo_FindByUserAccountWithTx_Boundary(t *testing.T) {
	t.Run("空账号字符串仍可查询", func(t *testing.T) {
		gormDB, mock, cleanup := newMockGormDB(t)
		defer cleanup()

		mock.ExpectBegin()
		rows := sqlmock.NewRows(wecomBindingColumns())
		mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
			WillReturnRows(rows)

		tx := gormDB.Begin()
		repo := NewWecomBindingRepo(gormDB)
		got, err := repo.FindByUserAccountWithTx(tx, "")
		assert.Error(t, err) // gorm.ErrRecordNotFound
		assert.Nil(t, got)
	})
}

// WecomBinding 表名验证
func TestWecomBinding_TableName(t *testing.T) {
	wb := model.WecomBinding{}
	assert.Equal(t, "wecom_binding", wb.TableName())
}

// LoginAttempt 表名验证
func TestLoginAttempt_TableName(t *testing.T) {
	la := model.LoginAttempt{}
	assert.Equal(t, "login_attempt", la.TableName())
}

// 编译期确保 now 变量被使用
var _ = time.Now
