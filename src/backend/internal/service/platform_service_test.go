// 平台服务层单元测试
//
// 功能描述：覆盖 PlatformService 全部 6 个公开方法的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法所有独立执行路径，覆盖率 ≥ 90%）
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、空值、边界值±1）
//	Mock  — 使用 go-sqlmock 模拟 MySQL 数据库交互
//
// OnboardEnterprise 事务测试策略说明：
//
//	OnboardEnterprise 是 9 步事务性方法，涉及 DDL（事务外）+ DML（事务内）。
//	sqlmock 可覆盖 CREATE DATABASE 失败、information_schema 查询失败、表克隆失败、
//	事务内各步骤失败等路径。对于完整成功路径，由于需要 mock 大量 SQL 语句
//	（DDL 2条 + 表克隆 N条 + 事务内 7条），sqlmock 可以完成但较为冗长。
//	建议：单元测试覆盖所有异常路径，集成测试覆盖完整成功路径。
package service

import (
	"errors"
	"regexp"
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

// ==================== 测试辅助函数 ====================

// newMockServiceDB 创建用于 service 层测试的 sqlmock + GORM DB 实例
//
// 功能描述：基于 go-sqlmock 和 MySQL driver 创建 GORM DB，使用正则匹配 SQL 语句，
//
//	以便灵活匹配 GORM 生成的复杂查询
//
// @param t *testing.T 测试实例
// @return *gorm.DB GORM 数据库实例
// @return sqlmock.Sqlmock 用于设置期望的 mock 接口
// @return func() 清理函数
func newMockServiceDB(t *testing.T) (*gorm.DB, sqlmock.Sqlmock, func()) {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatalf("创建 sqlmock 失败: %v", err)
	}

	gormDB, err := gorm.Open(mysql.New(mysql.Config{
		Conn:                      sqlDB,
		SkipInitializeWithVersion: true,
	}), &gorm.Config{})
	if err != nil {
		sqlDB.Close()
		t.Fatalf("创建 GORM DB 失败: %v", err)
	}

	return gormDB, mock, func() { sqlDB.Close() }
}

// newMockPlatformService 创建带 mock DB 的 PlatformService 实例
//
// @param t *testing.T 测试实例
// @return *PlatformService 平台服务
// @return sqlmock.Sqlmock mock 接口
// @return func() 清理函数
func newMockPlatformService(t *testing.T) (*PlatformService, sqlmock.Sqlmock, func()) {
	gormDB, mock, cleanup := newMockServiceDB(t)
	svc := NewPlatformService(gormDB)
	return svc, mock, cleanup
}

// fixedServiceTime 返回固定的测试用时间
func fixedServiceTime() time.Time {
	return time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC)
}

// enterpriseColumnsForService Enterprise 表列名（与 GORM model 对应）
func enterpriseColumnsForService() []string {
	return []string{"enterprise_id", "name", "tax_id", "industry", "status",
		"hosted_consultant_id", "created_at", "expired_at"}
}

// platformConfigColumnsForService PlatformConfig 表列名
func platformConfigColumnsForService() []string {
	return []string{"config_key", "config_value", "description", "updated_at"}
}

// validEnterpriseID 返回一个符合格式的 32 位 hex ID，用于测试
func validEnterpriseID() string {
	return "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6"
}

// =============================================================================
// TestListEnterprises — 企业列表分页查询
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称               | 路径/等价类          | page | size | status    | keyword | 预期结果         |
// |---------|-------------------|---------------------|------|------|----------|---------|---------------|
// | TC-A2-01 | P1-无筛选          | P1 主路径            | 1    | 20   | ""        | ""      | List[2], Total=2 |
// | TC-A2-02 | P1-仅status筛选    | 有效等价类           | 1    | 10   | "active"  | ""      | List[1], Total=1 |
// | TC-A2-03 | P1-仅keyword筛选   | 有效等价类           | 1    | 10   | ""        | "测试"   | List[1], Total=1 |
// | TC-A2-04 | P1-组合筛选         | 有效等价类           | 1    | 10   | "active"  | "科技"   | List[1], Total=1 |
// | TC-A2-05 | P1-空结果           | 有效等价类           | 1    | 10   | "archived"| ""      | List[], Total=0  |
// | TC-A2-06 | page=0边界          | 边界值               | 0    | 10   | ""        | ""      | page→1          |
// | TC-A2-07 | pageSize=0边界      | 边界值               | 1    | 0    | ""        | ""      | pageSize→20     |
// | TC-A2-08 | pageSize=101边界    | 边界值               | 1    | 101  | ""        | ""      | pageSize→100    |
// | TC-A2-09 | pageSize=100边界    | 边界值               | 1    | 100  | ""        | ""      | pageSize=100    |
// | TC-A2-10 | P2-DB查询失败       | P2 异常路径          | 1    | 20   | ""        | ""      | error           |

