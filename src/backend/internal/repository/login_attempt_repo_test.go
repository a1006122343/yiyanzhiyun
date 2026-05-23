// 登录尝试仓储单元测试
//
// 功能描述：覆盖 LoginAttemptRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法两个分支：成功/失败）
//	黑盒 — 等价类划分（有记录/无记录、成功/失败）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//
// 测试用例表：
//
// Create:
//
//	| 编号     | 名称               | 路径       | 预期结果          |
//	|----------|--------------------|-----------|--------------------|
//	| TC-LA1-01 | P1-创建成功         | P1 主路径   | error=nil          |
//	| TC-LA1-02 | P2-数据库错误       | P2 异常路径 | error!=nil         |
//
// CountRecentFailures:
//
//	| 编号     | 名称               | 路径       | 输入                          | 预期结果          |
//	|----------|--------------------|-----------|-----------------------------|--------------------|
//	| TC-LA2-01 | P1-有失败记录       | P1 主路径   | 匹配的 account+since         | count>0, error=nil  |
//	| TC-LA2-02 | P2-无失败记录       | 有效等价类  | 无匹配记录                   | count=0, error=nil  |
//	| TC-LA2-03 | P3-数据库错误       | P3 异常路径 | DB 错误                     | count=0, error!=nil |
//
// CreateWithTx:
//
//	| 编号     | 名称               | 路径       | 预期结果          |
//	|----------|--------------------|-----------|--------------------|
//	| TC-LA3-01 | P1-事务中创建成功   | P1 主路径   | error=nil          |
//	| TC-LA3-02 | P2-事务中创建失败   | P2 异常路径 | error!=nil         |
//
// CountRecentFailuresWithTx:
//
//	| 编号     | 名称               | 路径       | 预期结果          |
//	|----------|--------------------|-----------|--------------------|
//	| TC-LA4-01 | P1-事务中统计成功   | P1 主路径   | count=3, error=nil  |
//	| TC-LA4-02 | P2-事务中统计无记录 | 有效等价类  | count=0, error=nil  |
//	| TC-LA4-03 | P3-事务中统计错误   | P3 异常路径 | count=0, error!=nil |
package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// =============================================================================
// TestLoginAttemptRepo_Create — 记录登录尝试（非事务）
// =============================================================================

func TestLoginAttemptRepo_Create(t *testing.T) {
	now := fixedTime()
	schema := "tenant_ent001"

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "TC-LA1-01-P1-创建成功",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// GORM Create 在非事务 DB 上自动包裹 Begin/Commit
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*login_attempt").
					WithArgs(
						sqlmock.AnyArg(), // user_account
						sqlmock.AnyArg(), // success
						sqlmock.AnyArg(), // ip_address
						sqlmock.AnyArg(), // attempt_time
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr: false,
		},
		{
			name: "TC-LA1-02-P2-数据库错误",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO.*login_attempt").
					WillReturnError(errors.New("database connection lost"))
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

			repo := NewLoginAttemptRepo(gormDB)
			err := repo.Create(schema, &model.LoginAttempt{
				UserAccount: "testuser",
				Success:     false,
				IPAddress:   "192.168.1.1",
				AttemptTime: now,
			})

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
// TestLoginAttemptRepo_CountRecentFailures — 统计最近失败次数（非事务）
// =============================================================================

func TestLoginAttemptRepo_CountRecentFailures(t *testing.T) {
	schema := "tenant_ent001"
	since := fixedTime()

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantCount int64
		wantErr   bool
	}{
		{
			name: "TC-LA2-01-P1-有失败记录",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(5)
				// GORM Count（读操作）不自动包裹事务
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM.*login_attempt.*WHERE").
					WillReturnRows(countRows)
			},
			wantCount: 5,
			wantErr:   false,
		},
		{
			name: "TC-LA2-02-P2-无失败记录",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM.*login_attempt.*WHERE").
					WillReturnRows(countRows)
			},
			wantCount: 0,
			wantErr:   false,
		},
		{
			name: "TC-LA2-03-P3-数据库错误",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM.*login_attempt.*WHERE").
					WillReturnError(errors.New("database connection lost"))
			},
			wantCount: 0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			repo := NewLoginAttemptRepo(gormDB)
			count, err := repo.CountRecentFailures(schema, "testuser", since)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCount, count)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestLoginAttemptRepo_CreateWithTx — 事务内记录登录尝试
