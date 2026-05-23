// 用户管理服务层单元测试
//
// 功能描述：覆盖 UserService 全部 4 个公开方法（CreateUser、ListUsers、UpdateUser、DisableUser）
// 的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法所有独立执行路径，覆盖率 >= 90%）
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、空值、边界值±1）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//
// CreateUser 测试用例表：
//
// | 编号      | 名称              | 路径        | 关键条件                    | 预期 sentinel error      |
// |-----------|------------------|-------------|----------------------------|--------------------------|
// | TC-CU01   | P1-自动生成密码   | P1 成功路径 | 未提供初始密码，自动生成     | nil + CreateUserResponse |
// | TC-CU02   | P1-显式密码       | P1 成功路径 | 提供有效初始密码            | nil + CreateUserResponse |
// | TC-CU03   | P2-账号已存在     | P2 异常分支 | account 重复               | ErrAccountExists         |
// | TC-CU04   | P2-角色不存在     | P2 异常分支 | role_id 不在 role 表中     | ErrRoleNotFound          |
// | TC-CU05   | P2-R0 被拒绝      | P2 异常分支 | role.Level == "platform"   | ErrInvalidRole           |
// | TC-CU06   | P2-查询用户 DB 错误 | P2 异常分支 | mock 返回 DB 错误          | error (非 sentinel)      |
// | TC-CU07   | P2-插入 DB 错误   | P2 异常分支 | mock Create 返回错误       | error (非 sentinel)      |
// | TC-CU08   | P2-密码太弱       | P2 异常分支 | 密码不满足强度要求          | ErrWeakPassword          |
// | TC-CU09   | P2-查询角色 DB 错误  | P2 异常分支 | mock 角色查询返回 DB 错误    | error (非 sentinel)      |
//
// ListUsers 测试用例表：
//
// | 编号      | 名称              | 路径        | 关键条件                    | 预期 sentinel error      |
// |-----------|------------------|-------------|----------------------------|--------------------------|
// | TC-LU01   | P1-全部           | P1 成功路径 | status=""                  | nil + PageResponse       |
// | TC-LU02   | P1-department 筛选 | P1 成功路径 | department != ""           | nil + PageResponse       |
// | TC-LU03   | P1-status=active  | P1 成功路径 | status="active"            | nil + PageResponse       |
// | TC-LU04   | P1-status=disabled| P1 成功路径 | status="disabled"          | nil + PageResponse       |
// | TC-LU05   | P2-无效 status    | P2 异常分支 | status 为非法值             | ErrInvalidStatus         |
// | TC-LU06   | P2-DB 错误        | P2 异常分支 | mock Count 返回错误         | error (非 sentinel)      |
//
// UpdateUser 测试用例表：
//
// | 编号      | 名称              | 路径        | 关键条件                    | 预期 sentinel error      |
// |-----------|------------------|-------------|----------------------------|--------------------------|
// | TC-UU01   | P1-更新 name      | P1 成功路径 | Name 非 nil                | nil                      |
// | TC-UU02   | P1-更新 department| P1 成功路径 | Department 非 nil          | nil                      |
// | TC-UU03   | P1-更新 role_id   | P1 成功路径 | RoleID 非 nil，有效角色     | nil                      |
// | TC-UU04   | P2-用户不存在     | P2 异常分支 | account 不存在              | ErrUserNotFound          |
// | TC-UU05   | P2-R0 拒绝        | P2 异常分支 | role.Level == "platform"   | ErrInvalidRole           |
// | TC-UU06   | P2-DB 错误        | P2 异常分支 | mock 返回 DB 错误           | error (非 sentinel)      |
// | TC-UU07   | P2-无字段更新     | P2 异常分支 | 所有字段为 nil             | nil（非错误）             |
// | TC-UU08   | P2-Updates DB 错误     | P2 异常分支 | mock Updates 返回 DB 错误   | error (非 sentinel)      |
// | TC-UU09   | P2-角色不存在(roleID)   | P2 异常分支 | roleID 指向不存在的角色      | ErrRoleNotFound          |
// | TC-UU10   | P2-查角色 DB 错误(roleID)| P2 异常分支 | mock 角色查询返回 DB 错误     | error (非 sentinel)      |
//
// DisableUser 测试用例表：
//
// | 编号      | 名称              | 路径        | 关键条件                    | 预期 sentinel error      |
// |-----------|------------------|-------------|----------------------------|--------------------------|
// | TC-DU01   | P1-禁用成功       | P1 成功路径 | IsDisabled = true          | nil                      |
// | TC-DU02   | P1-启用成功       | P1 成功路径 | IsDisabled = false         | nil                      |
// | TC-DU03   | P2-不能禁用自己   | P2 异常分支 | targetAccount == operator  | ErrCannotDisableSelf     |
// | TC-DU04   | P2-不能禁用 R5    | P2 异常分支 | user.RoleID == 5           | ErrCannotDisableR5Admin  |
// | TC-DU05   | P2-用户不存在     | P2 异常分支 | account 不存在              | ErrUserNotFound          |
// | TC-DU06   | P2-DB 错误        | P2 异常分支 | mock 返回 DB 错误           | error (非 sentinel)      |
// | TC-DU07   | P2-更新 DB 错误  | P2 异常分支 | mock Update 返回 DB 错误  | error (非 sentinel)      |
package service

