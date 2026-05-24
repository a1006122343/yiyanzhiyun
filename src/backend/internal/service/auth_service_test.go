// 认证服务层单元测试
//
// 功能描述：覆盖 AuthService 全部公开方法（Login、LoginWeCom、ChangePassword、GetProfile）
// 及私有辅助函数（validatePasswordStrength）的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每条方法所有独立执行路径，覆盖率 >= 90%）
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、空值、边界值±1）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"yiyan-backend/config"
	"yiyan-backend/internal/repository"
)

// ==================== 测试辅助函数 ====================

// testPassword 测试用明文密码（满足强度要求：大写+小写+数字，长度>=8）
const testPassword = "Test@123456"

// testBcryptHash 生成测试用 bcrypt 哈希，使用 MinCost 加速测试
//
// @param password string 明文密码
// @return string bcrypt 哈希字符串
func testBcryptHash(t *testing.T, password string) string {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	require.NoError(t, err, "生成 bcrypt 哈希失败")
	return string(hash)
}

// newMockAuthDB 创建用于 service 层测试的 sqlmock + GORM DB 实例
//
// @param t *testing.T 测试实例
// @return *gorm.DB GORM 数据库实例
// @return sqlmock.Sqlmock mock 接口
// @return func() 清理函数
func newMockAuthDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	return newMockServiceDB(t)
}

// newMockAuthService 创建带 mock DB 的 AuthService 实例
//
// @param t *testing.T 测试实例
// @return *AuthService 认证服务
// @return sqlmock.Sqlmock mock 接口
// @return func() 清理函数
func newMockAuthService(t *testing.T) (*AuthService, sqlmock.Sqlmock, func()) {
	t.Helper()
	gormDB, mock, cleanup := newMockAuthDB(t)
	authSvc := NewAuthService(gormDB, "test-jwt-secret", 24, config.WeComConfig{},
		repository.NewLoginAttemptRepo(gormDB),
		repository.NewWecomBindingRepo(gormDB),
	)
	return authSvc, mock, cleanup
}

// userColumns 返回 User 表 GORM 列名
func userColumns() []string {
	return []string{"account", "password_hash", "name", "enterprise_id", "department", "role_id", "wecom_openid", "is_first_login", "is_disabled", "locked_until", "created_at"}
}

// enterpriseColumns 返回 Enterprise 表 GORM 列名（yiyanzhiyun.enterprise）
func enterpriseColumns() []string {
	return []string{"enterprise_id", "name", "tax_id", "industry", "status", "hosted_consultant_id", "created_at", "expired_at"}
}

// roleColumns 返回 Role 表 GORM 列名
func roleColumns() []string {
	return []string{"role_id", "name", "level", "policy_id", "description"}
}

// mockEnterpriseActive 设置企业状态查询的 mock 期望，返回 status='active' 的企业行
//
// 功能描述：Login 方法在开启事务前会查询 yiyanzhiyun.enterprise 检查企业状态，
// 此辅助函数模拟返回一个 active 状态的企业，并在 mock 中注册期望查询
//
// @param mock sqlmock.Sqlmock 用于设置期望
// @param enterpriseID string 企业 ID（如 "ent001"）
func mockEnterpriseActive(mock sqlmock.Sqlmock, enterpriseID string) {
	entRows := sqlmock.NewRows(enterpriseColumns()).
		AddRow(enterpriseID, "测试企业", "TAX001", "信息技术", "active", nil, time.Now(), nil)
	mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
		WithArgs(enterpriseID, sqlmock.AnyArg()).
		WillReturnRows(entRows)
}

// setupLoginSuccessMocks 设置 Login 成功路径的 sqlmock 期望
//
// 功能描述：mock 完整 Login 成功流程：
//
//	Enterprise → Begin → USE schema → Query user → Check lock(0) → Record success →
//	Query role → Commit
//
// @param mock sqlmock.Sqlmock
// @param userHash string 用户密码哈希
func setupLoginSuccessMocks(mock sqlmock.Sqlmock, userHash string) {
	mockEnterpriseActive(mock, "ent001")
	mock.ExpectBegin()
	mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))

	userRows := sqlmock.NewRows(userColumns()).
		AddRow("testuser", userHash, "测试用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
	mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
		WithArgs("testuser", sqlmock.AnyArg()).
		WillReturnRows(userRows)

	// isAccountLocked: 0 次失败 → 未锁定
	lockRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
		WillReturnRows(lockRows)

	// recordLoginAttempt: 插入成功记录
	mock.ExpectExec("INSERT INTO .*login_attempt").
		WillReturnResult(sqlmock.NewResult(1, 1))

	// tx.Model(&user).Update("locked_until", nil): 清除登录锁定
	mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
		WillReturnResult(sqlmock.NewResult(0, 1))

	// Query role
	roleRows := sqlmock.NewRows(roleColumns()).
		AddRow(1, "管理员", "platform", "policy_1", "系统管理员")
	mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
		WithArgs(1, sqlmock.AnyArg()).
		WillReturnRows(roleRows)

	mock.ExpectCommit()
}

