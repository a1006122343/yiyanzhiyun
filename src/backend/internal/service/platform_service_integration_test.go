// 平台服务层集成测试
//
// 功能描述：通过 sqlmock 模拟 MySQL，验证 PlatformService 6 个方法的端到端行为
// （Service → Repository → Mock DB 完整链路）
//
// 作者：易研智云团队
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：测试函数直接调用 PlatformService 方法
//	目标层：PlatformService → Repository（全部真实代码）
//	底层（Stub）：sqlmock 模拟 MySQL
//
// 测试用例表：
//
//	OnboardEnterprise      — TC-SI01 入驻成功, TC-SI02 tax_id重复, TC-SI03 DDL失败补偿
//	ListEnterprises         — TC-SI04 无筛选, TC-SI05 带筛选, TC-SI06 DB错误
//	GetEnterpriseDetail     — TC-SI07 企业存在有数据, TC-SI08 企业不存在, TC-SI09 无效ID
//	UpdateEnterpriseStatus  — TC-SI10 active→suspended, TC-SI11 archived拒绝, TC-SI12 企业不存在
//	GetPlatformMonitor      — TC-SI13 多企业汇总, TC-SI14 0企业, TC-SI15 DB错误
//	UpdatePlatformConfig    — TC-SI16 debug成功, TC-SI17 无效level, TC-SI18 首次设置
package service

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	mysqldriver "github.com/go-sql-driver/mysql"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
)

// newServiceIntegrationMockDB 创建 service 集成测试用的 sqlmock + GORM DB
func newServiceIntegrationMockDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	require.NoError(t, err, "创建 sqlmock 失败")
	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn: sqlDB, SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	require.NoError(t, err, "创建 GORM DB 失败")
	return gormDB, mock, func() { sqlDB.Close() }
}

// =============================================================================
// TestOnboardEnterpriseIntegration — 企业入驻集成测试
// =============================================================================

func TestOnboardEnterpriseIntegration(t *testing.T) {
	t.Run("TC-SI01-入驻成功返回凭证", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		// DDL 前
		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role").AddRow("casbin_rule").AddRow("user"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*user.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))

		// 事务
		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").WithArgs("TAX001").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("INSERT INTO.*enterprise").WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(),
		).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*role SELECT").WillReturnResult(sqlmock.NewResult(0, 9))
		mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").WillReturnResult(sqlmock.NewResult(0, 20))
		mock.ExpectExec("INSERT INTO.*user.*account.*password_hash").
			WithArgs("admin", sqlmock.AnyArg(), "系统管理员", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		resp, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "信息技术",
		}, "admin-001", "127.0.0.1")

		require.NoError(t, err)
		assert.NotEmpty(t, resp.EnterpriseID)
		assert.Equal(t, "admin", resp.AdminAccount)
		assert.NotEmpty(t, resp.AdminPassword)
		assert.Len(t, resp.EnterpriseID, 32)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI02-tax_id重复返回错误", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").WithArgs("TAX999").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectRollback()
		mock.ExpectExec("DROP DATABASE IF EXISTS").WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "重复企业", TaxID: "TAX999", Industry: "Finance",
		}, "admin-001", "127.0.0.1")

		assert.ErrorIs(t, err, ErrTaxIDDuplicate)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI03-DDL失败补偿清理", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnError(errors.New("disk full"))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "IT",
		}, "admin-001", "127.0.0.1")

		assert.ErrorIs(t, err, ErrSchemaCreationFailed)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestListEnterprisesIntegration — 企业列表集成测试
// =============================================================================

func TestListEnterprisesIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI04-无筛选分页查询", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil).
				AddRow("ent002", "企业B", "TAX002", "Finance", "active", nil, now, nil))

		resp, err := svc.ListEnterprises(t.Context(), 1, 20, "", "")

		require.NoError(t, err)
		assert.Equal(t, int64(2), resp.Total)
		assert.Len(t, resp.List, 2)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI05-status筛选+keyword模糊搜索", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status.*AND.*LIKE.*LIKE").
			WithArgs("active", "%测试%", "%测试%").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*AND.*LIKE.*LIKE.*created_at DESC").
			WithArgs("active", "%测试%", "%测试%", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow("ent001", "测试科技", "TAX001", "IT", "active", nil, now, nil))

		resp, err := svc.ListEnterprises(t.Context(), 1, 10, "active", "测试")

		require.NoError(t, err)
		assert.Equal(t, int64(1), resp.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI06-DB错误返回error", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnError(errors.New("connection refused"))

		_, err := svc.ListEnterprises(t.Context(), 1, 20, "", "")

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestGetEnterpriseDetailIntegration — 企业详情集成测试
// =============================================================================

func TestGetEnterpriseDetailIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI07-企业存在含统计数据", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))
		mock.ExpectQuery("COUNT\\(DISTINCT user_account\\).*login_attempt").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(8))
		mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\).*information_schema.TABLES.*TABLE_SCHEMA").
			WithArgs("tenant_" + validID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(15000))

		resp, err := svc.GetEnterpriseDetail(t.Context(), validID)

		require.NoError(t, err)
		assert.Equal(t, validID, resp.EnterpriseID)
		assert.Equal(t, int64(8), resp.ActiveUsers)
		assert.Equal(t, int64(15000), resp.DataRows)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI08-企业不存在返回错误", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		_, err := svc.GetEnterpriseDetail(t.Context(), validID)

		assert.ErrorIs(t, err, ErrEnterpriseNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI09-无效ID格式返回错误", func(t *testing.T) {
		gormDB, _, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		_, err := svc.GetEnterpriseDetail(t.Context(), "invalid!!")

		assert.ErrorIs(t, err, ErrEnterpriseNotFound)
	})
}

// =============================================================================
// TestUpdateEnterpriseStatusIntegration — 状态变更集成测试
// =============================================================================

func TestUpdateEnterpriseStatusIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI10-active改suspended成功", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE .*enterprise.*SET.*status").WithArgs("suspended", validID, "active").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "suspended", Reason: "违规",
		}, "admin-001", "127.0.0.1")

		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI11-archived终态拒绝变更", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "已归档企业", "TAX001", "IT", "archived", nil, now, nil))

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "active",
		}, "admin-001", "127.0.0.1")

		assert.ErrorIs(t, err, ErrInvalidStatusTransition)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI12-企业不存在返回错误", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "suspended",
		}, "admin-001", "127.0.0.1")

		assert.ErrorIs(t, err, ErrEnterpriseNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestGetPlatformMonitorIntegration — 平台监控集成测试
// =============================================================================

func TestGetPlatformMonitorIntegration(t *testing.T) {
	t.Run("TC-SI13-多企业汇总数据", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"total", "active"}).AddRow(3, 2))
		mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"enterprise_id"}).
				AddRow("eid001").AddRow("eid002").AddRow("eid003"))
		mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(25))

		resp, err := svc.GetPlatformMonitor(t.Context())

		require.NoError(t, err)
		assert.Equal(t, int64(3), resp.TotalEnterprises)
		assert.Equal(t, int64(2), resp.ActiveEnterprises)
		assert.Equal(t, int64(25), resp.TotalUsers)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI14-0企业空监控", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"total", "active"}).AddRow(0, 0))
		mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"enterprise_id"}))

		resp, err := svc.GetPlatformMonitor(t.Context())

		require.NoError(t, err)
		assert.Equal(t, int64(0), resp.TotalEnterprises)
		assert.Equal(t, int64(0), resp.TotalUsers)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI15-DB错误返回error", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnError(errors.New("database unavailable"))

		_, err := svc.GetPlatformMonitor(t.Context())

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestUpdatePlatformConfigIntegration — 平台配置集成测试
// =============================================================================

func TestUpdatePlatformConfigIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	cfgDesc := "日志级别"

	t.Run("TC-SI16-设置debug级别成功", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("INSERT INTO.*platform_config.*ON DUPLICATE KEY UPDATE").
			WithArgs("log_level", "debug").WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT \\* FROM .*platform_config").
			WillReturnRows(sqlmock.NewRows([]string{
				"config_key", "config_value", "description", "updated_at",
			}).AddRow("log_level", "debug", &cfgDesc, now))

		resp, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{LogLevel: "debug"})

		require.NoError(t, err)
		assert.Equal(t, "debug", resp.LogLevel)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI17-无效logLevel返回错误", func(t *testing.T) {
		gormDB, _, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		_, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{LogLevel: "fatal"})

		assert.ErrorIs(t, err, ErrInvalidLogLevel)
	})

	t.Run("TC-SI18-首次设置返回默认值", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		// 空请求体不触发 Upsert
		mock.ExpectQuery("SELECT \\* FROM .*platform_config").
			WillReturnRows(sqlmock.NewRows([]string{
				"config_key", "config_value", "description", "updated_at",
			}))

		resp, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{})

		require.NoError(t, err)
		assert.Equal(t, "info", resp.LogLevel, "未配置时默认返回 info")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestSentinelErrorsIntegration — 哨兵错误不可变性集成验证
// =============================================================================