import (
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// ==================== 测试辅助函数 ====================

// newMockUserServiceDB 创建 user service 测试用的 sqlmock + GORM DB 实例
//
// 功能描述：与 newMockServiceDB 类似，但设置 SkipDefaultTransaction=true，
// 因为 UserService 不使用显式事务（由 TenantMiddleware 注入 tx，直接执行 SQL）
func newMockUserServiceDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{SkipDefaultTransaction: true})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("创建 GORM DB 失败: %v", err)
	}

	return gormDB, mock, func() { sqlDB.Close() }
}

// newMockUserService 创建带 mock DB 的 UserService 实例
//
// @param t *testing.T 测试实例
// @return *UserService 用户管理服务
// @return *gorm.DB GORM 数据库实例
// @return sqlmock.Sqlmock mock 接口
// @return func() 清理函数
func newMockUserService(t *testing.T) (*UserService, *gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	gormDB, mock, cleanup := newMockUserServiceDB(t)
	svc := NewUserService(gormDB)
	return svc, gormDB, mock, cleanup
}

// boolPtr 返回 bool 指针
func boolPtr(b bool) *bool {
	return &b
}

// intPtr 返回 int 指针
func intPtr(i int) *int {
	return &i
}

// stringPtr 返回 string 指针
func stringPtr(s string) *string {
	return &s
}

// =============================================================================
// TestUserService_CreateUser
// =============================================================================