// =============================================================================

func TestLoginAttemptRepo_CreateWithTx(t *testing.T) {
	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantErr   bool
	}{
		{
			name: "TC-LA3-01-P1-事务中创建成功",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// tx.Create 生成 INSERT INTO `login_attempt` (cols) VALUES (vals)
				mock.ExpectExec("INSERT INTO .*login_attempt").
					WithArgs(
						sqlmock.AnyArg(), // user_account
						sqlmock.AnyArg(), // success
						sqlmock.AnyArg(), // ip_address
						sqlmock.AnyArg(), // attempt_time
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
			wantErr: false,
		},
		{
			name: "TC-LA3-02-P2-事务中创建失败",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("INSERT INTO .*login_attempt").
					WillReturnError(errors.New("constraint violation"))
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			tx := gormDB.Begin()
			repo := NewLoginAttemptRepo(gormDB)
			err := repo.CreateWithTx(tx, &model.LoginAttempt{
				UserAccount: "testuser",
				Success:     true,
				IPAddress:   "10.0.0.1",
				AttemptTime: fixedTime(),
			})

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// =============================================================================
// TestLoginAttemptRepo_CountRecentFailuresWithTx — 事务内统计失败次数
// =============================================================================

func TestLoginAttemptRepo_CountRecentFailuresWithTx(t *testing.T) {
	since := fixedTime()

	tests := []struct {
		name      string
		mockSetup func(mock sqlmock.Sqlmock)
		wantCount int64
		wantErr   bool
	}{
		{
			name: "TC-LA4-01-P1-事务中统计有记录",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// tx.WithContext(ctx).Model().Where().Count() generates:
				// SELECT count(*) FROM `login_attempt` WHERE user_account = ? AND success = 0 AND attempt_time >= ?
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(3)
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
					WillReturnRows(countRows)
			},
			wantCount: 3,
			wantErr:   false,
		},
		{
			name: "TC-LA4-02-P2-事务中统计无记录",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
					WillReturnRows(countRows)
			},
			wantCount: 0,
			wantErr:   false,
		},
		{
			name: "TC-LA4-03-P3-事务中统计错误",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
					WillReturnError(errors.New("query timeout"))
			},
			wantCount: 0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			tx := gormDB.Begin()
			repo := NewLoginAttemptRepo(gormDB)
			count, err := repo.CountRecentFailuresWithTx(tx, t.Context(), "testuser", since)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantCount, count)
		})
	}
}

// =============================================================================
// TestLoginAttemptRepo_CountRecentFailuresWithTx_Boundary — 边界值测试
// =============================================================================

func TestLoginAttemptRepo_CountRecentFailuresWithTx_Boundary(t *testing.T) {
	// 黑盒边界值测试：
	// - since 为 time.Time 零值（统计所有记录）
	// - 空账号字符串
	t.Run("since为零值时间", func(t *testing.T) {
		gormDB, mock, cleanup := newMockGormDB(t)
		defer cleanup()

		mock.ExpectBegin()
		countRows := sqlmock.NewRows([]string{"count"}).AddRow(10)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(countRows)

		tx := gormDB.Begin()
		repo := NewLoginAttemptRepo(gormDB)
		count, err := repo.CountRecentFailuresWithTx(tx, t.Context(), "testuser", time.Time{})
		assert.NoError(t, err)
		assert.Equal(t, int64(10), count)
	})

	t.Run("空账号字符串仍可查询", func(t *testing.T) {
		gormDB, mock, cleanup := newMockGormDB(t)
		defer cleanup()

		mock.ExpectBegin()
		countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(countRows)

		tx := gormDB.Begin()
		repo := NewLoginAttemptRepo(gormDB)
		count, err := repo.CountRecentFailuresWithTx(tx, t.Context(), "", fixedTime())
		assert.NoError(t, err)
		assert.Equal(t, int64(0), count)
	})
}