func TestSentinelErrorsIntegration(t *testing.T) {
	t.Run("所有哨兵错误互不相同", func(t *testing.T) {
		errs := []error{
			ErrTaxIDDuplicate,
			ErrEnterpriseNotFound,
			ErrInvalidStatusTransition,
			ErrInvalidLogLevel,
			ErrSchemaCreationFailed,
		}
		for i := 0; i < len(errs); i++ {
			for j := i + 1; j < len(errs); j++ {
				assert.NotErrorIs(t, errs[i], errs[j],
					"哨兵错误应互不相同: errs[%d] 和 errs[%d]", i, j)
			}
		}
	})

	t.Run("未知错误不与任何哨兵错误匹配", func(t *testing.T) {
		unk := errors.New("some unknown error")
		assert.NotErrorIs(t, unk, ErrTaxIDDuplicate)
		assert.NotErrorIs(t, unk, ErrEnterpriseNotFound)
		assert.NotErrorIs(t, unk, ErrInvalidStatusTransition)
		assert.NotErrorIs(t, unk, ErrInvalidLogLevel)
		assert.NotErrorIs(t, unk, ErrSchemaCreationFailed)
	})
}

// =============================================================================
// 补充测试 — 状态机函数覆盖
// =============================================================================

func TestIsValidEnterpriseStatusIntegration(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{"active合法", "active", true},
		{"suspended合法", "suspended", true},
		{"archived合法", "archived", true},
		{"空字符串无效", "", false},
		{"未知状态deleted无效", "deleted", false},
		{"未知状态pending无效", "pending", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidEnterpriseStatus(tt.status))
		})
	}
}

func TestIsValidStatusTransitionIntegration(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		{"active→suspended", "active", "suspended", true},
		{"active→archived", "active", "archived", true},
		{"suspended→active", "suspended", "active", true},
		{"suspended→archived", "suspended", "archived", true},
		{"active→active幂等", "active", "active", true},
		{"suspended→suspended幂等", "suspended", "suspended", true},
		{"archived→active拒绝", "archived", "active", false},
		{"archived→suspended拒绝", "archived", "suspended", false},
		{"active→deleted拒绝", "active", "deleted", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidStatusTransition(tt.from, tt.to))
		})
	}
}

// =============================================================================
// 补充测试 — 错误类型判别函数
// =============================================================================

func TestIsMySQLDuplicateErrorIntegration(t *testing.T) {
	// 真实 MySQL 1062 错误由 go-sql-driver/mysql 构造
	mysqlErr := &mysqldriver.MySQLError{Number: 1062, Message: "Duplicate entry 'TAX001' for key 'uk_tax_id'"}
	assert.True(t, isMySQLDuplicateError(mysqlErr))
}

func TestIsMySQLTableNotExistErrorIntegration(t *testing.T) {
	// MySQL Error 1146: Table doesn't exist
	mysqlErr1146 := &mysqldriver.MySQLError{Number: 1146, Message: "Table doesn't exist"}
	assert.True(t, isMySQLTableNotExistError(mysqlErr1146))

	// MySQL Error 1049: Unknown database
	mysqlErr1049 := &mysqldriver.MySQLError{Number: 1049, Message: "Unknown database"}
	assert.True(t, isMySQLTableNotExistError(mysqlErr1049))
}

// 确保 mysqldriver import 被使用
var _ = &mysqldriver.MySQLError{}

// =============================================================================
// 补充 — OnboardEnterprise 更多错误路径
// =============================================================================

func TestOnboardEnterpriseMorePathsIntegration(t *testing.T) {
	t.Run("TC-SI19-DDL中表克隆失败补偿清理", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
				AddRow("role").AddRow("casbin_rule"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
			WillReturnError(errors.New("disk full"))
		mock.ExpectExec("DROP DATABASE IF EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "IT",
		}, "admin-001", "127.0.0.1")

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI20-information_schema查询失败补偿清理", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnError(errors.New("access denied"))
		mock.ExpectExec("DROP DATABASE IF EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "IT",
		}, "admin-001", "127.0.0.1")

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI21-事务内角色复制失败回滚加补偿", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").
			WillReturnResult(sqlmock.NewResult(0, 0))

		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
			WithArgs("TAX001").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("INSERT INTO.*enterprise").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*role SELECT").
			WillReturnError(errors.New("table corrupt"))
		mock.ExpectRollback()
		mock.ExpectExec("DROP DATABASE IF EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "IT",
		}, "admin-001", "127.0.0.1")

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI34-事务内Casbin复制失败回滚", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES.*tenant_template").
			WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
				AddRow("role").AddRow("casbin_rule"))
		mock.ExpectExec("CREATE TABLE.*role.*LIKE").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
			WillReturnResult(sqlmock.NewResult(0, 0))

		mock.ExpectBegin()
		mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
			WithArgs("TAX001").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectExec("INSERT INTO.*enterprise").
			WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
				sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec("INSERT INTO.*role SELECT").
			WillReturnResult(sqlmock.NewResult(0, 9))
		mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").
			WillReturnError(errors.New("duplicate policy"))
		mock.ExpectRollback()
		mock.ExpectExec("DROP DATABASE IF EXISTS").
			WillReturnResult(sqlmock.NewResult(0, 0))

		_, err := svc.OnboardEnterprise(t.Context(), OnboardRequest{
			Name: "测试企业", TaxID: "TAX001", Industry: "IT",
		}, "admin-001", "127.0.0.1")

		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// 补充 — UpdateEnterpriseStatus 更多路径