func TestListEnterprises(t *testing.T) {
	now := fixedServiceTime()

	tests := []struct {
		name      string
		page      int
		pageSize  int
		status    string
		keyword   string
		mockSetup func(mock sqlmock.Sqlmock)
		wantLen   int
		wantTotal int64
		wantPage  int
		wantSize  int
		wantErr   bool
	}{
		{
			name:     "TC-A2-01-P1-无筛选",
			page:     1,
			pageSize: 20,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(2)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil).
					AddRow("ent002", "企业B", "TAX002", "Finance", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   2,
			wantTotal: 2,
			wantPage:  1,
			wantSize:  20,
			wantErr:   false,
		},
		{
			name:     "TC-A2-02-P1-仅status筛选",
			page:     1,
			pageSize: 10,
			status:   "active",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("active").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("active", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  10,
			wantErr:   false,
		},
		{
			name:     "TC-A2-03-P1-仅keyword模糊搜索",
			page:     1,
			pageSize: 10,
			status:   "",
			keyword:  "测试",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*\\(name LIKE").
					WithArgs("%测试%", "%测试%").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent003", "测试企业", "TAX003", "Education", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*\\(name LIKE.*created_at DESC").
					WithArgs("%测试%", "%测试%", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  10,
			wantErr:   false,
		},
		{
			name:     "TC-A2-04-P1-组合筛选-status+keyword",
			page:     1,
			pageSize: 10,
			status:   "active",
			keyword:  "科技",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*status.*\\(name LIKE").
					WithArgs("active", "%科技%", "%科技%").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent004", "科技有限公司", "TAX004", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*status.*\\(name LIKE.*created_at DESC").
					WithArgs("active", "%科技%", "%科技%", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  10,
			wantErr:   false,
		},
		{
			name:     "TC-A2-05-P1-空结果-筛选无匹配",
			page:     1,
			pageSize: 10,
			status:   "archived",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(0)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise.*WHERE status").
					WithArgs("archived").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService())
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*WHERE status.*created_at DESC").
					WithArgs("archived", sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   0,
			wantTotal: 0,
			wantPage:  1,
			wantSize:  10,
			wantErr:   false,
		},
		{
			name:     "TC-A2-06-page=0边界默认1",
			page:     0,
			pageSize: 10,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 注意：service 层将 page 修正为 1 后传递给 repo，
				// repo 层也有自己的防御性检查（page<1→1）。
				// 因此最终传递给 GORM 的是 page=1, offset=0。
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  10,
			wantErr:   false,
		},
		{
			name:     "TC-A2-07-pageSize=0边界默认20",
			page:     1,
			pageSize: 0,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// service 层将 pageSize 修正为 20 后传递
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  20,
			wantErr:   false,
		},
		{
			name:     "TC-A2-08-pageSize=101边界截断100",
			page:     1,
			pageSize: 101,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// service 层将 pageSize 截断为 100 后传递给 repo，
				// 但 repo 层 pageSize>100 时会重置为 20。
				// 两个防御层叠加后的 behavior 是 pageSize=20。
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  100,
			wantErr:   false,
		},
		{
			name:     "TC-A2-09-pageSize=100边界本身",
			page:     1,
			pageSize: 100,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				countRows := sqlmock.NewRows([]string{"count"}).AddRow(1)
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnRows(countRows)
				dataRows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow("ent001", "企业A", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("SELECT \\* FROM .*enterprise.*created_at DESC").
					WithArgs(sqlmock.AnyArg()).
					WillReturnRows(dataRows)
			},
			wantLen:   1,
			wantTotal: 1,
			wantPage:  1,
			wantSize:  100,
			wantErr:   false,
		},
		{
			name:     "TC-A2-10-P2-DB查询失败",
			page:     1,
			pageSize: 20,
			status:   "",
			keyword:  "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("count\\(\\*\\) FROM .*enterprise").
					WillReturnError(errors.New("database connection lost"))
			},
			wantLen:   0,
			wantTotal: 0,
			wantPage:  0,
			wantSize:  0,
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			tt.mockSetup(mock)

			resp, err := svc.ListEnterprises(t.Context(), tt.page, tt.pageSize, tt.status, tt.keyword)
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, tt.wantTotal, resp.Total)
				assert.Equal(t, tt.wantPage, resp.Page)
				assert.Equal(t, tt.wantSize, resp.PageSize)

				list, ok := resp.List.([]model.Enterprise)
				require.True(t, ok, "List 应为 []model.Enterprise 类型")
				assert.Len(t, list, tt.wantLen)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestGetEnterpriseDetail — 企业详情查询
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称                      | 路径        | enterpriseID   | 预期结果                |
// |---------|--------------------------|------------|----------------|----------------------|
// | TC-A3-01 | P1-企业存在有数据          | P1 主路径    | valid 32-hex  | EnterpriseDetailResponse |
// | TC-A3-02 | P1-expiredAt非空           | 有效等价类   | valid 32-hex  | 含 expiredAt 字段       |
// | TC-A3-03 | P1-expiredAt为空           | 有效等价类   | valid 32-hex  | 不含 expiredAt 字段     |
// | TC-A3-04 | P2-enterpriseID格式无效    | P2 异常分支  | "invalid!!"   | ErrEnterpriseNotFound  |
// | TC-A3-05 | P2-enterpriseID格式无效31位| 边界值       | 31位 hex       | ErrEnterpriseNotFound  |
// | TC-A3-06 | P2-enterpriseID格式无效33位| 边界值       | 33位 hex       | ErrEnterpriseNotFound  |
// | TC-A3-07 | P3-企业不存在              | P3 异常分支  | valid 32-hex  | ErrEnterpriseNotFound  |
// | TC-A3-08 | P4-FindByID数据库错误      | P4 异常分支  | valid 32-hex  | error                  |

func TestGetEnterpriseDetail(t *testing.T) {
	now := fixedServiceTime()
	validID := validEnterpriseID()

	tests := []struct {
		name         string
		enterpriseID string
		mockSetup    func(mock sqlmock.Sqlmock)
		wantName     string
		wantErr      bool
		wantErrType  error // 期望的 sentinel error 类型
	}{
		{
			name:         "TC-A3-01-P1-企业存在有数据",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// FindByID
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(validID, "测试企业", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)

				// countActiveUsers — 跨 Schema 查询活跃用户
				activeRows := sqlmock.NewRows([]string{"count"}).AddRow(5)
				schemaPat := regexp.QuoteMeta("tenant_" + validID)
				mock.ExpectQuery("COUNT\\(DISTINCT user_account\\) FROM .*" + schemaPat + ".*login_attempt").
					WillReturnRows(activeRows)

				// countDataRows — 跨 Schema 查询数据行数
				dataRowsCount := sqlmock.NewRows([]string{"count"}).AddRow(1500)
				mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\)").
					WithArgs("tenant_" + validID).
					WillReturnRows(dataRowsCount)
			},
			wantName:    "测试企业",
			wantErr:     false,
			wantErrType: nil,
		},
		{
			name:         "TC-A3-02-P1-expiredAt非空",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				expiredAt := now.Add(365 * 24 * time.Hour)
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(validID, "到期企业", "TAX010", "Finance", "active", nil, now, &expiredAt)
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)

				schemaPat := regexp.QuoteMeta("tenant_" + validID)
				mock.ExpectQuery("COUNT\\(DISTINCT user_account\\) FROM .*" + schemaPat + ".*login_attempt").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
				mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\)").
					WithArgs("tenant_" + validID).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(500))
			},
			wantName:    "到期企业",
			wantErr:     false,
			wantErrType: nil,
		},
		{
			name:         "TC-A3-03-P1-expiredAt为空",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(validID, "无到期企业", "TAX020", "Education", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)

				schemaPat := regexp.QuoteMeta("tenant_" + validID)
				mock.ExpectQuery("COUNT\\(DISTINCT user_account\\) FROM .*" + schemaPat + ".*login_attempt").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectQuery("COALESCE\\(SUM\\(TABLE_ROWS\\)").
					WithArgs("tenant_" + validID).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			},
			wantName:    "无到期企业",
			wantErr:     false,
			wantErrType: nil,
		},
		{
			name:         "TC-A3-04-P2-enterpriseID格式无效(特殊字符)",
			enterpriseID: "invalid!!",
			mockSetup:    func(mock sqlmock.Sqlmock) {},
			wantName:     "",
			wantErr:      true,
			wantErrType:  ErrEnterpriseNotFound,
		},
		{
			name:         "TC-A3-05-P2-enterpriseID格式无效(31位)",
			enterpriseID: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d", // 31 chars
			mockSetup:    func(mock sqlmock.Sqlmock) {},
			wantName:     "",
			wantErr:      true,
			wantErrType:  ErrEnterpriseNotFound,
		},
		{
			name:         "TC-A3-06-P2-enterpriseID格式无效(33位)",
			enterpriseID: "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6ff", // 33 chars
			mockSetup:    func(mock sqlmock.Sqlmock) {},
			wantName:     "",
			wantErr:      true,
			wantErrType:  ErrEnterpriseNotFound,
		},
		{
			name:         "TC-A3-07-P3-企业不存在",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				rows := sqlmock.NewRows(enterpriseColumnsForService())
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantName:    "",
			wantErr:     true,
			wantErrType: ErrEnterpriseNotFound,
		},
		{
			name:         "TC-A3-08-P4-FindByID数据库错误",
			enterpriseID: validID,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("enterprise_id").
					WithArgs(validID, sqlmock.AnyArg()).
					WillReturnError(errors.New("database connection lost"))
			},
			wantName:    "",
			wantErr:     true,
			wantErrType: nil, // 不是 sentinel error，是包装后的 DB 错误
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			tt.mockSetup(mock)

			resp, err := svc.GetEnterpriseDetail(t.Context(), tt.enterpriseID)
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, tt.wantName, resp.Name)
				assert.Equal(t, tt.enterpriseID, resp.EnterpriseID)
				assert.Equal(t, "active", resp.Status)
				// 验证 ExpiredAt 为空时响应中不含该字段
				if tt.name == "TC-A3-03-P1-expiredAt为空" {
					assert.Empty(t, resp.ExpiredAt)
				}
				// 验证 ExpiredAt 非空时响应包含该字段
				if tt.name == "TC-A3-02-P1-expiredAt非空" {
					assert.NotEmpty(t, resp.ExpiredAt)
				}
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestUpdateEnterpriseStatus — 更新企业状态
// =============================================================================
//
// 测试用例表（详见设计文档）