// =============================================================================
// TestLoginAttemptRepo_UpdateLockedUntilWithTx — 事务内更新锁定到期时间
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                     | 路径       | 输入 lockedUntil         | 预期结果                              |
// |-----------|--------------------------|-----------|-------------------------|--------------------------------------|
// | TC-UL01   | P1-设置未来锁定时间       | P1 主路径   | &futureTime             | error=nil, RowsAffected=1            |
// | TC-UL02   | P2-清除锁定时间(nil)      | P2 分支    | nil                     | error=nil, RowsAffected=1            |
// | TC-UL03   | P3-用户不存在            | P3 异常路径 | &futureTime, RowsAffected=0 | error=nil（UPDATE 不报错）              |

func TestLoginAttemptRepo_UpdateLockedUntilWithTx(t *testing.T) {
	futureTime := fixedTime().Add(30 * time.Minute)

	tests := []struct {
		name        string
		lockedUntil *time.Time
		mockSetup   func(mock sqlmock.Sqlmock)
	}{
		{
			name:        "TC-UL01-设置未来锁定时间",
			lockedUntil: &futureTime,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				// GORM: UPDATE `user` SET `locked_until`=? WHERE account = ?
				mock.ExpectExec("UPDATE .*user.*SET.*locked_until.*WHERE.*account").
					WillReturnResult(sqlmock.NewResult(0, 1))
			},
		},
		{
			name:        "TC-UL02-清除锁定时间传nil",
			lockedUntil: nil,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*user.*SET.*locked_until.*WHERE.*account").
					WillReturnResult(sqlmock.NewResult(0, 1))
			},
		},
		{
			name:        "TC-UL03-用户不存在更新零行",
			lockedUntil: &futureTime,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*user.*SET.*locked_until.*WHERE.*account").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			tx := gormDB.Begin()
			repo := NewLoginAttemptRepo(gormDB)
			err := repo.UpdateLockedUntilWithTx(tx, "testuser", tt.lockedUntil)
			assert.NoError(t, err, "UpdateLockedUntilWithTx 不应返回错误（UPDATE 无匹配行也视为成功）")
		})
	}
}

// =============================================================================
// TestLoginAttemptRepo_CleanupOldAttempts — 清理过期登录尝试记录
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                     | 路径       | 输入 retentionDays | 预期结果              |
// |-----------|--------------------------|-----------|--------------------|------------------------|
// | TC-CL01   | P1-清理30天前记录         | P1 主路径   | 30                 | RowsAffected>0         |
// | TC-CL02   | P2-retentionDays=0清理全部 | P2 边界值  | 0                  | RowsAffected>0         |
// | TC-CL03   | P3-无旧记录返回0          | P3 边界值  | 30                 | RowsAffected=0         |

func TestLoginAttemptRepo_CleanupOldAttempts(t *testing.T) {
	schema := "tenant_ent001"

	tests := []struct {
		name          string
		retentionDays int
		mockSetup     func(mock sqlmock.Sqlmock)
		wantAffected  int64
	}{
		{
			name:          "TC-CL01-清理30天前记录",
			retentionDays: 30,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// GORM Delete 在非事务 DB 上自动包裹 Begin/Commit
				mock.ExpectBegin()
				mock.ExpectExec("DELETE FROM .*login_attempt.*WHERE.*attempt_time").
					WillReturnResult(sqlmock.NewResult(0, 5))
				mock.ExpectCommit()
			},
			wantAffected: 5,
		},
		{
			name:          "TC-CL02-retentionDays为零清理全部",
			retentionDays: 0,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("DELETE FROM .*login_attempt.*WHERE.*attempt_time").
					WillReturnResult(sqlmock.NewResult(0, 10))
				mock.ExpectCommit()
			},
			wantAffected: 10,
		},
		{
			name:          "TC-CL03-无旧记录返回零",
			retentionDays: 30,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("DELETE FROM .*login_attempt.*WHERE.*attempt_time").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectCommit()
			},
			wantAffected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gormDB, mock, cleanup := newMockGormDB(t)
			defer cleanup()

			tt.mockSetup(mock)

			repo := NewLoginAttemptRepo(gormDB)
			affected, err := repo.CleanupOldAttempts(schema, tt.retentionDays)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantAffected, affected)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