// =============================================================================

func TestUpdateEnterpriseStatusMorePathsIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI22-suspended改active成功", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "已停用企业", "TAX001", "IT", "suspended", nil, now, nil))
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE .*enterprise.*SET.*status").WithArgs("active", validID, "suspended").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "active", Reason: "恢复",
		}, "admin-001", "127.0.0.1")
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI23-并发冲突rowsAffected为0", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "企业", "TAX001", "IT", "active", nil, now, nil))
		mock.ExpectBegin()
		// UpdateStatusAtomic 返回 rowsAffected=0
		mock.ExpectExec("UPDATE .*enterprise.*SET.*status").WithArgs("suspended", validID, "active").
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectRollback()

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "suspended",
		}, "admin-001", "127.0.0.1")
		assert.ErrorIs(t, err, ErrInvalidStatusTransition)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI24-active改archived成功", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "企业", "TAX001", "IT", "active", nil, now, nil))
		mock.ExpectBegin()
		mock.ExpectExec("UPDATE .*enterprise.*SET.*status").WithArgs("archived", validID, "active").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO.*platform_operation_log").WithArgs(
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
			sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
		).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "archived", Reason: "合同到期",
		}, "admin-001", "127.0.0.1")
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI25-无效enterpriseID格式拒绝", func(t *testing.T) {
		gormDB, _, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		err := svc.UpdateEnterpriseStatus(t.Context(), "bad!!id", UpdateStatusRequest{
			Status: "active",
		}, "admin-001", "127.0.0.1")
		assert.ErrorIs(t, err, ErrEnterpriseNotFound)
	})

	t.Run("TC-SI36-同状态active→active幂等返回nil不操作DB", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "企业", "TAX001", "IT", "active", nil, now, nil))
		// 同状态直接返回 nil，不进入事务，无额外 DB 操作

		err := svc.UpdateEnterpriseStatus(t.Context(), validID, UpdateStatusRequest{
			Status: "active",
		}, "admin-001", "127.0.0.1")
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// 补充 — GetEnterpriseDetail 统计查询容错
// =============================================================================

func TestGetEnterpriseDetailStatErrorsIntegration(t *testing.T) {
	validID := "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI26-activeUsers查询错误静默返回0", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))
		// activeUsers 查询失败（非表不存在类错误）
		mock.ExpectQuery("COUNT\\(DISTINCT user_account\\).*login_attempt").
			WillReturnError(errors.New("connection timeout"))
		// dataRows 正常
		mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\).*information_schema.TABLES.*TABLE_SCHEMA").
			WithArgs("tenant_" + validID).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5000))

		resp, err := svc.GetEnterpriseDetail(t.Context(), validID)
		require.NoError(t, err)
		assert.Equal(t, int64(0), resp.ActiveUsers) // 错误时静默返回 0
		assert.Equal(t, int64(5000), resp.DataRows)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI27-dataRows查询错误静默返回0", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil))
		mock.ExpectQuery("COUNT\\(DISTINCT user_account\\).*login_attempt").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\).*information_schema.TABLES.*TABLE_SCHEMA").
			WithArgs("tenant_" + validID).
			WillReturnError(errors.New("access denied"))

		resp, err := svc.GetEnterpriseDetail(t.Context(), validID)
		require.NoError(t, err)
		assert.Equal(t, int64(3), resp.ActiveUsers)
		assert.Equal(t, int64(0), resp.DataRows) // 错误时静默返回 0
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI35-Schema不存在时统计查询容错", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("enterprise_id").WithArgs(validID, sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow(validID, "孤立企业", "TAX001", "IT", "active", nil, now, nil))
		// MySQL Error 1146: Table doesn't exist → 静默返回 0
		mock.ExpectQuery("COUNT\\(DISTINCT user_account\\).*login_attempt").
			WillReturnError(&mysqldriver.MySQLError{Number: 1146, Message: "Table doesn't exist"})
		// MySQL Error 1049: Unknown database → 静默返回 0
		mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\).*information_schema.TABLES.*TABLE_SCHEMA").
			WithArgs("tenant_" + validID).
			WillReturnError(&mysqldriver.MySQLError{Number: 1049, Message: "Unknown database"})

		resp, err := svc.GetEnterpriseDetail(t.Context(), validID)
		require.NoError(t, err)
		assert.Equal(t, int64(0), resp.ActiveUsers)
		assert.Equal(t, int64(0), resp.DataRows)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// 补充 — ListEnterprises 更多筛选组合