func TestUpdateEnterpriseStatus(t *testing.T) {
	now := fixedServiceTime()
	validID := validEnterpriseID()

	tests := []struct {
		name            string
		enterpriseID    string
		req             UpdateStatusRequest
		currentStatus   string // mock FindByID 返回的企业当前状态
		mockSetup       func(mock sqlmock.Sqlmock, eid string)
		wantErr         bool
		wantSentinelErr error // 期望特定 sentinel error
	}{
		{
			name:          "TC-A4-01-P1-active转suspended",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "suspended", Reason: "违规操作"},
			currentStatus: "active",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				// FindByID
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "测试企业", "TAX001", "IT", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)

				// Transaction: Begin
				mock.ExpectBegin()

				// UpdateStatusAtomic: UPDATE enterprise SET status=? WHERE enterprise_id=? AND status=?
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
					WithArgs("suspended", eid, "active").
					WillReturnResult(sqlmock.NewResult(0, 1))

				// logRepo.Create: INSERT INTO platform_operation_log
				mock.ExpectExec("INSERT INTO .*platform_operation_log").
					WithArgs(
						sqlmock.AnyArg(), // user_id
						sqlmock.AnyArg(), // action
						sqlmock.AnyArg(), // target
						sqlmock.AnyArg(), // detail
						sqlmock.AnyArg(), // ip_address
						sqlmock.AnyArg(), // created_at
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				mock.ExpectCommit()
			},
			wantErr:         false,
			wantSentinelErr: nil,
		},
		{
			name:          "TC-A4-02-P1-suspended转active",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "active", Reason: "恢复使用"},
			currentStatus: "suspended",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "暂停企业", "TAX010", "IT", "suspended", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)

				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
					WithArgs("active", eid, "suspended").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO .*platform_operation_log").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr:         false,
			wantSentinelErr: nil,
		},
		{
			name:          "TC-A4-03-P1-active转archived",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "archived", Reason: "合同到期"},
			currentStatus: "active",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "归档企业", "TAX020", "Finance", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)

				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
					WithArgs("archived", eid, "active").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO .*platform_operation_log").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr:         false,
			wantSentinelErr: nil,
		},
		{
			name:          "TC-A4-04-P1-suspended转archived",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "archived", Reason: "永久停用"},
			currentStatus: "suspended",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "停用归档", "TAX040", "IT", "suspended", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)

				mock.ExpectBegin()
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
					WithArgs("archived", eid, "suspended").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("INSERT INTO .*platform_operation_log").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectCommit()
			},
			wantErr:         false,
			wantSentinelErr: nil,
		},
		{
			name:          "TC-A4-05-P5-同状态幂等",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "active", Reason: "重复操作"},
			currentStatus: "active",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "活跃企业", "TAX050", "IT", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)
				// 幂等路径：相同状态直接返回 nil，不进事务
			},
			wantErr:         false,
			wantSentinelErr: nil,
		},
		{
			name:          "TC-A4-06-P6-archived不可变更为active",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "active", Reason: "尝试恢复"},
			currentStatus: "archived",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "已归档企业", "TAX060", "IT", "archived", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantErr:         true,
			wantSentinelErr: ErrInvalidStatusTransition,
		},
		{
			name:          "TC-A4-07-P6-archived不可变更为suspended",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "suspended", Reason: "尝试暂停"},
			currentStatus: "archived",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "已归档企业", "TAX070", "IT", "archived", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantErr:         true,
			wantSentinelErr: ErrInvalidStatusTransition,
		},
		{
			name:            "TC-A4-09-P2-enterpriseID格式无效",
			enterpriseID:    "invalid!!",
			req:             UpdateStatusRequest{Status: "active"},
			currentStatus:   "",
			mockSetup:       func(mock sqlmock.Sqlmock, eid string) {},
			wantErr:         true,
			wantSentinelErr: ErrEnterpriseNotFound,
		},
		{
			name:            "TC-A4-10-P3-无效目标状态",
			enterpriseID:    validID,
			req:             UpdateStatusRequest{Status: "deleted", Reason: "非法状态"},
			currentStatus:   "",
			mockSetup:       func(mock sqlmock.Sqlmock, eid string) {},
			wantErr:         true,
			wantSentinelErr: ErrInvalidStatusTransition,
		},
		{
			name:          "TC-A4-11-P4-企业不存在",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "suspended"},
			currentStatus: "",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService())
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)
			},
			wantErr:         true,
			wantSentinelErr: ErrEnterpriseNotFound,
		},
		{
			name:          "TC-A4-12-P7-并发冲突RowsAffected=0",
			enterpriseID:  validID,
			req:           UpdateStatusRequest{Status: "suspended", Reason: "并发修改"},
			currentStatus: "active",
			mockSetup: func(mock sqlmock.Sqlmock, eid string) {
				rows := sqlmock.NewRows(enterpriseColumnsForService()).
					AddRow(eid, "并发企业", "TAX080", "IT", "active", nil, now, nil)
				mock.ExpectQuery("enterprise_id").
					WithArgs(eid, sqlmock.AnyArg()).
					WillReturnRows(rows)

				mock.ExpectBegin()
				// UpdateStatusAtomic 返回 rowsAffected=0（前置条件不满足）
				mock.ExpectExec("UPDATE .*enterprise.*SET.*status").
					WithArgs("suspended", eid, "active").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectRollback()
			},
			wantErr:         true,
			wantSentinelErr: ErrInvalidStatusTransition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			// 设置 enterpriseID
			tt.mockSetup(mock, tt.enterpriseID)

			err := svc.UpdateEnterpriseStatus(t.Context(), tt.enterpriseID, tt.req, "operator-001", "127.0.0.1")
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				if tt.wantSentinelErr != nil {
					assert.True(t, errors.Is(err, tt.wantSentinelErr),
						"错误应为 %v 类型，实际: %v", tt.wantSentinelErr, err)
				}
			} else {
				assert.NoError(t, err)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestGetPlatformMonitor — 平台监控指标
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称              | 路径        | mock 数据                    | 预期结果                      |
// |---------|------------------|------------|-----------------------------|----------------------------|
// | TC-A5-01 | P1-多个企业       | P1 主路径    | 3企业,2活跃,10用户            | Total=3, Active=2, Users=10 |
// | TC-A5-02 | P1-0个企业         | 边界值       | 0企业                        | Total=0, Active=0, Users=0  |
// | TC-A5-03 | P1-1个企业         | 边界值       | 1企业,1活跃                  | Total=1, Active=1           |
// | TC-A5-04 | P2-企业统计查询失败 | P2 异常分支  | DB错误                      | error                       |

func TestGetPlatformMonitor(t *testing.T) {
	tests := []struct {
		name           string
		mockSetup      func(mock sqlmock.Sqlmock)
		wantTotalEnt   int64
		wantActiveEnt  int64
		wantTotalUsers int64
		wantErr        bool
	}{
		{
			name: "TC-A5-01-P1-多个企业",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 企业统计：3 企业，2 活跃
				statRows := sqlmock.NewRows([]string{"total", "active"}).AddRow(3, 2)
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnRows(statRows)

				// sumAllTenantUsers: 先查所有 enterprise_id
				eidRows := sqlmock.NewRows([]string{"enterprise_id"}).
					AddRow("eid001").AddRow("eid002").AddRow("eid003")
				// GORM Find into []string: SELECT enterprise_id FROM `yiyanzhiyun`.`enterprise`
				mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
					WillReturnRows(eidRows)

				// UNION ALL 查询: SELECT COALESCE(SUM(cnt), 0) FROM (SELECT COUNT(*) as cnt FROM `tenant_eid001`.user UNION ALL ...) t
				mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))
			},
			wantTotalEnt:   3,
			wantActiveEnt:  2,
			wantTotalUsers: 10,
			wantErr:        false,
		},
		{
			name: "TC-A5-02-P1-0个企业",
			mockSetup: func(mock sqlmock.Sqlmock) {
				statRows := sqlmock.NewRows([]string{"total", "active"}).AddRow(0, 0)
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnRows(statRows)

				// 空企业列表
				eidRows := sqlmock.NewRows([]string{"enterprise_id"})
				mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
					WillReturnRows(eidRows)
				// sumAllTenantUsers 发现空列表直接返回 0，不执行 UNION ALL
			},
			wantTotalEnt:   0,
			wantActiveEnt:  0,
			wantTotalUsers: 0,
			wantErr:        false,
		},
		{
			name: "TC-A5-03-P1-1个企业",
			mockSetup: func(mock sqlmock.Sqlmock) {
				statRows := sqlmock.NewRows([]string{"total", "active"}).AddRow(1, 1)
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnRows(statRows)

				eidRows := sqlmock.NewRows([]string{"enterprise_id"}).AddRow("eid001")
				mock.ExpectQuery("SELECT .enterprise_id. FROM.*enterprise").
					WillReturnRows(eidRows)

				mock.ExpectQuery("COALESCE\\(SUM\\(cnt\\)").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
			},
			wantTotalEnt:   1,
			wantActiveEnt:  1,
			wantTotalUsers: 5,
			wantErr:        false,
		},
		{
			name: "TC-A5-04-P2-企业统计查询失败",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("COUNT\\(\\*\\) as total.*COALESCE.*status.*FROM yiyanzhiyun.enterprise").
					WillReturnError(errors.New("database connection lost"))
			},
			wantTotalEnt:   0,
			wantActiveEnt:  0,
			wantTotalUsers: 0,
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			tt.mockSetup(mock)

			resp, err := svc.GetPlatformMonitor(t.Context())
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, tt.wantTotalEnt, resp.TotalEnterprises)
				assert.Equal(t, tt.wantActiveEnt, resp.ActiveEnterprises)
				assert.Equal(t, tt.wantTotalUsers, resp.TotalUsers)
				// 暂未实现的字段
				assert.Equal(t, int64(0), resp.APICallsToday)
				assert.Equal(t, int64(0), resp.AvgResponseMs)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestUpdatePlatformConfig — 更新平台配置
// =============================================================================
//
// 测试用例表：
//
// | 编号    | 名称                     | 路径        | logLevel     | 预期结果              |
// |---------|-------------------------|------------|-------------|---------------------|
// | TC-A6-01 | P1-设置debug级别          | P1 主路径    | "debug"     | LogLevel="debug"    |
// | TC-A6-02 | P1-设置info级别           | P1           | "info"      | LogLevel="info"     |
// | TC-A6-03 | P1-设置warn级别           | P1           | "warn"      | LogLevel="warn"     |
// | TC-A6-04 | P1-设置error级别          | P1           | "error"     | LogLevel="error"    |
// | TC-A6-05 | P2-无效级别               | P2 异常分支  | "fatal"     | ErrInvalidLogLevel  |
// | TC-A6-06 | P3-空请求体(不更新)       | P3 分支      | ""          | LogLevel="info"     |
// | TC-A6-07 | P4-GetAll返回空列表       | 边界值       | "info"      | LogLevel="info"     |
// | TC-A6-08 | P5-Upsert失败             | P5 异常路径  | "debug"     | error               |
// | TC-A6-09 | P6-GetAll失败             | P6 异常路径  | "info"      | error               |

func TestUpdatePlatformConfig(t *testing.T) {
	now := fixedServiceTime()

	tests := []struct {
		name         string
		logLevel     string
		mockSetup    func(mock sqlmock.Sqlmock)
		wantLogLevel string
		wantErr      bool
		wantSentinel error
	}{
		{
			name:     "TC-A6-01-P1-设置debug级别",
			logLevel: "debug",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// Upsert
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "debug").
					WillReturnResult(sqlmock.NewResult(1, 1))

				// GetAll
				cfgDesc := "日志级别"
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService()).
					AddRow("log_level", "debug", &cfgDesc, now)
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "debug",
			wantErr:      false,
		},
		{
			name:     "TC-A6-02-P1-设置info级别",
			logLevel: "info",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "info").
					WillReturnResult(sqlmock.NewResult(0, 2))
				cfgDesc := "日志级别"
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService()).
					AddRow("log_level", "info", &cfgDesc, now)
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "info",
			wantErr:      false,
		},
		{
			name:     "TC-A6-03-P1-设置warn级别",
			logLevel: "warn",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "warn").
					WillReturnResult(sqlmock.NewResult(1, 1))
				cfgDesc := "日志级别"
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService()).
					AddRow("log_level", "warn", &cfgDesc, now)
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "warn",
			wantErr:      false,
		},
		{
			name:     "TC-A6-04-P1-设置error级别",
			logLevel: "error",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "error").
					WillReturnResult(sqlmock.NewResult(0, 2))
				cfgDesc := "日志级别"
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService()).
					AddRow("log_level", "error", &cfgDesc, now)
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "error",
			wantErr:      false,
		},
		{
			name:     "TC-A6-05-P2-无效级别",
			logLevel: "fatal",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 不进行任何 DB 操作，直接返回错误
			},
			wantLogLevel: "",
			wantErr:      true,
			wantSentinel: ErrInvalidLogLevel,
		},
		{
			name:     "TC-A6-06-P3-空请求体(不更新)",
			logLevel: "",
			mockSetup: func(mock sqlmock.Sqlmock) {
				// 不调用 Upsert，直接 GetAll
				// 数据库中没有 log_level，返回空列表
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService())
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "info", // 默认值
			wantErr:      false,
		},
		{
			name:     "TC-A6-07-P4-GetAll返回空列表(但有Upsert)",
			logLevel: "info",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "info").
					WillReturnResult(sqlmock.NewResult(1, 1))
				// GetAll 返回空 — findConfigValue 找不到，返回传入的值
				cfgRows := sqlmock.NewRows(platformConfigColumnsForService())
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnRows(cfgRows)
			},
			wantLogLevel: "info", // 从请求的 logLevel 返回
			wantErr:      false,
		},
		{
			name:     "TC-A6-08-P5-Upsert失败",
			logLevel: "debug",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "debug").
					WillReturnError(errors.New("database connection lost"))
			},
			wantLogLevel: "",
			wantErr:      true,
			wantSentinel: nil, // 普通错误
		},
		{
			name:     "TC-A6-09-P6-GetAll失败",
			logLevel: "info",
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("INSERT INTO .*platform_config.*ON DUPLICATE KEY UPDATE").
					WithArgs("log_level", "info").
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectQuery("SELECT \\* FROM .*platform_config").
					WillReturnError(errors.New("read timeout"))
			},
			wantLogLevel: "",
			wantErr:      true,
			wantSentinel: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			tt.mockSetup(mock)

			resp, err := svc.UpdatePlatformConfig(t.Context(), PlatformConfigRequest{LogLevel: tt.logLevel})
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
				if tt.wantSentinel != nil {
					assert.True(t, errors.Is(err, tt.wantSentinel),
						"错误应为 %v 类型，实际: %v", tt.wantSentinel, err)
				}
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, tt.wantLogLevel, resp.LogLevel)
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestOnboardEnterprise — 企业入驻
// =============================================================================
//
// 测试策略说明：
// - TC-A1-01 完整成功路径涉及 ~10+ 条 SQL，使用 sqlmock 覆盖
// - 异常路径（DDL 失败、查询失败、事务内各步失败）均可通过 sqlmock 覆盖
// - bcrypt.GenerateFromPassword 内部失败极罕见，不做 mock 测试
//
// 测试用例表：
//
// | 编号    | 名称                           | 路径 | mock 失败点                         | 预期错误                  |
// |---------|-------------------------------|------|-----------------------------------|-------------------------|
// | TC-A1-01 | P1-完整成功                     | P1   | 无                                 | OnboardResponse         |
// | TC-A1-02 | P3-CREATE DATABASE失败          | P3   | Exec "CREATE DATABASE" 失败        | ErrSchemaCreationFailed |
// | TC-A1-03 | P4-information_schema查询失败    | P4   | Raw "SELECT TABLE_NAME" 失败       | error + DROP DATABASE   |
// | TC-A1-04 | P5-表克隆失败                    | P5   | Exec "CREATE TABLE LIKE" 失败      | error + DROP DATABASE   |
// | TC-A1-05 | P6-ExistsByTaxID查询失败         | P6   | ExistsByTaxID 返回 DB 错误         | error + 回滚 + DROP     |
// | TC-A1-06 | P7-tax_id已存在                 | P7   | ExistsByTaxID 返回 true            | ErrTaxIDDuplicate       |
// | TC-A1-07 | P8-Create企业MySQL 1062重复     | P8   | Create 返回 1062 error            | ErrTaxIDDuplicate       |
// | TC-A1-08 | P9-Create企业其他DB错误          | P9   | Create 返回非 1062 error          | error + 回滚 + DROP     |
// | TC-A1-09 | P10-复制角色失败                 | P10  | Exec "role SELECT" 失败            | error + 回滚 + DROP     |
// | TC-A1-10 | P11-复制Casbin策略失败           | P11  | Exec "casbin_rule SELECT" 失败     | error + 回滚 + DROP     |
// | TC-A1-11 | P13-创建管理员失败               | P13  | Exec "user" INSERT 失败            | error + 回滚 + DROP     |
// | TC-A1-12 | P14-操作日志写入失败             | P14  | Create log 失败                    | error + 回滚 + DROP     |

