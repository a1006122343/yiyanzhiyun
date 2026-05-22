// 平台操作日志仓储单元测试
//
// 功能描述：覆盖 PlatformOperationLogRepo 全部数据访问方法的白盒路径测试 + 黑盒等价类测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法两个分支：成功/失败）
//	黑盒 — 等价类划分（有结果/空结果）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
package repository

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"

	"yiyan-backend/internal/model"
)

// logColumns 返回 PlatformOperationLog 表全部 gorm 列名
func logColumns() []string {
	return []string{"id", "user_id", "action", "target", "detail", "ip_address", "created_at"}
}

// =============================================================================
// TestPlatformOperationLogRepo_Create — 写入操作日志
// =============================================================================

// TestPlatformOperationLogRepo_Create 覆盖 Create 方法的两条路径
//
// 白盒路径：
//
//	P1 — GORM Create 成功（事务 Begin→Exec→Commit） → 返回 nil
//	P2 — GORM Create 失败（事务 Begin→Exec→Rollback） → 返回 error
//
// 注意：id 字段为 autoIncrement，GORM 不在 INSERT 中包含该字段，因此仅为 6 个参数
func TestPlatformOperationLogRepo_Create(t *testing.T) {
	now := time.Now()
	logEntry := &model.PlatformOperationLog{
		ID: 1, UserID: "user001", Action: "login", Target: "/api/login",
		Detail: "用户登录", IPAddress: "192.168.1.1", CreatedAt: now,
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
				// GORM Create 生成 INSERT（不含 autoIncrement 的 id 列）
				// 共 7 个参数：user_id, action, target, detail, ip_address, created_at, id
				mock.ExpectExec("platform_operation_log").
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
			name: "创建失败-P2异常路径（数据库写入错误）",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectBegin()
				mock.ExpectExec("platform_operation_log").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(),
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
			repo := NewPlatformOperationLogRepo(gormDB)
			err := repo.Create(logEntry)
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
// TestPlatformOperationLogRepo_ListByUserID — 按用户 ID 分页查询日志
// =============================================================================

// TestPlatformOperationLogRepo_ListByUserID 覆盖 ListByUserID 方法的四条路径
//
// 白盒路径：
//
//	P1 — Count 成功 + Find 返回记录 → 正常分页结果
//	P2 — Count 成功 + Find 返回空 → 空列表
//	P3 — Count 失败 → 返回 error
//	P4 — Find 失败 → 返回 error
//
// 循环覆盖：0 次迭代（空结果）、多次迭代（2 条记录）
func TestPlatformOperationLogRepo_ListByUserID(t *testing.T) {
	now := time.Now()

	tests := []struct {
		name      string
		userID    string
		page      int
		pageSize  int
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantTotal int64
		wantErr   bool
	}{
		{
			name:     "有结果-P1正常路径",
			userID:   "user001",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// Count: SELECT count(*) FROM `platform_operation_log` WHERE user_id = ?
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
				mock.ExpectQuery("platform_operation_log.*user_id").
					WithArgs("user001").
					WillReturnRows(countRows)
				// Find: SELECT ... WHERE user_id = ? ORDER BY created_at DESC LIMIT ?
				// 注意：offset=0 时 GORM 省略 OFFSET
				dataRows := sqlmock.NewRows(logColumns()).
					AddRow(1, "user001", "login", "/api/login", "登录成功", "192.168.1.1", now).
					AddRow(2, "user001", "logout", "/api/logout", "登出", "192.168.1.1", now)
				mock.ExpectQuery("platform_operation_log.*created_at DESC").
					WithArgs("user001", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   2,
			wantTotal: 2,
			wantErr:   false,
		},
		{
			name:     "空结果-P2空列表（边界值：无操作日志的用户）",
			userID:   "user999",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("platform_operation_log.*user_id").
					WithArgs("user999").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(logColumns())
				mock.ExpectQuery("platform_operation_log.*created_at DESC").
					WithArgs("user999", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   false,
		},
		{
			name:     "Count失败-P3异常路径",
			userID:   "user001",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("platform_operation_log.*user_id").
					WithArgs("user001").
					WillReturnError(errors.New("table not found"))
			},
			wantLen:   0,
			wantTotal: 0,
			wantErr:   true,
		},
		{
			name:     "Find失败-P4异常路径",
			userID:   "user001",
			page:     1,
			pageSize: 10,
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(5)
				mock.ExpectQuery("platform_operation_log.*user_id").
					WithArgs("user001").
					WillReturnRows(countRows)
				mock.ExpectQuery("platform_operation_log.*created_at DESC").
					WithArgs("user001", sqlmock.AnyArg()).
					WillReturnError(errors.New("connection timeout"))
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
			repo := NewPlatformOperationLogRepo(gormDB)
			got, total, err := repo.ListByUserID(tt.userID, tt.page, tt.pageSize)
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