// =============================================================================

func TestListEnterprisesMorePathsIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)

	t.Run("TC-SI28-keyword模糊搜索", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE.*LIKE.*LIKE").
			WithArgs("%科技%", "%科技%").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE.*LIKE.*LIKE.*created_at DESC").
			WithArgs("%科技%", "%科技%", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}).AddRow("ent001", "科技公司", "TAX001", "IT", "active", nil, now, nil))

		resp, err := svc.ListEnterprises(t.Context(), 1, 20, "", "科技")
		require.NoError(t, err)
		assert.Equal(t, int64(1), resp.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI29-page默认值修正", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		// page=0 → 默认修正为 1
		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		_, err := svc.ListEnterprises(t.Context(), 0, 20, "", "")
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI30-pageSize超限截断", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		// pageSize=200 → 截断为 100
		mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
			WithArgs(sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{
				"enterprise_id", "name", "tax_id", "industry", "status",
				"hosted_consultant_id", "created_at", "expired_at",
			}))

		_, err := svc.ListEnterprises(t.Context(), 1, 200, "", "")
		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// 补充 — UpdatePlatformConfig 更多级别
// =============================================================================

func TestUpdatePlatformConfigAllLevelsIntegration(t *testing.T) {
	now := time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
	cfgDesc := "日志级别"

	for _, level := range []string{"info", "warn", "error"} {
		t.Run("TC-SI31-设置"+level+"级别", func(t *testing.T) {
			gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
			defer cleanup()
			svc := NewPlatformService(gormDB)

			mock.ExpectExec("INSERT INTO.*platform_config.*ON DUPLICATE KEY UPDATE").
				WithArgs("log_level", level).
				WillReturnResult(sqlmock.NewResult(1, 1))
			mock.ExpectQuery("SELECT \\* FROM .*platform_config").
				WillReturnRows(sqlmock.NewRows([]string{
					"config_key", "config_value", "description", "updated_at",
				}).AddRow("log_level", level, &cfgDesc, now))

			resp, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{LogLevel: level})
			require.NoError(t, err)
			assert.Equal(t, level, resp.LogLevel)
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}

	t.Run("TC-SI32-GetAll失败返回错误", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("SELECT \\* FROM .*platform_config").
			WillReturnError(errors.New("table not found"))

		_, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{})
		assert.Error(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// 补充 — sumAllTenantUsers 含无效 Schema 容错
// =============================================================================

func TestSumAllTenantUsersWithBadSchemaIntegration(t *testing.T) {
	t.Run("TC-SI33-含不存在的Schema仍汇总成功", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		// 企业统计查询
		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"total", "active"}).AddRow(2, 1))
		// 查询企业 ID 列表
		mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"enterprise_id"}).
				AddRow("eid001").AddRow("eid002"))
		// UNION ALL 汇总（其中一个 schema 不存在仍返回其他结果）
		mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))

		resp, err := svc.GetPlatformMonitor(t.Context())
		require.NoError(t, err)
		assert.Equal(t, int64(2), resp.TotalEnterprises)
		assert.Equal(t, int64(1), resp.ActiveEnterprises)
		assert.Equal(t, int64(10), resp.TotalUsers)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-SI37-汇总查询失败静默返回0", func(t *testing.T) {
		gormDB, mock, cleanup := newServiceIntegrationMockDB(t)
		defer cleanup()
		svc := NewPlatformService(gormDB)

		mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"total", "active"}).AddRow(1, 1))
		mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
			WillReturnRows(sqlmock.NewRows([]string{"enterprise_id"}).AddRow("eid001"))
		// UNION ALL 查询失败 → sumAllTenantUsers 吞错误返回 0
		mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
			WillReturnError(errors.New("query timeout"))

		// 不影响整体结果，total_users 为 0
		resp, err := svc.GetPlatformMonitor(t.Context())
		require.NoError(t, err)
		assert.Equal(t, int64(0), resp.TotalUsers)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// 确保 model import 被使用（通过类型引用）
var _ = model.SuccessCode