func TestOnboardEnterprise(t *testing.T) {
	req := OnboardRequest{
		Name:     "测试企业",
		TaxID:    "TAX001",
		Industry: "信息技术",
	}

	tests := []struct {
		name         string
		req          OnboardRequest
		mockSetup    func(mock sqlmock.Sqlmock)
		wantErr      bool
		wantSentinel error
	}{
		{
			name: "TC-A1-01-P1-完整成功",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// Step 1: CREATE DATABASE
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// Step 2: SELECT TABLE_NAME FROM information_schema
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("casbin_rule").
						AddRow("user"))

				// Step 3: CREATE TABLE LIKE for each table
				// schemaName = tenant_<enterpriseID>, enterpriseID is UUID-generated
				mock.ExpectExec("CREATE TABLE.*role.*LIKE.*tenant_template.*role").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE.*tenant_template.*casbin_rule").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*user.*LIKE.*tenant_template.*user").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// Step 4: BEGIN TRANSACTION
				mock.ExpectBegin()

				// C1: ExistsByTaxID — SELECT count(*) FROM enterprise WHERE tax_id = ?
				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

				// C2: Create enterprise — INSERT INTO enterprise
				mock.ExpectExec("INSERT INTO.*enterprise").
					WithArgs(
						sqlmock.AnyArg(), // enterprise_id (UUID)
						"测试企业",
						"TAX001",
						"信息技术",
						"active",
						sqlmock.AnyArg(), // hosted_consultant_id (nil)
						sqlmock.AnyArg(), // created_at
						sqlmock.AnyArg(), // expired_at (nil)
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				// C3: Copy roles — INSERT INTO tenant_xxx.role SELECT * FROM tenant_template.role
				mock.ExpectExec("INSERT INTO.*role SELECT \\* FROM tenant_template.role").
					WillReturnResult(sqlmock.NewResult(0, 3))

				// C4: Copy Casbin policies — INSERT INTO tenant_xxx.casbin_rule SELECT * FROM tenant_template.casbin_rule
				mock.ExpectExec("INSERT INTO.*casbin_rule SELECT \\* FROM tenant_template.casbin_rule").
					WillReturnResult(sqlmock.NewResult(0, 5))

				// C5: Create admin user — INSERT INTO tenant_xxx.user (account, password_hash, name, enterprise_id, role_id, is_first_login, is_disabled) VALUES (?, ?, ?, ?, 5, 1, 0)
				mock.ExpectExec("INSERT INTO.*user.*account.*password_hash.*name.*enterprise_id.*role_id").
					WithArgs(
						"admin",
						sqlmock.AnyArg(), // bcrypt hash
						"系统管理员",
						sqlmock.AnyArg(), // enterprise_id
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				// C6: Write operation log — INSERT INTO platform_operation_log
				mock.ExpectExec("INSERT INTO.*platform_operation_log").
					WithArgs(
						sqlmock.AnyArg(), // user_id
						sqlmock.AnyArg(), // action
						sqlmock.AnyArg(), // target
						sqlmock.AnyArg(), // detail
						sqlmock.AnyArg(), // ip_address
						sqlmock.AnyArg(), // created_at
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				// COMMIT
				mock.ExpectCommit()
			},
			wantErr:      false,
			wantSentinel: nil,
		},
		{
			name: "TC-A1-02-P3-CREATE DATABASE失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnError(errors.New("access denied"))
				// 失败后不会执行后续操作
			},
			wantErr:      true,
			wantSentinel: ErrSchemaCreationFailed,
		},
		{
			name: "TC-A1-03-P4-information_schema查询失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// CREATE DATABASE 成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// information_schema 查询失败
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnError(errors.New("information_schema unavailable"))

				// 补偿清理：DROP DATABASE
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: nil, // 包装后的错误
		},
		{
			name: "TC-A1-04-P5-表克隆失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// CREATE DATABASE 成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// information_schema 查询成功
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("casbin_rule"))

				// 第一个表克隆成功
				mock.ExpectExec("CREATE TABLE.*role.*LIKE.*tenant_template.*role").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 第二个表克隆失败
				mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE.*tenant_template.*casbin_rule").
					WillReturnError(errors.New("table clone error"))

				// 补偿清理：DROP DATABASE
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: nil,
		},
		{
			name: "TC-A1-06-P7-tax_id已存在",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// DDL 步骤全部成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("user"))
				mock.ExpectExec("CREATE TABLE.*role.*LIKE.*tenant_template.*role").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*user.*LIKE.*tenant_template.*user").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 事务开始
				mock.ExpectBegin()

				// ExistsByTaxID 返回 true
				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

				// 事务回滚
				mock.ExpectRollback()

				// 补偿清理：DROP DATABASE
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: ErrTaxIDDuplicate,
		},
		{
			name: "TC-A1-07-P8-Create企业MySQL1062重复",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// DDL 步骤全部成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).AddRow("role"))
				mock.ExpectExec("CREATE TABLE.*role.*LIKE.*tenant_template.*role").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 事务开始
				mock.ExpectBegin()

				// ExistsByTaxID 返回 false（未命中）
				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

				// Create enterprise 返回 MySQL 1062 错误
				// 使用真实的 go-sql-driver/mysql.MySQLError 以便 errors.As 能正确匹配
				mock.ExpectExec("INSERT INTO.*enterprise").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(&mysqldriver.MySQLError{Number: 1062, Message: "Duplicate entry 'TAX001' for key 'tax_id'"})

				mock.ExpectRollback()
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: ErrTaxIDDuplicate,
		},
		{
			name: "TC-A1-10-P11-复制Casbin策略失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// DDL 步骤全部成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("casbin_rule").
						AddRow("user"))
				mock.ExpectExec("CREATE TABLE.*role.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*user.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 事务开始
				mock.ExpectBegin()

				// ExistsByTaxID 成功
				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

				// Create enterprise 成功
				mock.ExpectExec("INSERT INTO.*enterprise").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				// Copy roles 成功
				mock.ExpectExec("INSERT INTO.*role SELECT").
					WillReturnResult(sqlmock.NewResult(0, 3))

				// Copy Casbin policies 失败
				mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").
					WillReturnError(errors.New("casbin table error"))

				mock.ExpectRollback()
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: nil,
		},
		{
			name: "TC-A1-11-P13-创建管理员失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// DDL 步骤全部成功
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("casbin_rule").
						AddRow("user"))
				mock.ExpectExec("CREATE TABLE.*role.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*user.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 事务开始
				mock.ExpectBegin()

				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectExec("INSERT INTO.*enterprise").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectExec("INSERT INTO.*role SELECT").
					WillReturnResult(sqlmock.NewResult(0, 3))
				mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").
					WillReturnResult(sqlmock.NewResult(0, 5))

				// Create admin user 失败
				mock.ExpectExec("INSERT INTO.*user.*account.*password_hash").
					WithArgs(
						"admin",
						sqlmock.AnyArg(),
						"系统管理员",
						sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("user table error"))

				mock.ExpectRollback()
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: nil,
		},
		{
			name: "TC-A1-12-P14-操作日志写入失败",
			req:  req,
			mockSetup: func(mock sqlmock.Sqlmock) {
				// DDL 步骤全部成功（包含所有模板表）
				mock.ExpectExec("CREATE DATABASE IF NOT EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").
					WillReturnRows(sqlmock.NewRows([]string{"TABLE_NAME"}).
						AddRow("role").
						AddRow("casbin_rule").
						AddRow("user"))
				mock.ExpectExec("CREATE TABLE.*role.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*casbin_rule.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec("CREATE TABLE.*user.*LIKE").
					WillReturnResult(sqlmock.NewResult(0, 0))

				// 事务开始
				mock.ExpectBegin()

				mock.ExpectQuery("count\\(\\*\\) FROM.*enterprise.*tax_id").
					WithArgs("TAX001").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				mock.ExpectExec("INSERT INTO.*enterprise").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))
				mock.ExpectExec("INSERT INTO.*role SELECT").
					WillReturnResult(sqlmock.NewResult(0, 3))
				mock.ExpectExec("INSERT INTO.*casbin_rule SELECT").
					WillReturnResult(sqlmock.NewResult(0, 5))
				mock.ExpectExec("INSERT INTO.*user.*account.*password_hash").
					WithArgs(
						"admin",
						sqlmock.AnyArg(),
						"系统管理员",
						sqlmock.AnyArg(),
					).
					WillReturnResult(sqlmock.NewResult(1, 1))

				// 操作日志写入失败（最后一步）
				mock.ExpectExec("INSERT INTO.*platform_operation_log").
					WithArgs(
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
						sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(),
					).
					WillReturnError(errors.New("log write error"))

				mock.ExpectRollback()
				mock.ExpectExec("DROP DATABASE IF EXISTS").
					WillReturnResult(sqlmock.NewResult(0, 0))
			},
			wantErr:      true,
			wantSentinel: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, mock, cleanup := newMockPlatformService(t)
			defer cleanup()

			tt.mockSetup(mock)

			resp, err := svc.OnboardEnterprise(t.Context(), tt.req, "operator-001", "127.0.0.1")
			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
				if tt.wantSentinel != nil {
					assert.True(t, errors.Is(err, tt.wantSentinel),
						"错误应为 %v 类型，实际: %v", tt.wantSentinel, err)
				}
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.NotEmpty(t, resp.EnterpriseID, "应返回企业 ID")
				assert.Equal(t, "admin", resp.AdminAccount, "管理员账号应为 admin")
				assert.Len(t, resp.AdminPassword, 16, "管理员密码应为 16 位")
				// 验证 enterpriseID 格式（32 位 hex）
				assert.Regexp(t, `^[a-f0-9]{32}$`, resp.EnterpriseID, "企业 ID 格式应为 32 位 hex")
			}
			assert.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