func TestUserService_CreateUser(t *testing.T) {
	validReq := CreateUserRequest{
		Account:    "newuser",
		Name:       "新用户",
		Department: "研发部",
		RoleID:     1,
	}

	t.Run("TC-CU01-P1-自动生成密码成功", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 1. 查重 → 不存在
		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 2. 查角色 → 存在，level=tenant
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "tenant", "policy_1", "管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		// 3. 插入用户
		mock.ExpectExec("INSERT INTO .*user").
			WillReturnResult(sqlmock.NewResult(1, 1))

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "newuser", resp.Account)
		assert.Len(t, resp.InitialPassword, 16, "自动生成的密码应为 16 位")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU02-P1-显式密码成功", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		req := validReq
		req.InitialPassword = "Str0ng@Pass"

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "tenant", "policy_1", "管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		mock.ExpectExec("INSERT INTO .*user").
			WillReturnResult(sqlmock.NewResult(1, 1))

		resp, err := svc.CreateUser(t.Context(), db, req, "ent001")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "Str0ng@Pass", resp.InitialPassword, "显式密码应返回相同密码")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU03-P2-账号已存在", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 查重 → 找到记录
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("newuser", "hash", "新用户", "ent001", nil, 1, nil, true, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.ErrorIs(t, err, ErrAccountExists)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU04-P2-角色不存在", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 角色不存在
		roleRows := sqlmock.NewRows(roleColumns())
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.ErrorIs(t, err, ErrRoleNotFound)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU05-P2-R0-平台级角色被拒绝", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 角色存在，但 level=platform
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(0, "平台管理员", "platform", "policy_0", "平台管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.ErrorIs(t, err, ErrInvalidRole)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU06-P2-查询用户DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("connection lost"))

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "connection lost")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU07-P2-插入DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "tenant", "policy_1", "管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		mock.ExpectExec("INSERT INTO .*user").
			WillReturnError(errors.New("disk full"))

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "disk full")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU08-P2-密码太弱", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		req := validReq
		req.InitialPassword = "12345678" // 只有数字，不满足至少两种字符类型

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(1, "管理员", "tenant", "policy_1", "管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(1, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		resp, err := svc.CreateUser(t.Context(), db, req, "ent001")
		assert.ErrorIs(t, err, ErrWeakPassword)
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-CU09-P2-查询角色DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("newuser", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WillReturnError(errors.New("connection lost"))

		resp, err := svc.CreateUser(t.Context(), db, validReq, "ent001")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "connection lost")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestUserService_ListUsers
// =============================================================================

func TestUserService_ListUsers(t *testing.T) {
	defaultQuery := UserListQuery{Page: 1, PageSize: 20}
	now := time.Now()

	t.Run("TC-LU01-P1-全部用户", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(2)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user").
			WillReturnRows(countRows)

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", stringPtr("研发部"), 1, nil, false, false, nil, now).
			AddRow("user2", "hash", "用户2", "ent001", nil, 2, nil, true, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		resp, err := svc.ListUsers(t.Context(), db, defaultQuery)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, int64(2), resp.Total)
		assert.Equal(t, 1, resp.Page)
		assert.Equal(t, 20, resp.PageSize)

		list, ok := resp.List.([]UserListItem)
		require.True(t, ok, "List 应为 []UserListItem 类型")
		assert.Len(t, list, 2)
		assert.Equal(t, "user1", list[0].Account)
		assert.Equal(t, "研发部", list[0].Department)
		assert.Equal(t, "", list[1].Department, "nil department 应为空字符串")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-LU02-P1-按department筛选", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		query := UserListQuery{Page: 1, PageSize: 20, Department: "研发部"}
		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(1)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user.*WHERE department").
			WillReturnRows(countRows)

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", stringPtr("研发部"), 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE department.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		resp, err := svc.ListUsers(t.Context(), db, query)
		require.NoError(t, err)
		assert.Equal(t, int64(1), resp.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-LU03-P1-status=active", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		query := UserListQuery{Page: 1, PageSize: 20, Status: "active"}
		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(1)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user.*WHERE is_disabled").WillReturnRows(countRows)

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE is_disabled.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		resp, err := svc.ListUsers(t.Context(), db, query)
		require.NoError(t, err)
		assert.Equal(t, int64(1), resp.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-LU04-P1-status=disabled", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		query := UserListQuery{Page: 1, PageSize: 20, Status: "disabled"}
		countRows := sqlmock.NewRows([]string{"count(*)"}).AddRow(1)
		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user.*WHERE is_disabled").WillReturnRows(countRows)

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, true, nil, now)
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE is_disabled.*ORDER BY created_at DESC").
			WillReturnRows(userRows)

		resp, err := svc.ListUsers(t.Context(), db, query)
		require.NoError(t, err)
		assert.Equal(t, int64(1), resp.Total)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-LU05-P2-无效status", func(t *testing.T) {
		svc, db, _, cleanup := newMockUserService(t)
		defer cleanup()

		query := UserListQuery{Page: 1, PageSize: 20, Status: "unknown"}
		resp, err := svc.ListUsers(t.Context(), db, query)
		assert.ErrorIs(t, err, ErrInvalidStatus)
		assert.Nil(t, resp)
	})

	t.Run("TC-LU06-P2-计数DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT count\\(\\*\\) FROM .*user").WillReturnError(errors.New("table corrupted"))

		resp, err := svc.ListUsers(t.Context(), db, defaultQuery)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "table corrupted")
		assert.Nil(t, resp)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestUserService_UpdateUser
// =============================================================================

func TestUserService_UpdateUser(t *testing.T) {
	t.Run("TC-UU01-P1-更新name", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 查用户
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "旧名字", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// update name
		mock.ExpectExec("UPDATE .*user.*SET.*name").
			WithArgs("新名字", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{Name: stringPtr("新名字")})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU02-P1-更新department", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*department").
			WithArgs("财务部", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{Department: stringPtr("财务部")})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU03-P1-更新role_id", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 查询新角色 → 有效，level=tenant
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(2, "财务", "tenant", "policy_2", "财务角色")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(2, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		mock.ExpectExec("UPDATE .*user.*SET.*role_id").
			WithArgs(2, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{RoleID: intPtr(2)})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU04-P2-用户不存在", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("ghost", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.UpdateUser(t.Context(), db, "ghost", UpdateUserRequest{Name: stringPtr("新名字")})
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU05-P2-更新为R0被拒绝", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 新角色 level=platform
		roleRows := sqlmock.NewRows(roleColumns()).
			AddRow(0, "平台管理员", "platform", "policy_0", "平台管理员")
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(0, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{RoleID: intPtr(0)})
		assert.ErrorIs(t, err, ErrInvalidRole)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU06-P2-查询用户DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("connection timeout"))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{Name: stringPtr("新名字")})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "connection timeout")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU07-P2-无字段更新-返回nil", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 用户存在，但所有更新字段为 nil → 直接返回 nil
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{})
		assert.NoError(t, err, "无字段更新不应返回错误")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU09-P2-角色不存在(roleID)", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 用户存在
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 角色不存在
		roleRows := sqlmock.NewRows(roleColumns())
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(99, sqlmock.AnyArg()).
			WillReturnRows(roleRows)

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{RoleID: intPtr(99)})
		assert.ErrorIs(t, err, ErrRoleNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU10-P2-查角色DB错误(roleID)", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		// 用户存在
		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		// 角色查询 DB 错误
		mock.ExpectQuery("SELECT \\* FROM .*role.*WHERE role_id").
			WithArgs(2, sqlmock.AnyArg()).
			WillReturnError(errors.New("role table corrupted"))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{RoleID: intPtr(2)})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "role table corrupted")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-UU08-P2-Updates返回DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*name").
			WithArgs("新名字", sqlmock.AnyArg()).
			WillReturnError(errors.New("disk full"))

		err := svc.UpdateUser(t.Context(), db, "user1", UpdateUserRequest{Name: stringPtr("新名字")})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "disk full")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