// =============================================================================
// TestAuthService_Login — 账号密码登录
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                         | 路径        | 关键条件                    | 预期 sentinel error               |
// |-----------|-----------------------------|---------------------|--------------------------------------------|
// | TC-L01    | P1-正常登录成功               | P1 成功路径  | 全部校验通过               | nil + LoginResponse                 |
// | TC-L02    | P2-EnterpriseID非法字符       | P2 异常分支  | 含特殊字符                 | ErrUserNotFound                     |
// | TC-L03    | P2-EnterpriseID空字符串       | 边界值       | enterpriseID=""           | ErrUserNotFound                     |
// | TC-L04    | P3-开启事务失败               | P3 异常分支  | mock Begin 错误            | error (非 sentinel)                 |
// | TC-L05    | P4-Schema切换失败             | P4 异常分支  | mock USE Exec 错误          | error (非 sentinel)                 |
// | TC-L06    | P5-查询用户DB错误(非NotFound) | P5 异常分支  | mock 返回 DB 错误           | error (非 sentinel)                 |
// | TC-L07    | P6-用户不存在                 | P6 异常分支  | 空结果 → ErrRecordNotFound  | ErrUserNotFound                     |
// | TC-L08    | P7-账号已禁用                 | P7 异常分支  | IsDisabled=true            | ErrAccountDisabled                  |
// | TC-L09    | P8-账号已锁定                 | P8 异常分支  | CountRecentFailures>=5     | ErrAccountLocked                    |
// | TC-L10    | P9-锁定检查查询失败           | P9 异常分支  | mock CountRecentFailures 错误 | error (非 sentinel)                |
// | TC-L11-01 | P10-密码错误(未触发锁定)      | P10 分支    | bcrypt 不匹配, 失败<5次    | ErrWrongPassword                    |
// | TC-L11-02 | P11-密码错误触发锁定          | P11 分支    | bcrypt 不匹配, 本次触发>=5  | ErrAccountLocked                    |
// | TC-L12    | P12-角色查询失败             | P12 异常分支 | mock role Query 错误       | error (非 sentinel)                 |