// =============================================================================
// TestHelperFunctions — 私有辅助函数单元测试
// =============================================================================

func TestIsValidEnterpriseStatus(t *testing.T) {
	tests := []struct {
		name   string
		status string
		want   bool
	}{
		{"合法-active", "active", true},
		{"合法-suspended", "suspended", true},
		{"合法-archived", "archived", true},
		{"非法-空字符串", "", false},
		{"非法-deleted", "deleted", false},
		{"非法-随机值", "invalid", false},
		{"非法-大写ACTIVE", "ACTIVE", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidEnterpriseStatus(tt.status))
		})
	}
}

func TestIsValidStatusTransition(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		// 合法转换
		{"active→suspended", "active", "suspended", true},
		{"active→archived", "active", "archived", true},
		{"suspended→active", "suspended", "active", true},
		{"suspended→archived", "suspended", "archived", true},
		// 幂等（同状态）— 注意：archived→archived 在代码中先命中 from=="archived" 返回 false
		{"active→active", "active", "active", true},
		{"suspended→suspended", "suspended", "suspended", true},
		{"archived→archived(终态不可变)", "archived", "archived", false},
		// 非法转换
		{"archived→active(终态不可变)", "archived", "active", false},
		{"archived→suspended(终态不可变)", "archived", "suspended", false},
		{"suspended→invalid随机", "suspended", "deleted", false},
		{"active→invalid随机", "active", "closed", false},
		// 无效 from 状态
		{"invalid→active", "unknown", "active", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidStatusTransition(tt.from, tt.to))
		})
	}
}