// =============================================================================
// TestUserService_DisableUser
// =============================================================================

func TestUserService_DisableUser(t *testing.T) {
	t.Run("TC-DU01-P1-禁用成功", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*is_disabled").
			WithArgs(true, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.DisableUser(t.Context(), db, "user1", "admin", DisableUserRequest{IsDisabled: boolPtr(true)})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU02-P1-启用成功", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, true, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*is_disabled").
			WithArgs(false, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := svc.DisableUser(t.Context(), db, "user1", "admin", DisableUserRequest{IsDisabled: boolPtr(false)})
		require.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU03-P2-不能禁用自己", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("admin", "hash", "管理员", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("admin", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.DisableUser(t.Context(), db, "admin", "admin", DisableUserRequest{IsDisabled: boolPtr(true)})
		assert.ErrorIs(t, err, ErrCannotDisableSelf)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU04-P2-不能禁用R5", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("superadmin", "hash", "超级管理员", "ent001", nil, 5, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("superadmin", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.DisableUser(t.Context(), db, "superadmin", "operator", DisableUserRequest{IsDisabled: boolPtr(true)})
		assert.ErrorIs(t, err, ErrCannotDisableR5Admin)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU05-P2-用户不存在", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("ghost", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		err := svc.DisableUser(t.Context(), db, "ghost", "admin", DisableUserRequest{IsDisabled: boolPtr(true)})
		assert.ErrorIs(t, err, ErrUserNotFound)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU06-P2-查询用户DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WillReturnError(errors.New("db error"))

		err := svc.DisableUser(t.Context(), db, "user1", "admin", DisableUserRequest{IsDisabled: boolPtr(true)})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("TC-DU07-P2-更新DB错误", func(t *testing.T) {
		svc, db, mock, cleanup := newMockUserService(t)
		defer cleanup()

		userRows := sqlmock.NewRows(userColumns()).
			AddRow("user1", "hash", "用户1", "ent001", nil, 1, nil, false, false, nil, time.Now())
		mock.ExpectQuery("SELECT \\* FROM .*user.*WHERE account").
			WithArgs("user1", sqlmock.AnyArg()).
			WillReturnRows(userRows)

		mock.ExpectExec("UPDATE .*user.*SET.*is_disabled").
			WithArgs(true, sqlmock.AnyArg()).
			WillReturnError(errors.New("disk full"))

		err := svc.DisableUser(t.Context(), db, "user1", "operator1", DisableUserRequest{IsDisabled: boolPtr(true)})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "disk full")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