func TestAuthService_Login(t *testing.T) {
	validReq := LoginRequest{
		Account:      "testuser",
		Password:     testPassword,
		EnterpriseID: "ent001",
	}

	t.Run("TC-L01-P1-正常登录成功", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		setupLoginSuccessMocks(mock, userHash)

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		require.NoError(t, err, "正常登录不应返回错误")
		require.NotNil(t, resp, "登录成功应返回响应")

		assert.Equal(t, "testuser", resp.UserID)
		assert.Equal(t, "测试用户", resp.Name)
		assert.Equal(t, "ent001", resp.EnterpriseID)
		assert.Equal(t, "管理员", resp.Role)
		assert.Equal(t, "platform", resp.Level)
		assert.NotEmpty(t, resp.Token, "Token 不应为空")
		assert.False(t, resp.NeedChangePassword, "非首次登录时 NeedChangePassword 应为 false")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L01-首次登录标记", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))

		userHash := testBcryptHash(t, testPassword)
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("newuser", userHash, "新用户", "ent001", nil, 1, nil, true, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)
		mock.ExpectExec("INSERT INTO .*login_attempt").
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(5, "项目管理员", "tenant", "policy_5", "项目管理")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		mock.ExpectCommit()

		newUserReq := LoginRequest{Account: "newuser", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), newUserReq, "10.0.0.1")
		require.NoError(t, err)
		assert.True(t, resp.NeedChangePassword, "首次登录时 NeedChangePassword 应为 true")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L02-P2-EnterpriseID含非法字符", func(t *testing.T) {
		svc, _, cleanup := newMockAuthService(t)
		defer cleanup()

		badReq := LoginRequest{Account: "testuser", Password: testPassword, EnterpriseID: "ent;DROP"}
		resp, err := svc.Login(t.Context(), badReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.Nil(t, resp)
	})

	t.Run("TC-L03-P2-EnterpriseID空字符串", func(t *testing.T) {
		svc, _, cleanup := newMockAuthService(t)
		defer cleanup()

		badReq := LoginRequest{Account: "testuser", Password: testPassword, EnterpriseID: ""}
		resp, err := svc.Login(t.Context(), badReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.Nil(t, resp)
	})

	t.Run("TC-L04-P3-开启事务失败", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin().WillReturnError(errors.New("connection refused"))

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.Error(t, err, "Begin 失败应返回错误")
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "开启事务失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L05-P4-Schema切换失败", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnError(errors.New("unknown database"))
		mock.ExpectRollback()

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.Error(t, err, "USE 失败应返回错误")
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "schema 切换失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L06-P5-查询用户DB错误", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("table locked"))
		mock.ExpectRollback()

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "查询用户失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L07-P6-用户不存在", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		// 返回空结果 → gorm.ErrRecordNotFound
		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("ghostuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		mock.ExpectRollback()

		unknownReq := LoginRequest{Account: "ghostuser", Password: "anything", EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), unknownReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L08-P7-账号已禁用", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("disableduser", userHash, "禁用用户", "ent001", nil, 1, nil, false, true, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("disableduser", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		mock.ExpectRollback()

		disabledReq := LoginRequest{Account: "disableduser", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), disabledReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrAccountDisabled)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L09-P8-账号已锁定", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		// locked_until=NULL → 保底逻辑：查到 count>=5 → UpdateLockedUntilWithTx → LockError
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("lockeduser", userHash, "锁定用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("lockeduser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: Count=5 → 已锁定 → 回填 locked_until
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(5)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)
		// UpdateLockedUntilWithTx 回填 locked_until
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectRollback()

		lockedReq := LoginRequest{Account: "lockeduser", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), lockedReq, "192.168.1.1")
		require.Error(t, err)
		var lockErr *LockError
		assert.True(t, errors.As(err, &lockErr), "锁定错误应为 *LockError 类型")
		assert.Greater(t, lockErr.RemainingSeconds, 0, "剩余秒数应 > 0")
		assert.NotEmpty(t, lockErr.LockedUntil, "lockedUntil 不应为空")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L10-P9-锁定检查查询失败", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("erruser", userHash, "错误用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("erruser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: 查询 login_attempt 失败
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnError(errors.New("connection timeout"))
		mock.ExpectRollback()

		errReq := LoginRequest{Account: "erruser", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), errReq, "192.168.1.1")
		assert.Error(t, err, "锁定检查查询失败应返回错误")
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "检查登录锁定状态失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L11-01-P10-密码错误触发锁定", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		wrongHash := testBcryptHash(t, "wrongpassword")
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("pwerruser", wrongHash, "密码错误用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("pwerruser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: 4 次失败（< 5，未锁定）
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(4)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)

		// 密码错误：主事务回滚
		mock.ExpectRollback()

		// 独立事务：Begin → USE → Insert → Count=5 → UPDATE locked_until → Commit → LockError
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO .*login_attempt").WillReturnResult(sqlmock.NewResult(1, 1))
		lockRows2 := sqlmock.NewRows([]string{"count"}).AddRow(5)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows2)
		// failCount >= 5 → UpdateLockedUntilWithTx
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		pwErrReq := LoginRequest{Account: "pwerruser", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), pwErrReq, "192.168.1.1")
		// 本次触发锁定（记录后 count=5）→ 返回 LockError
		require.Error(t, err)
		var lockErr11 *LockError
		assert.True(t, errors.As(err, &lockErr11), "触发锁定应返回 *LockError")
		assert.Greater(t, lockErr11.RemainingSeconds, 0)
		assert.NotEmpty(t, lockErr11.LockedUntil)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L11-02-P10-密码错误未达阈值", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		wrongHash := testBcryptHash(t, "wrongpassword")
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("pwerr2", wrongHash, "密码错误用户2", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("pwerr2", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(3) // 3<5
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)

		mock.ExpectRollback()

		// 独立事务：Begin → USE → Insert → Count=4(<5) → Commit → ErrWrongPassword
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO .*login_attempt").WillReturnResult(sqlmock.NewResult(1, 1))
		lockRows2 := sqlmock.NewRows([]string{"count"}).AddRow(4) // 4<5
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows2)
		mock.ExpectCommit()

		pwErrReq := LoginRequest{Account: "pwerr2", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), pwErrReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrWrongPassword)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-L12-P12-角色查询失败", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("norole", userHash, "无角色用户", "ent001", nil, 99, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("norole", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)
		mock.ExpectExec("INSERT INTO .*login_attempt").
			WillReturnResult(sqlmock.NewResult(1, 1))

		// tx.Model(&user).Update("locked_until", nil): 清除锁定
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))

		// Role query fails
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(99, sqlmock.AnyArg()).
			WillReturnError(errors.New("role table missing"))
		mock.ExpectRollback()

		noroleReq := LoginRequest{Account: "norole", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), noroleReq, "192.168.1.1")
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "查询角色信息失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L18: 企业暂停服务 → ErrEnterpriseSuspended
	t.Run("TC-L18-企业暂停服务", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		entRows := sqlmock.NewRows(enterpriseColumns()).
			AddRow("ent001", "暂停企业", "TAX001", "信息技术", "suspended", nil, time.Now(), nil)
		mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
			WithArgs("ent001", sqlmock.AnyArg()).
			WillReturnRows(entRows)

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrEnterpriseSuspended)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L19: 企业已归档 → ErrEnterpriseArchived
	t.Run("TC-L19-企业已归档", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		entRows := sqlmock.NewRows(enterpriseColumns()).
			AddRow("ent001", "归档企业", "TAX001", "信息技术", "archived", nil, time.Now(), nil)
		mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
			WithArgs("ent001", sqlmock.AnyArg()).
			WillReturnRows(entRows)

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrEnterpriseArchived)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L20: 企业不存在 → ErrUserNotFound（不暴露企业是否存在的语义）
	t.Run("TC-L20-企业不存在", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		entRows := sqlmock.NewRows(enterpriseColumns())
		mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
			WithArgs("ent001", sqlmock.AnyArg()).
			WillReturnRows(entRows)

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L21: 企业查询DB错误 → 非 sentinel error
	t.Run("TC-L21-企业查询DB错误", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT \\* FROM `yiyanzhiyun`\\.`enterprise` WHERE enterprise_id").
			WithArgs("ent001", sqlmock.AnyArg()).
			WillReturnError(errors.New("connection timeout"))

		resp, err := svc.Login(t.Context(), validReq, "192.168.1.1")
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "查询企业状态失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L22: platform 用户登录 → 跳过企业状态检查，直接查 tenant_platform.user
	t.Run("TC-L22-platform用户登录跳过企业状态检查", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
		platformReq := LoginRequest{EnterpriseID: "platform", Account: "admin", Password: "admin123"}

		// platform 用户跳过 enterprise 查询，直接进入事务
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_platform").WillReturnResult(sqlmock.NewResult(0, 0))

		now := time.Now()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("admin", string(userHash), "服务商管理员", "platform", nil, 0, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM `user` WHERE account").
			WithArgs("admin", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: 0 次失败 → 未锁定
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)

		mock.ExpectExec("INSERT INTO .*login_attempt.*").WillReturnResult(sqlmock.NewResult(1, 1))

		// 清除 locked_until
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").WillReturnResult(sqlmock.NewResult(0, 1))

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(0, "R0", "platform", nil, nil)
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(0, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		mock.ExpectCommit()

		resp, err := svc.Login(t.Context(), platformReq, "192.168.1.1")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "R0", resp.Role)
		assert.Equal(t, "platform", resp.Level)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestAuthService_LoginWeCom — 企微扫码登录
// =============================================================================

func TestAuthService_LoginWeCom(t *testing.T) {
	t.Run("骨架-始终返回未绑定", func(t *testing.T) {
		svc, _, cleanup := newMockAuthService(t)
		defer cleanup()

		req := WeComLoginRequest{Code: "auth_code_123"}
		resp, err := svc.LoginWeCom(t.Context(), req, "192.168.1.1")
		assert.ErrorIs(t, err, ErrWeComUnbound)
		assert.Nil(t, resp, "骨架实现始终返回 nil 响应")
	})

	t.Run("边界值-空Code", func(t *testing.T) {
		svc, _, cleanup := newMockAuthService(t)
		defer cleanup()

		req := WeComLoginRequest{Code: ""}
		resp, err := svc.LoginWeCom(t.Context(), req, "192.168.1.1")
		assert.ErrorIs(t, err, ErrWeComUnbound)
		assert.Nil(t, resp)
	})
}

// =============================================================================
// TestAuthService_ChangePassword — 修改密码
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 路径        | 关键条件                    | 预期 sentinel error       |
// |-----------|---------------------|-----------------------------|----------------------|
// | TC-CP01   | P1-正常改密成功        | P1 成功路径  | 全部校验通过                | nil                             |
// | TC-CP02   | P2-用户不存在          | P2 异常分支  | 空结果                     | ErrUserNotFound                  |
// | TC-CP03   | P3-查询用户DB错误      | P3 异常分支  | mock DB 错误               | error (非 sentinel)              |
// | TC-CP04   | P4-原密码错误          | P4 异常分支  | bcrypt 不匹配              | ErrWrongOldPassword              |
// | TC-CP05   | P5-新密码强度不足(长度) | P5 异常分支  | 密码<8位                   | ErrWeakPassword                  |
// | TC-CP06   | P5-新密码强度不足(类型) | P5 异常分支  | 只有一种字符类型            | ErrWeakPassword                  |
// | TC-CP07   | P6-更新密码DB失败      | P6 异常分支  | mock Updates 错误          | error (非 sentinel)              |
// | TC-CP08   | P4-首次登录不传原密码    | P4 成功路径  | is_first_login=true, OldPassword="" | nil                |
// | TC-CP09   | P4-首次登录传正确原密码  | P4 成功路径  | is_first_login=true, OldPassword=correct | nil           |
// | TC-CP10   | P4-首次登录传错误原密码  | P4 异常分支  | is_first_login=true, OldPassword=wrong | ErrWrongOldPassword          |
// | TC-CP11   | P5-非首次登录不传原密码  | P5 异常分支  | is_first_login=false, OldPassword=""  | ErrOldPasswordRequired       |

func TestAuthService_ChangePassword(t *testing.T) {
	oldPassword := "OldPass@123"
	newPassword := "NewPass@456"

	t.Run("TC-CP01-P1-正常改密成功", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		oldHash := testBcryptHash(t, oldPassword)

		mock.ExpectBegin()
		// ChangePassword 不执行 USE（tx 已由 TenantMiddleware 切换 Schema）

		// Query user
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpuser", oldHash, "改密用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 密码更新：在 tx 上直接执行 Updates（GORM 不会在已开启的事务上重复包裹）
		mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpuser", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: newPassword,
		})
		assert.NoError(t, err, "正常改密不应返回错误")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP02-P2-用户不存在", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("ghost", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "ghost", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: newPassword,
		})
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP03-P3-查询用户DB错误", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		mock.ExpectBegin()
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("table not found"))

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "testuser", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: newPassword,
		})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "查询用户失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP04-P4-原密码错误", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		correctHash := testBcryptHash(t, "DifferentPassword@123")
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpuser2", correctHash, "用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpuser2", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpuser2", ChangePasswordRequest{
			OldPassword: oldPassword, // 使用错误的旧密码
			NewPassword: newPassword,
		})
		assert.ErrorIs(t, err, ErrWrongOldPassword)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP05-P5-新密码强度不足(长度)", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		correctHash := testBcryptHash(t, oldPassword)
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpuser3", correctHash, "用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpuser3", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpuser3", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: "Ab1", // 只有3位，太短
		})
		assert.ErrorIs(t, err, ErrWeakPassword)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP06-P5-新密码强度不足(仅小写)", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		correctHash := testBcryptHash(t, oldPassword)
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpuser4", correctHash, "用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpuser4", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpuser4", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: "abcdefgh", // 仅小写，只有1种类型
		})
		assert.ErrorIs(t, err, ErrWeakPassword)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP08-首次登录不传原密码改密成功", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		oldHash := testBcryptHash(t, oldPassword)

		mock.ExpectBegin()
		// 用户 is_first_login=true
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpfirst1", oldHash, "首次用户", "ent001", nil, 1, nil, true, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpfirst1", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		// 旧密码校验被跳过，直接执行密码更新
		mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpfirst1", ChangePasswordRequest{
			OldPassword: "", // 首次登录不传原密码
			NewPassword: newPassword,
		})
		assert.NoError(t, err, "首次登录不传原密码应改密成功")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP09-首次登录传正确原密码改密成功", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		oldHash := testBcryptHash(t, oldPassword)

		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpfirst2", oldHash, "首次用户2", "ent001", nil, 1, nil, true, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpfirst2", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		// 旧密码正确则通过校验，继续更新
		mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpfirst2", ChangePasswordRequest{
			OldPassword: oldPassword, // 首次登录传正确原密码
			NewPassword: newPassword,
		})
		assert.NoError(t, err, "首次登录传正确原密码应改密成功")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP10-首次登录传错误原密码返回ErrWrongOldPassword", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		wrongOldHash := testBcryptHash(t, "WrongOldPass@123")

		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpfirst3", wrongOldHash, "首次用户3", "ent001", nil, 1, nil, true, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpfirst3", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpfirst3", ChangePasswordRequest{
			OldPassword: oldPassword, // 传错误原密码
			NewPassword: newPassword,
		})
		assert.ErrorIs(t, err, ErrWrongOldPassword, "首次登录传错误原密码应返回 ErrWrongOldPassword")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP11-非首次登录不传原密码返回ErrOldPasswordRequired", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		oldHash := testBcryptHash(t, oldPassword)

		mock.ExpectBegin()
		// 用户 is_first_login=false（非首次登录）
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpnotfirst", oldHash, "非首次用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpnotfirst", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpnotfirst", ChangePasswordRequest{
			OldPassword: "", // 非首次登录不传原密码
			NewPassword: newPassword,
		})
		assert.ErrorIs(t, err, ErrOldPasswordRequired, "非首次登录不传原密码应返回 ErrOldPasswordRequired")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CP07-P6-更新密码DB失败", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		correctHash := testBcryptHash(t, oldPassword)
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("cpuser5", correctHash, "用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("cpuser5", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 密码更新：在 tx 上直接执行 Updates（GORM 不会重复包裹事务）
		mock.ExpectExec("UPDATE .*user.*SET.*password_hash").
			WillReturnError(errors.New("disk full"))

		err := svc.ChangePassword(t.Context(), gormDB.Begin(), "cpuser5", ChangePasswordRequest{
			OldPassword: oldPassword,
			NewPassword: newPassword,
		})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "更新密码失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestAuthService_GetProfile — 获取当前用户信息
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                 | 路径        | 关键条件                    | 预期结果                   |
// |-----------|---------------------|---------------------------|----------------------------|
// | TC-GP01   | P1-正常获取(含部门)    | P1 成功路径  | 全部字段有值, 已绑定企微     | ProfileResponse (weekbound=true)  |
// | TC-GP02   | P1-正常获取(无部门)    | 分支        | Department=nil            | Department 字段省略        |
// | TC-GP03   | P1-企微未绑定          | 分支        | FindByUserAccountWithTx 失败 | WecomBound=false          |
// | TC-GP04   | P2-用户不存在          | P2 异常分支  | 空结果                     | ErrUserNotFound            |
// | TC-GP05   | P3-查询用户DB错误      | P3 异常分支  | mock DB 错误               | error (非 sentinel)        |
// | TC-GP06   | P4-角色查询失败        | P4 异常分支  | mock role Query 错误        | error (非 sentinel)        |

func TestAuthService_GetProfile(t *testing.T) {
	t.Run("TC-GP01-P1-正常获取含部门已绑定", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		dept := "技术部"
		now := time.Now()
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("profileuser", "hash123", "张三", "ent001", &dept, 3, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("profileuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// Query role
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(3, "项目经理", "tenant", "policy_3", "项目管理")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(3, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		// WecomBinding: found
		wbRows := sqlmock.NewRows(wecomBindingColumnsForService()).
			AddRow(uint64(1), "profileuser", "oOpenID123", now)
		mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
			WithArgs("profileuser", sqlmock.AnyArg()).
			WillReturnRows(wbRows)

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "profileuser")
		require.NoError(t, err)
		require.NotNil(t, resp)

		assert.Equal(t, "profileuser", resp.Account)
		assert.Equal(t, "张三", resp.Name)
		assert.Equal(t, "技术部", resp.Department)
		assert.Equal(t, "项目经理", resp.Role)
		assert.Equal(t, "tenant", resp.Level)
		assert.Equal(t, "ent001", resp.EnterpriseID)
		assert.True(t, resp.WecomBound, "已绑定企微时应为 true")
		assert.False(t, resp.IsFirstLogin)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-GP02-P1-无部门字段省略", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		now := time.Now()
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("nodept", "hash456", "李四", "ent001", nil, 2, nil, true, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("nodept", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(2, "普通员工", "tenant", "policy_2", "员工")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(2, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		// WecomBinding: not found
		wbRows := sqlmock.NewRows(wecomBindingColumnsForService())
		mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
			WithArgs("nodept", sqlmock.AnyArg()).
			WillReturnRows(wbRows)

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "nodept")
		require.NoError(t, err)
		assert.Equal(t, "", resp.Department, "无部门时 Department 应为空字符串")
		assert.False(t, resp.WecomBound, "未绑定时应为 false")
		assert.True(t, resp.IsFirstLogin)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-GP03-P1-企微未绑定", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		now := time.Now()
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("nowecom", "hash789", "王五", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("nowecom", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "platform", "policy_1", "系统管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		// WecomBinding: error (not found)
		mock.ExpectQuery("SELECT \\* FROM .*wecom_binding.*WHERE user_account").
			WithArgs("nowecom", sqlmock.AnyArg()).
			WillReturnError(errors.New("record not found")) // gorm.ErrRecordNotFound

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "nowecom")
		require.NoError(t, err)
		assert.Equal(t, "nowecom", resp.Account)
		assert.False(t, resp.WecomBound, "查询绑定时出错（未绑定） 应为 false")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-GP04-P2-用户不存在", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("nobody", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "nobody")
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-GP05-P3-查询用户DB错误", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		mock.ExpectBegin()
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("database connection lost"))

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "testuser")
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "查询用户失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-GP06-P4-角色查询失败", func(t *testing.T) {
		gormDB, mock, cleanup := newMockAuthDB(t)
		defer cleanup()

		svc := NewAuthService(gormDB, "secret", 24, config.WeComConfig{},
			repository.NewLoginAttemptRepo(gormDB),
			repository.NewWecomBindingRepo(gormDB),
		)

		now := time.Now()
		mock.ExpectBegin()
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("badrole", "hash", "坏角色", "ent001", nil, 99, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("badrole", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(99, sqlmock.AnyArg()).
			WillReturnError(errors.New("role not found"))

		resp, err := svc.GetProfile(t.Context(), gormDB.Begin(), "badrole")
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.Contains(t, err.Error(), "查询角色信息失败")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestValidatePasswordStrength — 密码强度校验
// =============================================================================
//
// 白盒控制流图：
//
//	入口 → 长度<8? → Yes: return ErrWeakPassword
//	No → 检查含大写? → 检查含小写? → 检查含数字?
//	→ typeCount >= 2? → Yes: nil / No: ErrWeakPassword
//
// 测试用例表：
//
// | 编号    | 名称                     | 路径/等价类       | 密码                   | 预期结果          |
// |---------|-------------------------|------------------|-----------------------|------------------|
// | TC-PS01 | P1-三种类型全有           | P1 成功路径       | "Abcdefg1"            | nil              |
// | TC-PS02 | P1-大写+小写              | P1 成功路径       | "Abcdefgh"            | nil              |
// | TC-PS03 | P1-大写+数字              | P1 成功路径       | "ABCDEFG1"            | nil              |
// | TC-PS04 | P1-小写+数字              | P1 成功路径       | "abcdefg1"            | nil              |
// | TC-PS05 | P2-长度不足(7位)         | P2 边界值         | "Ab1cdef"             | ErrWeakPassword  |
// | TC-PS06 | P2-长度=8(边界)          | P2 边界值         | "Abcdef12"            | nil (2类型)      |
// | TC-PS07 | P2-长度=8(只有大写)      | P3 边界值         | "ABCDEFGH"            | ErrWeakPassword  |
// | TC-PS08 | P3-只有数字              | P3 失败路径       | "12345678"            | ErrWeakPassword  |
// | TC-PS09 | P3-只有小写              | P3 失败路径       | "abcdefgh"            | ErrWeakPassword  |
// | TC-PS10 | P3-仅特殊字符            | P3 边界值         | "@#$%^&*("            | ErrWeakPassword  |
// | TC-PS11 | P2-空字符串              | 边界值            | ""                    | ErrWeakPassword  |
// | TC-PS12 | P2-超长密码              | 边界值            | "Aa1" + 100位 padding | nil (>=8 + 3类型) |

func TestValidatePasswordStrength(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  error
	}{
		// 成功路径
		{"TC-PS01-P1-三种类型全有", "Abcdefg1", nil},
		{"TC-PS02-P1-大写+小写", "Abcdefgh", nil},
		{"TC-PS03-P1-大写+数字", "ABCDEFG1", nil},
		{"TC-PS04-P1-小写+数字", "abcdefg1", nil},
		{"TC-PS06-P2-长度=8(刚好边界)", "Abcdef12", nil},

		// 长度不足
		{"TC-PS05-P2-长度不足7位", "Ab1cdef", ErrWeakPassword},
		{"TC-PS11-P2-空字符串", "", ErrWeakPassword},
		{"TC-PS11-P2-单字符", "A", ErrWeakPassword},

		// 只有一种类型
		{"TC-PS08-P3-只有数字(8位)", "12345678", ErrWeakPassword},
		{"TC-PS09-P3-只有小写(8位)", "abcdefgh", ErrWeakPassword},
		{"TC-PS07-P3-只有大写(8位)", "ABCDEFGH", ErrWeakPassword},
		{"TC-PS10-P3-仅特殊字符", "@#$%^&*(", ErrWeakPassword},

		// 边界值
		{"TC-PS12-P2-超长密码100位", "Aa1abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890abcdefghij", nil},
		{"边界-长度9位三类型", "Abcdefgh1", nil},
		{"边界-长度8位仅大写数字", "ABCDEF12", nil},
		{"边界-长度8位仅小写数字", "abcdef12", nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePasswordStrength(tt.password)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err, "期望密码强度校验通过")
			}
		})
	}
}

// =============================================================================
// TestLockError — LockError.Error() 方法
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                     | RemainingSeconds | 预期 Error() 输出                  |
// |-----------|--------------------------|-----------------|------------------------------------|
// | TC-LE01   | 正常格式化剩余分钟数      | 1800 (30min)    | "账号已锁定，请30分钟后重试"        |
// | TC-LE02   | 119秒→1分钟（向下取整）   | 119             | "账号已锁定，请1分钟后重试"         |
// | TC-LE03   | 120秒→2分钟              | 120             | "账号已锁定，请2分钟后重试"         |
// | TC-LE04   | 1秒→最少1分钟            | 1               | "账号已锁定，请1分钟后重试"         |
// | TC-LE05   | 0秒→最少1分钟            | 0               | "账号已锁定，请1分钟后重试"         |

func TestLockError(t *testing.T) {
	tests := []struct {
		name             string
		remainingSeconds int
		lockedUntil      string
		wantErrorMsg     string
	}{
		{"TC-LE01-正常格式化30分钟", 1800, "2026-05-23T15:30:00Z", "账号已锁定，请30分钟后重试"},
		{"TC-LE02-119秒向下取整为1分钟", 119, "2026-05-23T15:02:00Z", "账号已锁定，请1分钟后重试"},
		{"TC-LE03-120秒=2分钟", 120, "2026-05-23T15:02:00Z", "账号已锁定，请2分钟后重试"},
		{"TC-LE04-1秒最少1分钟", 1, "2026-05-23T15:00:01Z", "账号已锁定，请1分钟后重试"},
		{"TC-LE05-0秒最少1分钟", 0, "2026-05-23T15:00:00Z", "账号已锁定，请1分钟后重试"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lockErr := &LockError{
				RemainingSeconds: tt.remainingSeconds,
				LockedUntil:      tt.lockedUntil,
			}
			assert.Equal(t, tt.wantErrorMsg, lockErr.Error())
		})
	}
}

// =============================================================================
// TestAuthService_Login_LockedAdvanced — 登录锁定增强场景
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称                                   | 关键条件                                         | 预期结果                     |
// |---------|---------------------------------------|-------------------------------------------------|-----------------------------|
// | TC-L13  | locked_until在有效期内→LockError       | LockedUntil=now+20min, 不查 count               | LockError(remaining>0)       |
// | TC-L14  | locked_until已过期→异步清除+正常登录    | LockedUntil=now-5min, 密码正确, 不查 count      | LoginResponse(nil error)     |
// | TC-L15  | locked_until=NULL+count>=5→保底回填     | locked_until=nil, count=5, 回填+LockError       | LockError(remaining>0)       |
// | TC-L16  | 密码错误后独立事务USE失败→降级          | 密码错误, recTx USE 失败, 不崩溃                | ErrWrongPassword             |
// | TC-L17  | 密码错误后失败次数刚好=5→LockError      | 主tx count=4(<5), recTx count=5, 设置locked_until | LockError(remaining>0)       |

func TestAuthService_Login_LockedAdvanced(t *testing.T) {

	// TC-L13: locked_until 在有效期内 → 直接返回 LockError（不查 count）
	t.Run("TC-L13-locked_until有效期内返回LockError", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		futureLock := time.Now().Add(20 * time.Minute)

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("lockedfuture", userHash, "未来锁定用户", "ent001", nil, 1, nil, false, false, &futureLock, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("lockedfuture", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		// isAccountLocked: LockedUntil.After(now) → LockError，不查 count
		mock.ExpectRollback()

		req := LoginRequest{Account: "lockedfuture", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), req, "192.168.1.1")
		require.Error(t, err)
		var lockErr *LockError
		assert.True(t, errors.As(err, &lockErr), "应返回 *LockError")
		assert.Greater(t, lockErr.RemainingSeconds, 0, "剩余秒数应>0")
		assert.NotEmpty(t, lockErr.LockedUntil)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L14: locked_until 已过期 → 异步清除 + 正常登录（不查 count）
	t.Run("TC-L14-locked_until已过期正常登录", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		expiredLock := time.Now().Add(-5 * time.Minute)

		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("expiredlock", userHash, "过期锁定用户", "ent001", nil, 1, nil, false, false, &expiredLock, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("expiredlock", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		// isAccountLocked: LockedUntil 已过期 → goroutine 异步清除（独立事务不受 mock 控制）→ 返回 nil
		// 继续正常登录流程
		mock.ExpectExec("INSERT INTO .*login_attempt").
			WillReturnResult(sqlmock.NewResult(1, 1))
		// tx.Model(&user).Update("locked_until", nil) 在主事务内
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "platform", "policy_1", "系统管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)
		mock.ExpectCommit()

		req := LoginRequest{Account: "expiredlock", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), req, "192.168.1.1")
		require.NoError(t, err, "locked_until 过期后应正常登录")
		require.NotNil(t, resp)
		assert.Equal(t, "expiredlock", resp.UserID)
		// 注意：goroutine 异步清除操作不会阻塞，ExpectationsWereMet 可能因 goroutine 产生的
		// Begin/USE/UPDATE/Commit 调用顺序不确定而失败，因此此处不调用 ExpectationsWereMet。
		// 登录成功即已验证核心逻辑。
	})

	// TC-L15: locked_until=NULL + login_attempt>=5 → 保底回填 + LockError
	t.Run("TC-L15-locked_until为空且count达到阈值", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		userHash := testBcryptHash(t, testPassword)
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		// locked_until=NULL（正常用户）
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("fallback", userHash, "保底用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("fallback", sqlmock.AnyArg()).
			WillReturnRows(userRows)
		// isAccountLocked: locked_until nil → 查 count → 5>=5 → UpdateLockedUntilWithTx → LockError
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(5)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectRollback()

		req := LoginRequest{Account: "fallback", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), req, "192.168.1.1")
		require.Error(t, err)
		var lockErr *LockError
		assert.True(t, errors.As(err, &lockErr), "保底逻辑应返回 *LockError")
		assert.Greater(t, lockErr.RemainingSeconds, 0)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L16: 密码错误后独立事务 USE 失败 → 降级返回 ErrWrongPassword（不崩溃）
	t.Run("TC-L16-密码错误后独立事务USE失败降级", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		wrongHash := testBcryptHash(t, "wrongpassword")
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("downgrade", wrongHash, "降级用户", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("downgrade", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: count=2 < 5 → 未锁定
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)

		// bcrypt 不匹配 → 主事务回滚
		mock.ExpectRollback()

		// 独立事务：Begin → USE 失败 → Rollback → 降级返回 ErrWrongPassword
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnError(errors.New("unknown schema"))
		mock.ExpectRollback()

		req := LoginRequest{Account: "downgrade", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), req, "192.168.1.1")
		assert.ErrorIs(t, err, ErrWrongPassword, "独立事务失败应降级返回 ErrWrongPassword")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	// TC-L17: 密码错误后失败次数刚好=5 → 设置 locked_until + 返回 LockError
	t.Run("TC-L17-密码错误失败次数刚好等于5触发锁定", func(t *testing.T) {
		svc, mock, cleanup := newMockAuthService(t)
		defer cleanup()

		wrongHash := testBcryptHash(t, "wrongpassword")
		mockEnterpriseActive(mock, "ent001")
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("exact5", wrongHash, "刚好5次", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("exact5", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// isAccountLocked: count=4 < 5 → 未锁定
		lockRows := sqlmock.NewRows([]string{"count"}).AddRow(4)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows)

		// 密码错误 → 主事务回滚
		mock.ExpectRollback()

		// 独立事务：Begin → USE → Insert → Count=5 → UPDATE locked_until → Commit → LockError
		mock.ExpectBegin()
		mock.ExpectExec("USE tenant_ent001").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec("INSERT INTO .*login_attempt").WillReturnResult(sqlmock.NewResult(1, 1))
		lockRows2 := sqlmock.NewRows([]string{"count"}).AddRow(5)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*login_attempt.*WHERE").
			WillReturnRows(lockRows2)
		mock.ExpectExec("UPDATE .*user.*SET.*locked_until").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		req := LoginRequest{Account: "exact5", Password: testPassword, EnterpriseID: "ent001"}
		resp, err := svc.Login(t.Context(), req, "192.168.1.1")
		require.Error(t, err)
		var lockErr *LockError
		assert.True(t, errors.As(err, &lockErr), "刚好5次失败应返回 *LockError")
		assert.Greater(t, lockErr.RemainingSeconds, 0)
		assert.NotEmpty(t, lockErr.LockedUntil)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// wecomBindingColumnsForService 返回 WecomBinding 表列名（service 测试用）
// =============================================================================

func wecomBindingColumnsForService() []string {
	return []string{"id", "user_account", "wecom_openid", "bind_time"}
}

// 确保 context 包被使用
var _ = context.Background