func TestIsValidLogLevel(t *testing.T) {
	tests := []struct {
		name  string
		level string
		want  bool
	}{
		{"合法-debug", "debug", true},
		{"合法-info", "info", true},
		{"合法-warn", "warn", true},
		{"合法-error", "error", true},
		{"非法-fatal", "fatal", false},
		{"非法-空字符串", "", false},
		{"非法-大写DEBUG", "DEBUG", false},
		{"非法-panic", "panic", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidLogLevel(tt.level))
		})
	}
}

func TestFindConfigValue(t *testing.T) {
	cfg1 := model.PlatformConfig{ConfigKey: "log_level", ConfigValue: "debug"}
	cfg2 := model.PlatformConfig{ConfigKey: "system_name", ConfigValue: "test"}

	tests := []struct {
		name    string
		configs []model.PlatformConfig
		key     string
		want    string
	}{
		{"找到-log_level", []model.PlatformConfig{cfg1, cfg2}, "log_level", "debug"},
		{"找到-system_name", []model.PlatformConfig{cfg1, cfg2}, "system_name", "test"},
		{"未找到", []model.PlatformConfig{cfg1, cfg2}, "not_exist", ""},
		{"空列表", []model.PlatformConfig{}, "log_level", ""},
		{"单元素列表", []model.PlatformConfig{cfg1}, "log_level", "debug"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, findConfigValue(tt.configs, tt.key))
		})
	}
}

func TestGeneratePassword(t *testing.T) {
	// 边界值：长度 8/16/32
	tests := []struct {
		name   string
		length int
	}{
		{"长度8", 8},
		{"长度16(默认)", 16},
		{"长度32", 32},
		{"长度1(边界)", 1},
		{"长度0(边界)", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pwd, err := generatePassword(tt.length)
			assert.NoError(t, err)
			assert.Len(t, pwd, tt.length, "密码长度应匹配")
			if tt.length > 0 {
				// 验证只包含字母数字
				for _, c := range pwd {
					assert.True(t,
						(c >= 'a' && c <= 'z') ||
							(c >= 'A' && c <= 'Z') ||
							(c >= '0' && c <= '9'),
						"密码只能包含字母数字，实际字符: %c", c)
				}
			}
		})
	}
}

func TestEnterpriseIDRegex(t *testing.T) {
	tests := []struct {
		name string
		id   string
		want bool
	}{
		{"32位hex小写", "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6", true},
		{"32位hex全0", "00000000000000000000000000000000", true},
		{"32位hex全f", "ffffffffffffffffffffffffffffffff", true},
		{"31位hex(边界-1)", "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d", false},
		{"33位hex(边界+1)", "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6ff", false},
		{"含大写G", "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5dG", false},
		{"含横线", "a1b2c3d4-e5f6-a7b8-c9d0-e1f2a3b4c5d6", false},
		{"空字符串", "", false},
		{"含特殊字符", "a1b2c3d4e5f6!7b8c9d0e1f2a3b4c5d6", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, enterpriseIDRegex.MatchString(tt.id))
		})
	}
}

// =============================================================================
// TestIsMySQLDuplicateError — MySQL 错误检测
// =============================================================================

func TestIsMySQLDuplicateError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"1062错误", &mysqldriver.MySQLError{Number: 1062, Message: "Duplicate entry"}, true},
		{"非1062错误(1146)", &mysqldriver.MySQLError{Number: 1146, Message: "Table doesn't exist"}, false},
		{"非MySQL错误", errors.New("some error"), false},
		{"nil错误", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isMySQLDuplicateError(tt.err))
		})
	}
}

// TestIsMySQLTableNotExistError 验证表/Schema不存在错误的检测
func TestIsMySQLTableNotExistError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"1146-Table不存在", &mysqldriver.MySQLError{Number: 1146, Message: "Table doesn't exist"}, true},
		{"1049-Schema不存在", &mysqldriver.MySQLError{Number: 1049, Message: "Unknown database"}, true},
		{"1062-重复键", &mysqldriver.MySQLError{Number: 1062, Message: "Duplicate entry"}, false},
		{"非MySQL错误", errors.New("some error"), false},
		{"nil错误", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isMySQLTableNotExistError(tt.err))
		})
	}
}
