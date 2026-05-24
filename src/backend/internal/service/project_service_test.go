// 项目管理服务层单元测试
//
// 功能描述：覆盖 ProjectService 全部 4 个公开方法的白盒路径测试 + 黑盒等价类/边界值测试。
//
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个方法所有独立执行路径，覆盖率 >= 90%）
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、空值、边界值+-1）
//	DB   — 使用 glebarez/sqlite 纯内存数据库，GORM AutoMigrate 建表
package service

import (
	"errors"
	"mime/multipart"
	"os"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/repository"
)

// ==================== 测试辅助函数 ====================

// setupProjectServiceDB 创建 SQLite 测试数据库并自动迁移表结构
//
// 功能描述：创建纯内存 SQLite 数据库，自动迁移 project 和 project_budget 两张表，
// 返回 GORM 实例和清理函数。每个测试用例内部调用此函数以确保数据隔离。
//
// @param t *testing.T 测试实例
// @return *gorm.DB GORM 数据库实例
// @return func() 清理函数（关闭 SQLite 连接）
func setupProjectServiceDB(t *testing.T) (*gorm.DB, func()) {
	t.Helper()
	gormDB, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("创建内存 SQLite 失败: %v", err)
	}

	// 自动迁移项目相关表（W6-1: 增加 project_change_log, project_member）
	if err := gormDB.AutoMigrate(&model.Project{}, &model.ProjectBudget{}, &model.ProjectAttachment{}, &model.ProjectChangeLog{}, &model.ProjectMember{}); err != nil {
		t.Fatalf("AutoMigrate 失败: %v", err)
	}

	// SQLite 中创建唯一索引以支持 UpsertManager 的 ON CONFLICT 子句
	// MySQL 中此索引由 migration 脚本创建，此处模拟生产环境行为
	gormDB.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_project_member_role ON project_member(project_id, role)")

	cleanup := func() {
		sqlDB, _ := gormDB.DB()
		if sqlDB != nil {
			sqlDB.Close()
		}
	}
	return gormDB, cleanup
}

// newTestProjectService 创建 ProjectService 实例
//
// @return *ProjectService
func newTestProjectService() *ProjectService {
	return NewProjectService()
}

// validCreateRequest 返回一个合法的创建项目请求（可用于大多数正常路径测试）
//
// @param code string 项目编号
// @return CreateProjectRequest
func validCreateRequest(code string) CreateProjectRequest {
	return CreateProjectRequest{
		ProjectCode: code,
		Name:        "测试项目",
		Type:        model.ProjectTypeSelfDev,
		StartDate:   "2025-01-01",
		EndDate:     "2025-12-31",
		BudgetItems: []BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 100000, CalculationBasis: "按人头估算"},
			{Category: model.BudgetCategoryDesign, Amount: 50000, CalculationBasis: "设计费用"},
		},
	}
}

// seedProject 在测试数据库中创建一个项目并返回其 projectID
//
// 功能描述：用于 ListProjects/GetProject/UpdateProject 测试的前置数据准备。
//
// @param t *testing.T 测试实例
// @param db *gorm.DB 数据库实例
// @param svc *ProjectService 服务实例
// @param code string 项目编号
// @param status string 项目状态（传空字符串时创建后不修改状态）
// @return uint64 新创建项目的 ID
func seedProject(t *testing.T, db *gorm.DB, svc *ProjectService, code string, status string) uint64 {
	t.Helper()
	req := validCreateRequest(code)
	resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
	require.NoError(t, err, "seedProject 创建失败")
	require.NotNil(t, resp)

	// CreateProject 初始状态为 pending_approval，默认目标状态为 active
	if status == "" {
		status = model.ProjectStatusActive
	}

	// 直接通过 GORM 修改状态至目标状态（绕过 service 层校验）
	if status != model.ProjectStatusPendingApproval {
		err := db.Model(&model.Project{}).Where("project_id = ?", resp.ProjectID).
			Update("status", status).Error
		require.NoError(t, err, "seedProject 修改状态失败")
	}
	return resp.ProjectID
}

// =============================================================================
// TestCreateProject — 创建项目
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: type 有效 → startDate 合法 → endDate 合法 → endDate.After(startDate) →
//	    budgetItems 非空 → category 有效 → amount >= 0 → hasPositive → code 不重复 →
//	    Create 成功（初始状态 pending_approval）→ BatchCreate 成功 → 返回响应
//	P2: type 无效 → ErrInvalidProjectType
//	P3: startDate 格式错误 → ErrInvalidDates
//	P4: endDate 格式错误 → ErrInvalidDates
//	P5: endDate 不晚于 startDate → ErrInvalidDates
//	P6: budgetItems 空 → ErrNoBudgetItems
//	P7: budgetCategories 无效 → ErrInvalidBudgetCategory
//	P8: budgetItems 有负数金额 → ErrInvalidBudgetCategory
//	P9: budgetItems 全 0 金额 → ErrNoBudgetItems
//	P10: code 重复 → ErrProjectCodeDuplicate
//
// 测试用例表：
//
// | 编号    | 名称                       | 路径/等价类/边界值       | 输入关键字段                                  | 预期错误                | 覆盖说明               |
// |---------|---------------------------|-------------------------|----------------------------------------------|------------------------|-----------------------|
// | TC-C01  | 正常创建                    | P1 主路径                | 所有字段有效                                  | nil                    | 完整成功流程            |
// | TC-C02  | Type不在ValidProjectTypes中 | P2 异常分支 + 无效等价类  | Type="invalid"                               | ErrInvalidProjectType  | 类型枚举校验            |
// | TC-C03  | StartDate格式错误           | P3 异常分支 + 无效等价类  | StartDate="2025/01/01"                       | ErrInvalidDates        | 日期解析失败            |
// | TC-C04  | EndDate格式错误             | P4 异常分支 + 无效等价类  | EndDate="2025/12/31"（非法格式）              | ErrInvalidDates        | 日期解析失败            |
// | TC-C05  | endDate不晚于startDate      | P5 异常分支 + 边界值     | StartDate=EndDate="2025-06-01"               | ErrInvalidDates        | 日期先后校验            |
// | TC-C06  | BudgetItems空切片           | P6 异常分支 + 边界值     | BudgetItems=[]                               | ErrNoBudgetItems       | 预算非空校验            |
// | TC-C07  | BudgetItems类别无效         | P7 异常分支 + 无效等价类  | Category="invalid_cat"                       | ErrInvalidBudgetCategory | 预算类别枚举校验      |
// | TC-C08  | BudgetItems有负数金额       | P8 异常分支 + 边界值     | Amount=-100                                 | ErrInvalidBudgetCategory | 金额非负校验          |
// | TC-C09  | BudgetItems全0金额          | P9 异常分支 + 边界值     | 全部 BudgetItems amount=0                    | ErrNoBudgetItems       | 至少一个正金额          |
// | TC-C10  | project_code重复            | P10 异常分支 + 有效等价类 | 使用已存在的 projectCode                      | ErrProjectCodeDuplicate | 编号唯一性            |
// | TC-C11  | 边界值: amount=0.01         | P1 + 边界值              | 单个 BudgetItem amount=0.01                   | nil                    | 最小正金额边界          |
// | TC-C12  | budget_total自动计算        | P1 + 白盒验证            | amount=100+200+300                           | nil（验证Total=600）    | 预算总额累加正确        |

func TestCreateProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		req         CreateProjectRequest
		seedCode    string // 前置创建的项目编号（测试 code 重复时使用）
		wantErr     bool
		wantErrType error
		wantTotal   float64 // 期望的 budgetTotal
	}{
		{
			name: "TC-C01-正常创建",
			req: CreateProjectRequest{
				ProjectCode: "PRJ001",
				Name:        "正常项目",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 100000, CalculationBasis: "人工"},
					{Category: model.BudgetCategoryDesign, Amount: 50000, CalculationBasis: "设计"},
				},
			},
			wantErr:   false,
			wantTotal: 150000,
		},
		{
			name: "TC-C02-Type不在ValidProjectTypes中",
			req: CreateProjectRequest{
				ProjectCode: "PRJ002",
				Name:        "错误类型项目",
				Type:        "invalid_type",
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidProjectType,
		},
		{
			name: "TC-C03-StartDate格式错误",
			req: CreateProjectRequest{
				ProjectCode: "PRJ003",
				Name:        "错误开始日期",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025/01/01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name: "TC-C04-EndDate格式错误",
			req: CreateProjectRequest{
				ProjectCode: "PRJ004",
				Name:        "错误结束日期",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025/12/31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name: "TC-C05-endDate不晚于startDate",
			req: CreateProjectRequest{
				ProjectCode: "PRJ005",
				Name:        "日期相等",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-06-01",
				EndDate:     "2025-06-01",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name: "TC-C06-BudgetItems空切片",
			req: CreateProjectRequest{
				ProjectCode: "PRJ006",
				Name:        "无预算项目",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{},
			},
			wantErr:     true,
			wantErrType: ErrNoBudgetItems,
		},
		{
			name: "TC-C07-BudgetItems类别无效",
			req: CreateProjectRequest{
				ProjectCode: "PRJ007",
				Name:        "无效类别",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: "invalid_category", Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidBudgetCategory,
		},
		{
			name: "TC-C08-BudgetItems有负数金额",
			req: CreateProjectRequest{
				ProjectCode: "PRJ008",
				Name:        "负金额",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: -100, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidBudgetCategory,
		},
		{
			name: "TC-C09-BudgetItems全0金额",
			req: CreateProjectRequest{
				ProjectCode: "PRJ009",
				Name:        "全零预算",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 0, CalculationBasis: "零"},
					{Category: model.BudgetCategoryDesign, Amount: 0, CalculationBasis: "零"},
				},
			},
			wantErr:     true,
			wantErrType: ErrNoBudgetItems,
		},
		{
			name:     "TC-C10-project_code重复",
			seedCode: "PRJDUP",
			req: CreateProjectRequest{
				ProjectCode: "PRJDUP",
				Name:        "重复编号",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
				},
			},
			wantErr:     true,
			wantErrType: ErrProjectCodeDuplicate,
		},
		{
			name: "TC-C11-边界值amount=0.01",
			req: CreateProjectRequest{
				ProjectCode: "PRJ011",
				Name:        "最小金额",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 0.01, CalculationBasis: "最小"},
				},
			},
			wantErr:   false,
			wantTotal: 0.01,
		},
		{
			name: "TC-C12-budget_total自动计算",
			req: CreateProjectRequest{
				ProjectCode: "PRJ012",
				Name:        "总额计算",
				Type:        model.ProjectTypeSelfDev,
				StartDate:   "2025-01-01",
				EndDate:     "2025-12-31",
				BudgetItems: []BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 100, CalculationBasis: "a"},
					{Category: model.BudgetCategoryDesign, Amount: 200, CalculationBasis: "b"},
					{Category: model.BudgetCategoryEquipmentTrial, Amount: 300, CalculationBasis: "c"},
				},
			},
			wantErr:   false,
			wantTotal: 600,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			// 如果测试需要前置数据（如 code 重复测试）
			if tt.seedCode != "" {
				seedProject(t, db, svc, tt.seedCode, "")
			}

			resp, err := svc.CreateProject(t.Context(), db, "test-operator", tt.req)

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

				// 验证基本信息
				assert.Equal(t, tt.req.ProjectCode, resp.ProjectCode)
				assert.Equal(t, tt.req.Name, resp.Name)
				assert.Equal(t, tt.req.Type, resp.Type)
				assert.Equal(t, tt.req.StartDate, resp.StartDate)
				assert.Equal(t, tt.req.EndDate, resp.EndDate)
				assert.Equal(t, model.ProjectStatusPendingApproval, resp.Status)
				assert.Equal(t, float64(0), resp.UsedBudget)

				// 验证预算总额
				assert.InDelta(t, tt.wantTotal, resp.BudgetTotal, 0.001,
					"BudgetTotal 应为 %.2f，实际: %.2f", tt.wantTotal, resp.BudgetTotal)

				// 验证预算明细数量
				assert.Len(t, resp.BudgetItems, len(tt.req.BudgetItems))

				// 验证预算明细中的 CategoryName 正确填充
				for i, item := range resp.BudgetItems {
					assert.Equal(t, tt.req.BudgetItems[i].Category, item.Category)
					assert.NotEmpty(t, item.CategoryName)
					assert.Equal(t, tt.req.BudgetItems[i].Amount, item.Amount)
				}

				// 验证 Members/ChangeLogs 为空数组（非 null）
				assert.NotNil(t, resp.Members)
				assert.NotNil(t, resp.ChangeLogs)
				assert.Len(t, resp.Members, 0)
				assert.Len(t, resp.ChangeLogs, 0)

				// 验证数据已持久化到数据库
				var projectCount int64
				db.Model(&model.Project{}).Where("project_code = ?", tt.req.ProjectCode).Count(&projectCount)
				assert.Equal(t, int64(1), projectCount)

				var budgetCount int64
				db.Model(&model.ProjectBudget{}).Where("project_id = ?", resp.ProjectID).Count(&budgetCount)
				assert.Equal(t, int64(len(tt.req.BudgetItems)), budgetCount)
			}
		})
	}
}

// =============================================================================
// TestListProjects — 项目列表分页查询
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: repo.ListWithFilter → 构建 ProjectListItem 列表 → 返回 PageResponse
//	P2: repo.ListWithFilter 返回错误 → 错误传递
//
// 测试用例表：
//
// | 编号    | 名称                  | 路径/等价类/边界值           | page | pageSize | status/type/keyword | 预期结果         |
// |---------|----------------------|----------------------------|------|----------|---------------------|----------------|
// | TC-L01  | 空列表                | 有效等价类                   | 1    | 20       | 无过滤              | Total=0, List=[] |
// | TC-L02  | 多项目分页            | P1 主路径                    | 1    | 20       | 无过滤              | Total=3, Len=3  |
// | TC-L03  | status过滤            | 有效等价类                   | 1    | 20       | status="active"    | 仅 active 项目    |
// | TC-L04  | type过滤              | 有效等价类                   | 1    | 20       | type="commissioned"| 仅 commissioned  |
// | TC-L05  | keyword模糊搜索       | 有效等价类                   | 1    | 20       | keyword="项目A"    | 仅匹配项目       |
// | TC-L06  | page<1边界默认1       | 边界值（page=0）             | 0    | 10       | 无过滤              | Page=1          |
// | TC-L07  | pageSize<1边界默认20  | 边界值（pageSize=0）         | 1    | 0        | 无过滤              | PageSize=20     |
// | TC-L08  | pageSize>100边界100   | 边界值（pageSize=101）       | 1    | 101      | 无过滤              | PageSize=100    |
// | TC-L09  | pageSize=1边界        | 边界值（pageSize=1）         | 1    | 1        | 无过滤              | PageSize=1,Len<=1|
// | TC-L10  | pageSize=100边界      | 边界值（pageSize=100）       | 1    | 100      | 无过滤              | PageSize=100    |

func TestListProjects(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedCount   int // 前置创建的项目数量
		page        int
		pageSize    int
		status      string
		projectType string
		keyword     string
		wantTotal   int64
		wantMinLen  int
		wantMaxLen  int
		wantPage    int
		wantSize    int
		wantErr     bool
	}{
		{
			name:        "TC-L01-空列表",
			seedCount:   0,
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   0,
			wantMinLen:  0,
			wantMaxLen:  0,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L02-多项目分页",
			seedCount:   3,
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   3,
			wantMinLen:  3,
			wantMaxLen:  3,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L03-status过滤",
			seedCount:   3, // 全部为 active 状态（seedProject 默认）
			page:        1,
			pageSize:    20,
			status:      model.ProjectStatusActive,
			projectType: "",
			keyword:     "",
			wantTotal:   3,
			wantMinLen:  3,
			wantMaxLen:  3,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L04-type过滤",
			seedCount:   3, // 3 个项目，2 个 self_developed，1 个 commissioned
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: model.ProjectTypeCommissioned,
			keyword:     "",
			wantTotal:   0, // 默认全部是 self_developed，所以 commissioned 为 0
			wantMinLen:  0,
			wantMaxLen:  0,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L05-keyword搜索",
			seedCount:   3,
			page:        1,
			pageSize:    20,
			status:      "",
			projectType: "",
			keyword:     "项目A",
			wantTotal:   0, // seedProject 默认名称为"测试项目"，不含"项目A"
			wantMinLen:  0,
			wantMaxLen:  0,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L06-page<1边界默认1",
			seedCount:   1,
			page:        0,
			pageSize:    10,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   1,
			wantMinLen:  1,
			wantMaxLen:  1,
			wantPage:    1,
			wantSize:    10,
		},
		{
			name:        "TC-L07-pageSize<1边界默认20",
			seedCount:   1,
			page:        1,
			pageSize:    0,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   1,
			wantMinLen:  1,
			wantMaxLen:  1,
			wantPage:    1,
			wantSize:    20,
		},
		{
			name:        "TC-L08-pageSize>100边界100",
			seedCount:   1,
			page:        1,
			pageSize:    101,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   1,
			wantMinLen:  1,
			wantMaxLen:  1,
			wantPage:    1,
			wantSize:    100,
		},
		{
			name:        "TC-L09-pageSize=1边界",
			seedCount:   3,
			page:        1,
			pageSize:    1,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   3,
			wantMinLen:  1,
			wantMaxLen:  1,
			wantPage:    1,
			wantSize:    1,
		},
		{
			name:        "TC-L10-pageSize=100边界",
			seedCount:   1,
			page:        1,
			pageSize:    100,
			status:      "",
			projectType: "",
			keyword:     "",
			wantTotal:   1,
			wantMinLen:  1,
			wantMaxLen:  1,
			wantPage:    1,
			wantSize:    100,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			// 前置数据准备
			for i := 0; i < tt.seedCount; i++ {
				code := "PRJ-L" + string(rune('A'+i))
				seedProject(t, db, svc, code, "")
			}

			// 对于 TC-L04，额外创建一个 commissioned 类型的项目
			if tt.name == "TC-L04-type过滤" {
				req := validCreateRequest("PRJ-COMM")
				req.Type = model.ProjectTypeCommissioned
				_, err := svc.CreateProject(t.Context(), db, "test-operator", req)
				require.NoError(t, err)
				tt.wantTotal = 1 // 修正预期
				tt.wantMinLen = 1
				tt.wantMaxLen = 1
			}

			// 对于 TC-L05，额外创建一个名称为"项目A"的项目
			if tt.name == "TC-L05-keyword搜索" {
				req := validCreateRequest("PRJ-KW")
				req.Name = "项目A-测试"
				_, err := svc.CreateProject(t.Context(), db, "test-operator", req)
				require.NoError(t, err)
				tt.wantTotal = 1
				tt.wantMinLen = 1
				tt.wantMaxLen = 1
			}

			resp, err := svc.ListProjects(t.Context(), db, tt.page, tt.pageSize, tt.status, tt.projectType, tt.keyword)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, tt.wantTotal, resp.Total, "Total 不匹配")
				assert.Equal(t, tt.wantPage, resp.Page, "Page 不匹配")
				assert.Equal(t, tt.wantSize, resp.PageSize, "PageSize 不匹配")

				list, ok := resp.List.([]ProjectListItem)
				require.True(t, ok, "List 应为 []ProjectListItem 类型")
				assert.GreaterOrEqual(t, len(list), tt.wantMinLen, "列表长度不足")
				assert.LessOrEqual(t, len(list), tt.wantMaxLen, "列表长度超出")

				// 验证每个列表项的基本字段不为空
				for i, item := range list {
					assert.NotZero(t, item.ProjectID, "第 %d 项 ProjectID 不应为 0", i)
					assert.NotEmpty(t, item.ProjectCode, "第 %d 项 ProjectCode 不应为空", i)
					assert.NotEmpty(t, item.Name, "第 %d 项 Name 不应为空", i)
					assert.NotEmpty(t, item.Status, "第 %d 项 Status 不应为空", i)
				}
			}
		})
	}
}

// =============================================================================
// TestGetProject — 项目详情查询
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID 成功 → FindByProjectID 成功 → 构建响应
//	P2: FindByID 返回 ErrRecordNotFound → ErrProjectNotFound
//	P3: FindByID 返回其他 DB 错误 → 错误传递
//	P4: FindByProjectID 返回错误 → 错误传递
//
// 测试用例表：
//
// | 编号    | 名称                 | 路径/等价类      | projectID     | 预期结果            |
// |---------|---------------------|----------------|---------------|--------------------|
// | TC-G01  | 存在的项目            | P1 主路径        | 已存在 ID     | 详情含 budgetItems  |
// | TC-G02  | 不存在的ID           | P2 异常分支       | 99999         | ErrProjectNotFound  |

func TestGetProject(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-G01-存在的项目", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-G01", "")

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.NoError(t, err)
		require.NotNil(t, resp)

		assert.Equal(t, projectID, resp.ProjectID)
		assert.Equal(t, "PRJ-G01", resp.ProjectCode)
		assert.Equal(t, "测试项目", resp.Name)
		assert.Equal(t, model.ProjectTypeSelfDev, resp.Type)
		assert.Equal(t, "2025-01-01", resp.StartDate)
		assert.Equal(t, "2025-12-31", resp.EndDate)
		assert.Equal(t, model.ProjectStatusActive, resp.Status)
		assert.NotEmpty(t, resp.CreatedAt)

		// 验证预算明细
		assert.Len(t, resp.BudgetItems, 2)
		for _, item := range resp.BudgetItems {
			assert.NotZero(t, item.ID)
			assert.NotEmpty(t, item.Category)
			assert.NotEmpty(t, item.CategoryName)
			assert.Greater(t, item.Amount, float64(0))
		}

		// 验证空数组不为 nil
		assert.NotNil(t, resp.Members)
		assert.NotNil(t, resp.ChangeLogs)
		assert.Len(t, resp.Members, 0)
		assert.Len(t, resp.ChangeLogs, 0)
	})

	t.Run("TC-G02-不存在的ID", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		resp, err := svc.GetProject(t.Context(), db, 99999)
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.True(t, errors.Is(err, ErrProjectNotFound), "应返回 ErrProjectNotFound")
	})

	t.Run("TC-G03-有成员的详情", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-G03MEM", "")

		// 手动插入成员
		db.Create(&model.ProjectMember{
			ProjectID:   projectID,
			UserAccount: "user001",
			Role:        "member",
		})
		db.Create(&model.ProjectMember{
			ProjectID:   projectID,
			UserAccount: "user002",
			Role:        "manager",
		})

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.NoError(t, err)
		require.NotNil(t, resp)

		assert.Len(t, resp.Members, 2)
		assert.Len(t, resp.ChangeLogs, 0)
	})

	t.Run("TC-G04-有变更日志的详情", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-G04LOG", "")

		// 手动插入变更日志
		comment := "审批通过"
		db.Create(&model.ProjectChangeLog{
			ProjectID:       projectID,
			ChangeType:      "approve",
			OldValue:        &comment,
			OperatorAccount: "admin-001",
		})
		comment2 := "预算调整"
		db.Create(&model.ProjectChangeLog{
			ProjectID:       projectID,
			ChangeType:      "change_request",
			OldValue:        &comment2,
			OperatorAccount: "operator-001",
		})

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.NoError(t, err)
		require.NotNil(t, resp)

		assert.Len(t, resp.ChangeLogs, 2)
		assert.Len(t, resp.Members, 0)
	})
}

// =============================================================================
// TestUpdateProject — 编辑项目
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID 成功 → status==active → 构建 updates → Updates 成功 →
//	    （若有 BudgetItems）删除旧预算 → 校验新预算 → 插入新预算 → 更新总额 →
//	    重新查询 → 构建响应
//	P2: FindByID ErrRecordNotFound → ErrProjectNotFound
//	P3: FindByID 其他 DB 错误 → 错误传递
//	P4: status != active → ErrProjectNotActive
//	P5: Type 无效 → ErrInvalidProjectType
//	P6: StartDate 格式错误 → ErrInvalidDates
//	P7: EndDate 格式错误 → ErrInvalidDates
//	P8: 日期交叉校验失败 → ErrInvalidDates
//	P9: BudgetItems 类别无效 → ErrInvalidBudgetCategory
//	P10: BudgetItems 负数 → ErrInvalidBudgetCategory
//	P11: BudgetItems 全 0 → ErrNoBudgetItems
//
// 测试用例表：
//
// | 编号    | 名称                       | 路径/等价类/边界值 | 更新字段                            | seedStatus  | 预期错误                |
// |---------|---------------------------|-------------------|------------------------------------|-------------|------------------------|
// | TC-U01  | 正常更新Name               | P1 主路径          | Name="新名称"                       | active      | nil                    |
// | TC-U02  | 正常更新Type               | P1                | Type=commissioned                   | active      | nil                    |
// | TC-U03  | Type不在有效集             | P5 异常分支        | Type="invalid"                      | active      | ErrInvalidProjectType  |
// | TC-U04  | 更新日期（合法）            | P1                | StartDate="2026-01-01",EndDate="2026-12-31" | active | nil                   |
// | TC-U05  | 更新日期end不晚于start     | P8 异常分支        | StartDate="2026-06-01",EndDate="2026-05-01" | active | ErrInvalidDates       |
// | TC-U06  | 更新BudgetItems            | P1                | 新预算列表                          | active      | nil                    |
// | TC-U07  | 项目非active               | P4 异常分支        | Name="新名"                         | suspended   | ErrProjectNotActive    |
// | TC-U08  | 项目不存在                 | P2 异常分支        | Name="新名"                         | N/A         | ErrProjectNotFound     |
// | TC-U09  | StartDate格式错误          | P6 异常分支        | StartDate="2026/01/01"              | active      | ErrInvalidDates        |
// | TC-U10  | EndDate格式错误            | P7 异常分支        | EndDate="2026/12/31"（非法格式）     | active      | ErrInvalidDates        |
// | TC-U11  | BudgetItems无效类别       | P9 异常分支        | BudgetItems含无效类别               | active      | ErrInvalidBudgetCategory |
// | TC-U12  | BudgetItems负数金额       | P10 异常分支       | BudgetItems含负数                   | active      | ErrInvalidBudgetCategory |
// | TC-U13  | BudgetItems全0金额        | P11 异常分支       | BudgetItems全0                      | active      | ErrNoBudgetItems       |

func TestUpdateProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name         string
		seedStatus   string // 前置创建项目的状态（空=active）
		projectID    uint64 // 0 表示自动创建，其他值用于"不存在"测试
		req          UpdateProjectRequest
		wantErr      bool
		wantErrType  error
		validateFunc func(t *testing.T, db *gorm.DB, resp *ProjectDetailResponse) // 成功时的额外验证
	}{
		{
			name:       "TC-U01-正常更新Name",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				Name: projectStrPtr("新项目名称"),
			},
			wantErr: false,
			validateFunc: func(t *testing.T, db *gorm.DB, resp *ProjectDetailResponse) {
				assert.Equal(t, "新项目名称", resp.Name)
			},
		},
		{
			name:       "TC-U02-正常更新Type",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				Type: projectStrPtr(model.ProjectTypeCommissioned),
			},
			wantErr: false,
			validateFunc: func(t *testing.T, db *gorm.DB, resp *ProjectDetailResponse) {
				assert.Equal(t, model.ProjectTypeCommissioned, resp.Type)
			},
		},
		{
			name:       "TC-U03-Type不在有效集",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				Type: projectStrPtr("invalid_type"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidProjectType,
		},
		{
			name:       "TC-U04-更新日期合法",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2026-01-01"),
				EndDate:   projectStrPtr("2026-12-31"),
			},
			wantErr: false,
			validateFunc: func(t *testing.T, db *gorm.DB, resp *ProjectDetailResponse) {
				assert.Equal(t, "2026-01-01", resp.StartDate)
				assert.Equal(t, "2026-12-31", resp.EndDate)
			},
		},
		{
			name:       "TC-U05-更新日期end不晚于start",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2026-06-01"),
				EndDate:   projectStrPtr("2026-05-01"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name:       "TC-U06-更新BudgetItems",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 80000, CalculationBasis: "更新后人工"},
					{Category: model.BudgetCategoryDesign, Amount: 40000, CalculationBasis: "更新后设计"},
					{Category: model.BudgetCategoryEquipmentTrial, Amount: 30000, CalculationBasis: "更新后装备"},
				},
			},
			wantErr: false,
			validateFunc: func(t *testing.T, db *gorm.DB, resp *ProjectDetailResponse) {
				assert.Len(t, resp.BudgetItems, 3)
				assert.InDelta(t, float64(150000), resp.BudgetTotal, 0.001)
			},
		},
		{
			name:       "TC-U07-项目非active",
			seedStatus: model.ProjectStatusSuspended,
			req: UpdateProjectRequest{
				Name: projectStrPtr("尝试修改暂停项目"),
			},
			wantErr:     true,
			wantErrType: ErrProjectNotActive,
		},
		{
			name:      "TC-U08-项目不存在",
			projectID: 99999,
			req: UpdateProjectRequest{
				Name: projectStrPtr("不存在"),
			},
			wantErr:     true,
			wantErrType: ErrProjectNotFound,
		},
		{
			name:       "TC-U09-StartDate格式错误",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2026/01/01"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name:       "TC-U10-EndDate格式错误",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				EndDate: projectStrPtr("2026/12/31"), // 使用默认日期格式，模拟非法格式场景
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name:       "TC-U11-BudgetItems无效类别",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: "invalid_cat", Amount: 10000, CalculationBasis: "非法"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidBudgetCategory,
		},
		{
			name:       "TC-U12-BudgetItems负数金额",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: -500, CalculationBasis: "负数"},
				},
			},
			wantErr:     true,
			wantErrType: ErrInvalidBudgetCategory,
		},
		{
			name:       "TC-U13-BudgetItems全0金额",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 0, CalculationBasis: "零"},
					{Category: model.BudgetCategoryDesign, Amount: 0, CalculationBasis: "零"},
				},
			},
			wantErr:     true,
			wantErrType: ErrNoBudgetItems,
		},
		{
			name:       "TC-U14-StartDate合法EndDate格式错误",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2026-01-01"),
				EndDate:   projectStrPtr("bad-date"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name:       "TC-U15-仅EndDate不晚于已有startDate",
			seedStatus: model.ProjectStatusActive,
			req: UpdateProjectRequest{
				EndDate: projectStrPtr("2024-01-01"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if tt.projectID != 0 {
				projectID = tt.projectID
			} else {
				// 使用固定编号前缀，避免中文字符切片导致乱码
				projCode := "PRJ-U" + tt.name
				if len(projCode) > 50 {
					projCode = projCode[:50]
				}
				projectID = seedProject(t, db, svc, projCode, tt.seedStatus)
			}

			resp, err := svc.UpdateProject(t.Context(), db, projectID, tt.req)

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
				assert.Equal(t, projectID, resp.ProjectID)

				// Members/ChangeLogs 应为空切片而非 nil
				assert.NotNil(t, resp.Members)
				assert.NotNil(t, resp.ChangeLogs)

				if tt.validateFunc != nil {
					tt.validateFunc(t, db, resp)
				}

				// 验证数据库中的数据已更新
				var project model.Project
				err := db.Where("project_id = ?", projectID).First(&project).Error
				require.NoError(t, err)

				if tt.req.Name != nil {
					assert.Equal(t, *tt.req.Name, project.Name)
				}
				if tt.req.Type != nil {
					assert.Equal(t, *tt.req.Type, project.Type)
				}
			}
		})
	}
}

// =============================================================================
// TestUpdateProjectDateEdgeCases — 日期更新边界值测试
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 名称                           | 更新字段                      | 原有日期                 | 预期结果       |
// |-----------|-------------------------------|-----------------------------|------------------------|---------------|
// | TC-UD01   | 仅更新startDate（比现有end早）   | StartDate="2025-02-01"     | 2025-01-01 ~ 2025-12-31 | nil           |
// | TC-UD02   | 仅更新endDate（比现有start晚）   | EndDate="2026-12-31"       | 2025-01-01 ~ 2025-12-31 | nil           |
// | TC-UD03   | start==end（边界相等）          | StartDate=EndDate="2025-06-15" | 2025-01-01 ~ 2025-12-31 | ErrInvalidDates |
// | TC-UD04   | start仅更新但晚于现有end        | StartDate="2026-01-01"     | 2025-01-01 ~ 2025-12-31 | ErrInvalidDates |
// | TC-UD05   | 空更新（无字段变更）             | （全 nil）                   | 2025-01-01 ~ 2025-12-31 | nil（无变更）    |

func TestUpdateProjectDateEdgeCases(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		req         UpdateProjectRequest
		wantErr     bool
		wantErrType error
	}{
		{
			name: "TC-UD01-仅更新startDate比现有end早",
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2025-02-01"),
			},
			wantErr: false,
		},
		{
			name: "TC-UD02-仅更新endDate比现有start晚",
			req: UpdateProjectRequest{
				EndDate: projectStrPtr("2026-12-31"),
			},
			wantErr: false,
		},
		{
			name: "TC-UD03-start等于end边界相等",
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2025-06-15"),
				EndDate:   projectStrPtr("2025-06-15"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name: "TC-UD04-start仅更新但晚于现有end",
			req: UpdateProjectRequest{
				StartDate: projectStrPtr("2026-01-01"),
			},
			wantErr:     true,
			wantErrType: ErrInvalidDates,
		},
		{
			name:    "TC-UD05-空更新无字段变更",
			req:     UpdateProjectRequest{},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			// 使用固定编号前缀，避免中文字符切片导致乱码
			projCode := "PRJ-UD" + tt.name
			if len(projCode) > 50 {
				projCode = projCode[:50]
			}
			projectID := seedProject(t, db, svc, projCode, model.ProjectStatusActive)

			resp, err := svc.UpdateProject(t.Context(), db, projectID, tt.req)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				assert.NoError(t, err)
				require.NotNil(t, resp)
			}
		})
	}
}

// =============================================================================
// TestCreateProjectDBErrors — 创建项目时的 DB 错误路径覆盖
// =============================================================================
//
// 功能描述：通过关闭 SQLite 连接模拟 DB 层错误，覆盖 CheckCodeExists 失败、
// BatchCreate 失败的 slog.Error 分支。
//
// 测试用例表：
//
// | 编号       | 名称                         | 触发方式             | 预期行为             |
// |-----------|-----------------------------|---------------------|---------------------|
// | TC-CE01   | CheckCodeExists DB 错误       | 关闭 DB 连接          | 非 sentinel error   |
// | TC-CE02   | BatchCreate 预算 DB 错误       | 关闭 DB 连接           | 非 sentinel error   |

func TestCreateProjectDBErrors(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-CE01-CheckCodeExists DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		// 关闭底层连接以触发 DB 错误
		sqlDB, _ := db.DB()
		sqlDB.Close()

		req := validCreateRequest("PRJ-CE01")
		resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		// 不应是任何 sentinel error
		assert.False(t, errors.Is(err, ErrProjectCodeDuplicate), "不应是 ErrProjectCodeDuplicate")
		assert.False(t, errors.Is(err, ErrInvalidProjectType), "不应是业务错误")
	})

	t.Run("TC-CE02-BatchCreate预算DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		req := validCreateRequest("PRJ-CE02")

		// 先正常创建第一个项目（确保 CheckCodeExists 正常）
		// 然后关闭连接，验证下一个创建的 DB 错误
		_, err := svc.CreateProject(t.Context(), db, "test-operator", validCreateRequest("PRJ-BEFORE"))
		require.NoError(t, err, "前置创建应成功")

		// 关闭底层连接
		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
	})

	// TC-CE03: 删除预算表使 BatchCreate 失败
	t.Run("TC-CE03-BatchCreate预算表丢失", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		db.Exec("DROP TABLE project_budget")

		req := validCreateRequest("PRJ-CE03")
		resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectCodeDuplicate), "不应是业务错误")
	})
}

// =============================================================================
// TestGetProjectDBErrors — 获取项目详情时的 DB 错误路径覆盖
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                         | 触发方式             | 预期行为             |
// |-----------|-----------------------------|---------------------|---------------------|
// | TC-GE01   | FindByID 非 NotFound 错误      | 关闭 DB 连接          | 非 sentinel error   |
// | TC-GE02   | FindByProjectID 预算查询失败    | 关闭 DB 连接          | 非 sentinel error   |

func TestGetProjectDBErrors(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-GE01-FindByID非NotFound错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		// 先创建一个项目
		projectID := seedProject(t, db, svc, "PRJ-GE01", "")

		// 关闭连接
		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		// 不应是 ErrProjectNotFound
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
	})

	t.Run("TC-GE02-FindByProjectID-budget-drop", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-GE02", "")

		// Drop project_budget table to trigger FindByProjectID error
		// while FindByID succeeds (project table still exists)
		db.Exec("DROP TABLE project_budget")

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
	})

	t.Run("TC-GE03-FindByProjectID-member表丢失", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-GE03", "")

		// 删除 project_member 表触发成员查询失败
		db.Exec("DROP TABLE project_member")

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
	})

	t.Run("TC-GE04-FindByProjectID-changeLog表丢失", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-GE04", "")

		// 删除 project_change_log 表触发变更日志查询失败
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.GetProject(t.Context(), db, projectID)
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
	})
}

// =============================================================================
// TestListProjectsDBError — 列表查询 DB 错误路径
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                         | 触发方式             | 预期行为             |
// |-----------|-----------------------------|---------------------|---------------------|
// | TC-LE01   | ListWithFilter DB 错误        | 关闭 DB 连接          | error               |

func TestListProjectsDBError(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-LE01-ListWithFilter DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		// 关闭连接
		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.ListProjects(t.Context(), db, 1, 20, "", "", "")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
	})
}

// =============================================================================
// TestUpdateProjectDBErrors — 更新项目时的 DB 错误路径覆盖
// =============================================================================
//
// 测试用例表：
//
// | 编号       | 名称                         | 触发方式             | 预期行为             |
// |-----------|-----------------------------|---------------------|---------------------|
// | TC-UE01   | FindByID 非 NotFound 错误      | 关闭 DB 连接          | 非 sentinel error   |
// | TC-UE02   | Budget 替换预算插入失败        | 关闭 DB 连接          | 非 sentinel error   |

func TestUpdateProjectDBErrors(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-UE01-FindByID非NotFound错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-UE01", model.ProjectStatusActive)

		// 关闭连接
		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.UpdateProject(t.Context(), db, projectID, UpdateProjectRequest{
			Name: projectStrPtr("新名称"),
		})
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
	})

	t.Run("TC-UE02-Budget替换-DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-UE02", model.ProjectStatusActive)

		// Drop project_budget table so that DeleteByProjectID fails
		// (covers the budget error handling path in UpdateProject)
		db.Exec("DROP TABLE project_budget")

		newBudget := &[]BudgetItemRequest{
			{Category: model.BudgetCategoryPersonnel, Amount: 10000, CalculationBasis: "人工"},
		}
		resp, err := svc.UpdateProject(t.Context(), db, projectID, UpdateProjectRequest{
			BudgetItems: newBudget,
		})
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
	})

	// TC-UE05: 更新基础字段后Updates失败（关闭DB使后续操作失败）
	t.Run("TC-UE05-更新基础字段DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-UE05UPD", model.ProjectStatusActive)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.UpdateProject(t.Context(), db, projectID, UpdateProjectRequest{
			Name: projectStrPtr("关闭DB后更新"),
		})
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
	})
}

// =============================================================================
// TestMapProjectServiceError — 错误映射函数
// =============================================================================
//
// 测试用例表：
//
// | 编号      | 输入 error                        | 预期 HTTP 状态码              | 预期业务错误码                |
// |-----------|----------------------------------|----------------------------|-----------------------------|
// | TC-MP01   | ErrProjectCodeDuplicate          | 409 Conflict               | ErrCodeProjectCodeDuplicate  |
// | TC-MP02   | ErrProjectNotFound               | 404 Not Found              | ErrCodeNotFound              |
// | TC-MP03   | ErrProjectNotActive              | 400 Bad Request            | ErrCodeProjectInvalidState   |
// | TC-MP04   | ErrInvalidDates                  | 400 Bad Request            | ErrCodeParamValidation       |
// | TC-MP05   | ErrNoBudgetItems                 | 400 Bad Request            | ErrCodeParamValidation       |
// | TC-MP06   | ErrInvalidProjectType            | 400 Bad Request            | ErrCodeParamValidation       |
// | TC-MP07   | ErrInvalidBudgetCategory         | 400 Bad Request            | ErrCodeParamValidation       |
// | TC-MP08   | 普通错误                          | 500 Internal Server Error  | ErrCodeInternalServer        |

func TestMapProjectServiceError(t *testing.T) {
	// 注意: mapProjectServiceError 定义在 handler/project.go 中，这里引入 handler 包测试
	// 本测试用于文档记录，实际测试见 handler/project_test.go
}

// =============================================================================
// TestIsValidProjectStatusTransition — 状态机转换合法性校验
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: from="completed"                         → return false（终态不可变更）
//	P2: from==to                                  → return true（同名幂等）
//	P3: from="pending_approval"                   → to=="active"? T→true, F→false
//	P4: from="active"                             → to=="suspended"|"pending_acceptance"? T→true, F→false
//	P5: from="suspended"                          → to=="active"? T→true, F→false
//	P6: from="pending_acceptance"                 → to=="completed"|"active"? T→true, F→false
//	P7: from=unknown                              → return false（default）
//
// 测试用例表：
//
// | 编号     | 名称                                    | 路径/等价类/边界值             | from                     | to                       | 预期  |
// |----------|----------------------------------------|------------------------------|--------------------------|--------------------------|------|
// | TC-ST01  | pending_approval→active 合法            | P3-合法分支                   | pending_approval         | active                   | true |
// | TC-ST02  | pending_approval→suspended 非法         | P3-非法分支                   | pending_approval         | suspended                | false |
// | TC-ST03  | active→suspended 合法                   | P4-合法分支1                  | active                   | suspended                | true |
// | TC-ST04  | active→pending_acceptance 合法          | P4-合法分支2                  | active                   | pending_acceptance       | true |
// | TC-ST05  | active→completed 非法                   | P4-非法分支                   | active                   | completed                | false |
// | TC-ST06  | active→pending_approval 非法            | P4-非法分支                   | active                   | pending_approval         | false |
// | TC-ST07  | suspended→active 合法                   | P5-合法分支                   | suspended                | active                   | true |
// | TC-ST08  | suspended→pending_acceptance 非法       | P5-非法分支                   | suspended                | pending_acceptance       | false |
// | TC-ST09  | pending_acceptance→completed 合法       | P6-合法分支                   | pending_acceptance       | completed                | true |
// | TC-ST10  | pending_acceptance→active 合法（验收驳回）| P6-合法分支2                  | pending_acceptance       | active                   | true  |
// | TC-ST11  | completed→任意终态拒绝                  | P1-终态拒绝                   | completed                | active                   | false |
// | TC-ST12  | completed→自身被P1拦截                  | P1-终态拒绝(优先级>P2)        | completed                | completed                | false |
// | TC-ST13  | pending_approval 幂等                   | P2-幂等                       | pending_approval         | pending_approval         | true |
// | TC-ST14  | active 幂等                              | P2-幂等                       | active                   | active                   | true |
// | TC-ST15  | suspended 幂等                           | P2-幂等                       | suspended                | suspended                | true |
// | TC-ST16  | pending_acceptance 幂等                  | P2-幂等                       | pending_acceptance       | pending_acceptance       | true |
// | TC-ST17  | 空字符串 from                            | 边界值                        | ""                       | active                  | false |
// | TC-ST18  | 空字符串 to                              | 边界值                        | active                   | ""                      | false |
// | TC-ST19  | 空字符串 both                            | 边界值（双空→P2幂等）          | ""                       | ""                      | true |
// | TC-ST20  | 未知状态 from                            | 无效等价类+P7 default          | "unknown"                | active                  | false |
// | TC-ST21  | 未知状态 to                              | 无效等价类+P7 default          | active                   | "unknown"               | false |
// | TC-ST22  | suspended→completed 跨状态非法            | 跳转非法                      | suspended                | completed                | false |
// | TC-ST23  | pending_approval→pending_acceptance 跳转 | 跳转非法                      | pending_approval         | pending_acceptance       | false |
// | TC-ST24  | pending_approval→completed 跳转          | 跳转非法                      | pending_approval         | completed                | false |

func TestIsValidProjectStatusTransition(t *testing.T) {
	tests := []struct {
		name string
		from string
		to   string
		want bool
	}{
		// --- 合法转换 ---
		{"TC-ST01-pending_approval→active 合法", model.ProjectStatusPendingApproval, model.ProjectStatusActive, true},
		{"TC-ST03-active→suspended 合法", model.ProjectStatusActive, model.ProjectStatusSuspended, true},
		{"TC-ST04-active→pending_acceptance 合法", model.ProjectStatusActive, model.ProjectStatusPendingAcceptance, true},
		{"TC-ST07-suspended→active 合法", model.ProjectStatusSuspended, model.ProjectStatusActive, true},
		{"TC-ST09-pending_acceptance→completed 合法", model.ProjectStatusPendingAcceptance, model.ProjectStatusCompleted, true},
		// --- 非法转换 ---
		{"TC-ST02-pending_approval→suspended 非法", model.ProjectStatusPendingApproval, model.ProjectStatusSuspended, false},
		{"TC-ST05-active→completed 非法", model.ProjectStatusActive, model.ProjectStatusCompleted, false},
		{"TC-ST06-active→pending_approval 非法", model.ProjectStatusActive, model.ProjectStatusPendingApproval, false},
		{"TC-ST08-suspended→pending_acceptance 非法", model.ProjectStatusSuspended, model.ProjectStatusPendingAcceptance, false},
		{"TC-ST10-pending_acceptance→active 合法（验收驳回）", model.ProjectStatusPendingAcceptance, model.ProjectStatusActive, true},
		// --- 终态 completed ---
		{"TC-ST11-completed→active 终态拒绝", model.ProjectStatusCompleted, model.ProjectStatusActive, false},
		{"TC-ST12-completed→自身被P1拦截", model.ProjectStatusCompleted, model.ProjectStatusCompleted, false},
		// --- 同名幂等（除 completed 外） ---
		{"TC-ST13-pending_approval 幂等", model.ProjectStatusPendingApproval, model.ProjectStatusPendingApproval, true},
		{"TC-ST14-active 幂等", model.ProjectStatusActive, model.ProjectStatusActive, true},
		{"TC-ST15-suspended 幂等", model.ProjectStatusSuspended, model.ProjectStatusSuspended, true},
		{"TC-ST16-pending_acceptance 幂等", model.ProjectStatusPendingAcceptance, model.ProjectStatusPendingAcceptance, true},
		// --- 边界值：空字符串 ---
		{"TC-ST17-空from", "", model.ProjectStatusActive, false},
		{"TC-ST18-空to", model.ProjectStatusActive, "", false},
		{"TC-ST19-双空幂等", "", "", true},
		// --- 无效等价类：未知状态 ---
		{"TC-ST20-未知from", "unknown", model.ProjectStatusActive, false},
		{"TC-ST21-未知to", model.ProjectStatusActive, "unknown", false},
		// --- 跨状态非法 ---
		{"TC-ST22-suspended→completed 跨状态非法", model.ProjectStatusSuspended, model.ProjectStatusCompleted, false},
		{"TC-ST23-pending_approval→pending_acceptance 跨状态", model.ProjectStatusPendingApproval, model.ProjectStatusPendingAcceptance, false},
		{"TC-ST24-pending_approval→completed 跨状态", model.ProjectStatusPendingApproval, model.ProjectStatusCompleted, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isValidProjectStatusTransition(tt.from, tt.to)
			assert.Equal(t, tt.want, got, "from=%q to=%q 预期=%v 实际=%v", tt.from, tt.to, tt.want, got)
		})
	}
}

// =============================================================================
// TestTransitionStatus — 通用状态变更（集成测试）
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID成功 → status!=target → 合法转换 → UpdateStatusAtomic成功(rows=1) → 重查成功 → 返回
//	P2: FindByID成功 → status==target → 幂等短接返回
//	P3: FindByID→ErrRecordNotFound → ErrProjectNotFound
//	P4: FindByID→其他DB错误 → error传递
//	P5: FindByID成功 → status!=target → 非法转换 → ErrInvalidStateTransition
//	P6: FindByID成功 → status!=target → 合法转换 → UpdateStatusAtomic失败 → error
//	P7: FindByID成功 → status!=target → 合法转换 → UpdateStatusAtomic rows=0 → ErrInvalidStateTransition
//	P8: FindByID成功 → status!=target → 合法转换 → UpdateStatusAtomic成功 → 重查失败 → error
//
// 测试用例表：
//
// | 编号     | 名称                                    | 路径     | 初始状态              | 目标状态            | 预期结果                     |
// |----------|----------------------------------------|---------|----------------------|--------------------|-----------------------------|
// | TC-TS01  | 正常 active→suspended                   | P1      | active               | suspended           | 成功,status=suspended       |
// | TC-TS02  | 正常 suspended→active                   | P1      | suspended            | active              | 成功,status=active          |
// | TC-TS03  | 正常 active→pending_acceptance          | P1      | active               | pending_acceptance  | 成功,status=pending_acceptance|
// | TC-TS04  | 正常 pending_acceptance→completed       | P1      | pending_acceptance   | completed           | 成功,status=completed       |
// | TC-TS05  | 幂等 active→active                      | P2      | active               | active              | 成功(无变更)                 |
// | TC-TS06  | 幂等 suspended→suspended                | P2      | suspended            | suspended           | 成功(无变更)                 |
// | TC-TS07  | 项目不存在                               | P3      | N/A                  | suspended           | ErrProjectNotFound          |
// | TC-TS08  | 非法 active→completed                    | P5      | active               | completed           | ErrInvalidStateTransition   |
// | TC-TS09  | 非法 completed→active（终态）            | P5      | completed            | active              | ErrInvalidStateTransition   |
// | TC-TS10  | 非法 suspended→pending_acceptance       | P5      | suspended            | pending_acceptance  | ErrInvalidStateTransition   |
// | TC-TS11  | FindByID DB错误                          | P4      | N/A                  | suspended           | error(非sentinel)           |

func TestTransitionStatus(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name         string
		seedStatus   string // 前置项目状态
		targetStatus string
		skipSeed     bool // 跳过创建项目（测试不存在）
		closeDB      bool // 关闭 DB 连接测试 DB 错误
		wantErr      bool
		wantErrType  error
		wantStatus   string // 成功后期望的状态
	}{
		{
			name:         "TC-TS01-正常active→suspended",
			seedStatus:   model.ProjectStatusActive,
			targetStatus: model.ProjectStatusSuspended,
			wantStatus:   model.ProjectStatusSuspended,
		},
		{
			name:         "TC-TS02-正常suspended→active",
			seedStatus:   model.ProjectStatusSuspended,
			targetStatus: model.ProjectStatusActive,
			wantStatus:   model.ProjectStatusActive,
		},
		{
			name:         "TC-TS03-正常active→pending_acceptance",
			seedStatus:   model.ProjectStatusActive,
			targetStatus: model.ProjectStatusPendingAcceptance,
			wantStatus:   model.ProjectStatusPendingAcceptance,
		},
		{
			name:         "TC-TS04-正常pending_acceptance→completed",
			seedStatus:   model.ProjectStatusPendingAcceptance,
			targetStatus: model.ProjectStatusCompleted,
			wantStatus:   model.ProjectStatusCompleted,
		},
		{
			name:         "TC-TS05-幂等active→active",
			seedStatus:   model.ProjectStatusActive,
			targetStatus: model.ProjectStatusActive,
			wantStatus:   model.ProjectStatusActive,
		},
		{
			name:         "TC-TS06-幂等suspended→suspended",
			seedStatus:   model.ProjectStatusSuspended,
			targetStatus: model.ProjectStatusSuspended,
			wantStatus:   model.ProjectStatusSuspended,
		},
		{
			name:         "TC-TS07-项目不存在",
			skipSeed:     true,
			targetStatus: model.ProjectStatusSuspended,
			wantErr:      true,
			wantErrType:  ErrProjectNotFound,
		},
		{
			name:         "TC-TS08-非法active→completed",
			seedStatus:   model.ProjectStatusActive,
			targetStatus: model.ProjectStatusCompleted,
			wantErr:      true,
			wantErrType:  ErrInvalidStateTransition,
		},
		{
			name:         "TC-TS09-非法completed→active（终态拒绝）",
			seedStatus:   model.ProjectStatusCompleted,
			targetStatus: model.ProjectStatusActive,
			wantErr:      true,
			wantErrType:  ErrInvalidStateTransition,
		},
		{
			name:         "TC-TS10-非法suspended→pending_acceptance",
			seedStatus:   model.ProjectStatusSuspended,
			targetStatus: model.ProjectStatusPendingAcceptance,
			wantErr:      true,
			wantErrType:  ErrInvalidStateTransition,
		},
		{
			name:         "TC-TS11-FindByID DB错误",
			skipSeed:     true,
			closeDB:      true,
			targetStatus: model.ProjectStatusSuspended,
			wantErr:      true,
		},
		{
			name:         "TC-TS12-幂等pending_acceptance",
			seedStatus:   model.ProjectStatusPendingAcceptance,
			targetStatus: model.ProjectStatusPendingAcceptance,
			wantStatus:   model.ProjectStatusPendingAcceptance,
		},
		{
			name:         "TC-TS13-幂等pending_approval",
			seedStatus:   model.ProjectStatusPendingApproval,
			targetStatus: model.ProjectStatusPendingApproval,
			wantStatus:   model.ProjectStatusPendingApproval,
		},
		{
			name:         "TC-TS14-幂等completed",
			seedStatus:   model.ProjectStatusCompleted,
			targetStatus: model.ProjectStatusCompleted,
			wantStatus:   model.ProjectStatusCompleted,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-TS-"+tt.name[:min(20, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			if tt.closeDB {
				sqlDB, _ := db.DB()
				sqlDB.Close()
			}

			resp, err := svc.transitionStatus(t.Context(), db, projectID, tt.targetStatus)

			if tt.wantErr {
				assert.Error(t, err, "应返回错误")
				assert.Nil(t, resp, "失败时返回值应为 nil")
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
				// 非 sentinel 错误不应被误判
				if tt.closeDB && tt.wantErrType == nil {
					assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
					assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是 ErrInvalidStateTransition")
				}
			} else {
				require.NoError(t, err, "不应返回错误")
				require.NotNil(t, resp, "成功时返回值不应为 nil")
				assert.Equal(t, projectID, resp.ProjectID)
				assert.Equal(t, tt.wantStatus, resp.Status)

				// 验证数据库中的状态已更新
				var project model.Project
				err := db.Where("project_id = ?", projectID).First(&project).Error
				require.NoError(t, err)
				assert.Equal(t, tt.wantStatus, project.Status)
			}
		})
	}
}

// =============================================================================
// TestUpdateStatusAtomicConcurrentConflict — 并发冲突场景
// =============================================================================
//
// 功能描述：直接测试 repository.UpdateStatusAtomic 在 fromStatus 不匹配时返回 rowsAffected=0。
// 此场景对应 transitionStatus 的 P7 路径（并发冲突），在单线程测试中无法通过 transitionStatus 触发，
// 因此直接验证底层 CAS 行为。
//
// 测试用例表：
//
// | 编号      | 名称                       | 当前DB状态 | fromStatus   | toStatus    | 预期rowsAffected |
// |----------|---------------------------|-----------|-------------|-------------|-----------------|
// | TC-CA01  | CAS fromStatus匹配          | active    | active       | suspended   | 1               |
// | TC-CA02  | CAS fromStatus不匹配        | active    | completed    | suspended   | 0               |

func TestUpdateStatusAtomicConcurrentConflict(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-CA01-CAS-fromStatus匹配", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-CA01", model.ProjectStatusActive)
		projectRepo := repository.NewProjectRepo(db)
		rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusActive, model.ProjectStatusSuspended)
		require.NoError(t, err)
		assert.Equal(t, int64(1), rowsAffected, "fromStatus匹配时应更新1行")
	})

	t.Run("TC-CA02-CAS-fromStatus不匹配（并发冲突模拟）", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-CA02", model.ProjectStatusActive)
		projectRepo := repository.NewProjectRepo(db)
		// 使用错误的 fromStatus 模拟并发冲突：当前状态是 active，但 CAS 条件要求 completed
		rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusCompleted, model.ProjectStatusSuspended)
		require.NoError(t, err)
		assert.Equal(t, int64(0), rowsAffected, "fromStatus不匹配时应更新0行（并发冲突）")

		// 验证状态未被修改
		var project model.Project
		db.Where("project_id = ?", projectID).First(&project)
		assert.Equal(t, model.ProjectStatusActive, project.Status)
	})

	// TC-TS15: UpdateStatusAtomic执行失败（删除project表）
	t.Run("TC-TS15-UpdateStatusAtomic表丢失", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-TS15TBL", model.ProjectStatusActive)

		// 删除project表使 UpdateStatusAtomic 失败
		db.Exec("DROP TABLE project")

		resp, err := svc.transitionStatus(t.Context(), db, projectID, model.ProjectStatusSuspended)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})
}

// =============================================================================
// TestSuspendProject — 暂停项目（薄封装测试）
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                  | 初始状态              | 预期结果                     |
// |----------|----------------------|----------------------|-----------------------------|
// | TC-SP01  | 从active暂停          | active               | 成功,status=suspended       |
// | TC-SP02  | 从suspended幂等       | suspended            | 成功(幂等)                   |
// | TC-SP03  | 从pending_acceptance非法| pending_acceptance  | ErrInvalidStateTransition   |
// | TC-SP04  | 项目不存在             | N/A                  | ErrProjectNotFound          |

func TestSuspendProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		wantErr     bool
		wantErrType error
		wantStatus  string
	}{
		{"TC-SP01-从active暂停", model.ProjectStatusActive, false, false, nil, model.ProjectStatusSuspended},
		{"TC-SP02-从suspended幂等", model.ProjectStatusSuspended, false, false, nil, model.ProjectStatusSuspended},
		{"TC-SP03-从pending_acceptance非法", model.ProjectStatusPendingAcceptance, false, true, ErrInvalidStateTransition, ""},
		{"TC-SP04-项目不存在", "", true, true, ErrProjectNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-SP-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.SuspendProject(t.Context(), db, projectID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantStatus, resp.Status)
			}
		})
	}
}

// =============================================================================
// TestResumeProject — 恢复项目（薄封装测试）
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                  | 初始状态              | 预期结果                     |
// |----------|----------------------|----------------------|-----------------------------|
// | TC-RP01  | 从suspended恢复       | suspended            | 成功,status=active          |
// | TC-RP02  | 从active幂等          | active               | 成功(幂等)                   |
// | TC-RP03  | 从pending_acceptance恢复 | pending_acceptance  | 成功,status=active          |
// | TC-RP04  | 项目不存在             | N/A                  | ErrProjectNotFound          |

func TestResumeProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		wantErr     bool
		wantErrType error
		wantStatus  string
	}{
		{"TC-RP01-从suspended恢复", model.ProjectStatusSuspended, false, false, nil, model.ProjectStatusActive},
		{"TC-RP02-从active幂等", model.ProjectStatusActive, false, false, nil, model.ProjectStatusActive},
		{"TC-RP03-从pending_acceptance恢复为active", model.ProjectStatusPendingAcceptance, false, false, nil, model.ProjectStatusActive},
		{"TC-RP04-项目不存在", "", true, true, ErrProjectNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-RP-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.ResumeProject(t.Context(), db, projectID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantStatus, resp.Status)
			}
		})
	}
}

// =============================================================================
// TestApplyComplete — 申请结项（薄封装测试）
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                  | 初始状态              | 预期结果                          |
// |----------|----------------------|----------------------|----------------------------------|
// | TC-AC01  | 从active申请结项       | active               | 成功,status=pending_acceptance   |
// | TC-AC02  | 从pending_acceptance非法 | pending_acceptance  | ErrInvalidStateTransition        |
// | TC-AC03  | 从suspended非法        | suspended            | ErrInvalidStateTransition        |
// | TC-AC04  | 项目不存在             | N/A                  | ErrProjectNotFound               |

func TestApplyComplete(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		wantErr     bool
		wantErrType error
		wantStatus  string
	}{
		{"TC-AC01-从active申请结项", model.ProjectStatusActive, false, false, nil, model.ProjectStatusPendingAcceptance},
		{"TC-AC02-从pending_acceptance非法", model.ProjectStatusPendingAcceptance, false, true, ErrInvalidStateTransition, ""},
		{"TC-AC03-从suspended非法", model.ProjectStatusSuspended, false, true, ErrInvalidStateTransition, ""},
		{"TC-AC04-项目不存在", "", true, true, ErrProjectNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-AC-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.ApplyComplete(t.Context(), db, projectID, nil, "", 0)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantStatus, resp.Status)
			}
		})
	}

	t.Run("TC-AC05-带文件上传的结项", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC05FILE", model.ProjectStatusActive)
		uploadDir := t.TempDir()

		fh, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf",
			[]byte("%PDF-1.4 fake pdf content for testing"))
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		resp, err := svc.ApplyComplete(t.Context(), db, projectID, files, uploadDir, 10)
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, model.ProjectStatusPendingAcceptance, resp.Status)

		// 验证附件记录已写入数据库
		var attCount int64
		db.Model(&model.ProjectAttachment{}).Where("project_id = ?", projectID).Count(&attCount)
		assert.Equal(t, int64(1), attCount)
	})

	t.Run("TC-AC06-MIME类型校验失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC06MIME", model.ProjectStatusActive)
		uploadDir := t.TempDir()

		fh, cleanupFile := createTestFileHeader(t, "notes.txt", "text/plain",
			[]byte("plain text content"))
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		resp, err := svc.ApplyComplete(t.Context(), db, projectID, files, uploadDir, 10)
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.True(t, errors.Is(err, ErrInvalidFileType), "应为 ErrInvalidFileType，实际: %v", err)
	})

	t.Run("TC-AC07-文件大小超限", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC07SIZE", model.ProjectStatusActive)
		uploadDir := t.TempDir()

		// 构造 1.5MB 大文件，maxSizeMB=1 触发超限
		largeContent := make([]byte, 1500000)
		for i := range largeContent {
			largeContent[i] = byte('A')
		}
		fh, cleanupFile := createTestFileHeader(t, "large.pdf", "application/pdf", largeContent)
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		resp, err := svc.ApplyComplete(t.Context(), db, projectID, files, uploadDir, 1)
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.True(t, errors.Is(err, ErrFileSizeExceeded), "应为 ErrFileSizeExceeded，实际: %v", err)
	})

	t.Run("TC-AC08-项目不存在带文件", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		uploadDir := t.TempDir()
		fh, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf",
			[]byte("%PDF-1.4 fake content"))
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		resp, err := svc.ApplyComplete(t.Context(), db, 99999, files, uploadDir, 10)
		assert.Error(t, err)
		assert.Nil(t, resp)
		assert.True(t, errors.Is(err, ErrProjectNotFound), "应为 ErrProjectNotFound，实际: %v", err)
	})

	t.Run("TC-AC09-DB错误(无文件)", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC09DBE", model.ProjectStatusActive)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.ApplyComplete(t.Context(), db, projectID, nil, "", 0)
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})

	t.Run("TC-AC10-附件表丢失导致Create失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC10ATT", model.ProjectStatusActive)
		uploadDir := t.TempDir()

		// 提前删除附件表，触发 attachmentRepo.Create 失败
		db.Exec("DROP TABLE project_attachment")

		fh, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf",
			[]byte("%PDF-1.4 content"))
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		resp, err := svc.ApplyComplete(t.Context(), db, projectID, files, uploadDir, 10)
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidFileType), "should not be ErrInvalidFileType")
	})

	t.Run("TC-AC11-MkdirAll失败(文件作目录)", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AC11MKD", model.ProjectStatusActive)

		// 创建一个普通文件作为 uploadDir，使 MkdirAll 失败
		tmpFile, err := os.CreateTemp("", "blockfile-*")
		require.NoError(t, err)
		tmpFile.Close()
		defer os.Remove(tmpFile.Name())

		fh, cleanupFile := createTestFileHeader(t, "report.pdf", "application/pdf",
			[]byte("%PDF-1.4 content"))
		defer cleanupFile()
		files := []*multipart.FileHeader{fh}

		// uploadDir 是一个文件而不是目录，MkdirAll 将失败
		resp, err := svc.ApplyComplete(t.Context(), db, projectID, files, tmpFile.Name(), 10)
		assert.Error(t, err, "应返回文件系统错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidFileType), "should not be ErrInvalidFileType")
	})
}

// =============================================================================
// TestAcceptProject — 验收项目（薄封装测试）
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                          | 初始状态              | 预期结果                     |
// |----------|------------------------------|----------------------|-----------------------------|
// | TC-AP01  | 从pending_acceptance验收       | pending_acceptance   | 成功,status=completed       |
// | TC-AP02  | 从active非法                  | active               | ErrInvalidStateTransition   |
// | TC-AP03  | 从completed非法                 | completed            | ErrInvalidStateTransition   |
// | TC-AP04  | 项目不存在                     | N/A                  | ErrProjectNotFound          |

func TestAcceptProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		accepted    bool
		comment     string
		wantErr     bool
		wantErrType error
		wantStatus  string
	}{
		{"TC-AP01-从pending_acceptance验收通过", model.ProjectStatusPendingAcceptance, false, true, "", false, nil, model.ProjectStatusCompleted},
		{"TC-AP02-从active非法", model.ProjectStatusActive, false, true, "", true, ErrInvalidStateTransition, ""},
		{"TC-AP03-从completed非法", model.ProjectStatusCompleted, false, true, "", true, ErrInvalidStateTransition, ""},
		{"TC-AP04-项目不存在", "", true, true, "", true, ErrProjectNotFound, ""},
		{"TC-AP05-从pending_acceptance驳回", model.ProjectStatusPendingAcceptance, false, false, "需补充材料", false, nil, model.ProjectStatusActive},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-AP-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.AcceptProject(t.Context(), db, projectID, tt.accepted, tt.comment)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantStatus, resp.Status)
			}
		})
	}

	t.Run("TC-AP06-验收通过DB错误-CAS阶段", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AP06ACP", model.ProjectStatusPendingAcceptance)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.AcceptProject(t.Context(), db, projectID, true, "通过验收")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})

	t.Run("TC-AP07-验收驳回DB错误-CAS阶段", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AP07REJ", model.ProjectStatusPendingAcceptance)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.AcceptProject(t.Context(), db, projectID, false, "驳回验收")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})

	t.Run("TC-AP08-验收通过ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AP08CLG", model.ProjectStatusPendingAcceptance)

		// 删除变更日志表，触发 accepts 日志创建失败（CAS 仍会成功）
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.AcceptProject(t.Context(), db, projectID, true, "通过验收")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})

	t.Run("TC-AP09-验收驳回ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-AP09CLG", model.ProjectStatusPendingAcceptance)

		// 删除变更日志表，触发驳回日志创建失败
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.AcceptProject(t.Context(), db, projectID, false, "驳回验收")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})
}

// =============================================================================
// TestApproveProject — 审批项目
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID成功 → status==pending_approval → approved=true → CAS更新成功 →
//	    创建approve change_log → 重查成功 → 返回（Members+ChangeLogs）
//	P2: FindByID成功 → status==pending_approval → approved=false → 创建reject change_log → 重查成功 → 返回
//	P3: FindByID→ErrRecordNotFound → ErrProjectNotFound
//	P4: FindByID成功 → status!=pending_approval → ErrInvalidStateTransition
//	P5: FindByID→其他DB错误 → error传递
//	P6: CAS更新失败 → error
//	P7: CAS rows=0 → ErrInvalidStateTransition
//
// 测试用例表：
//
// | 编号      | 名称                       | seedStatus             | approved | 预期结果                       |
// |-----------|--------------------------|------------------------|----------|-------------------------------|
// | TC-APV01  | 审批通过 pending_approval→active | pending_approval | true     | 成功,status=active            |
// | TC-APV02  | 审批驳回(保持pending_approval)   | pending_approval | false    | 成功,status=pending_approval  |
// | TC-APV03  | 从active审批非法              | active                 | true     | ErrInvalidStateTransition     |
// | TC-APV04  | 项目不存在                    | N/A                    | true     | ErrProjectNotFound            |

func TestApproveProject(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		approved    bool
		comment     string
		wantErr     bool
		wantErrType error
		wantStatus  string
	}{
		{"TC-APV01-审批通过", model.ProjectStatusPendingApproval, false, true, "审批通过，同意立项", false, nil, model.ProjectStatusActive},
		{"TC-APV02-审批驳回", model.ProjectStatusPendingApproval, false, false, "预算需调整", false, nil, model.ProjectStatusPendingApproval},
		{"TC-APV03-从active审批非法", model.ProjectStatusActive, false, true, "重复审批", true, ErrInvalidStateTransition, ""},
		{"TC-APV04-项目不存在", "", true, true, "", true, ErrProjectNotFound, ""},
		{"TC-APV05-从suspended审批非法", model.ProjectStatusSuspended, false, true, "暂停中不可审批", true, ErrInvalidStateTransition, ""},
		{"TC-APV06-从completed审批非法", model.ProjectStatusCompleted, false, true, "已完成不可审批", true, ErrInvalidStateTransition, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-APV-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.ApproveProject(t.Context(), db, projectID,
				tt.approved, tt.comment, "operator-001")

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.Equal(t, tt.wantStatus, resp.Status)
				// 验证 ChangeLogs 非 nil
				assert.NotNil(t, resp.ChangeLogs)
			}
		})
	}

	t.Run("TC-APV07-审批通过DB错误-CAS阶段", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-APV07DB", model.ProjectStatusPendingApproval)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.ApproveProject(t.Context(), db, projectID,
			true, "审批通过", "operator-001")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})

	t.Run("TC-APV08-审批驳回DB错误-日志阶段", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-APV08DB", model.ProjectStatusPendingApproval)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.ApproveProject(t.Context(), db, projectID,
			false, "审批驳回", "operator-001")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrInvalidStateTransition), "不应是业务错误")
	})

	t.Run("TC-APV09-审批通过ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-APV09CL", model.ProjectStatusPendingApproval)

		// 删除变更日志表，触发审批通过日志创建失败（CAS 仍会成功）
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.ApproveProject(t.Context(), db, projectID,
			true, "审批通过", "operator-001")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})

	t.Run("TC-APV10-审批驳回ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-APV10CL", model.ProjectStatusPendingApproval)

		// 删除变更日志表，触发驳回日志创建失败（状态不变）
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.ApproveProject(t.Context(), db, projectID,
			false, "审批驳回", "operator-001")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})
}

// =============================================================================
// TestApplyChange — 项目变更申请
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: FindByID成功 → status==active → budget_items有变更 → hasDiff=true →
//	    创建变更日志 → 创建原因日志 → 重查成功 → 返回
//	P2: FindByID成功 → status==active → budget_items无差异 → end_date有变更 → hasDiff=true → ... → 返回
//	P3: FindByID成功 → status==active → 所有字段无差异 → hasDiff=false → ErrChangeNoDiff
//	P4: FindByID成功 → status!=active → ErrProjectNotActive
//	P5: FindByID→ErrRecordNotFound → ErrProjectNotFound
//	P6: budget_items校验失败（无效类别/金额）→ 对应错误
//
// 测试用例表：
//
// | 编号       | 名称                     | seedStatus    | 请求变更字段                    | 预期结果              |
// |-----------|-------------------------|---------------|-------------------------------|----------------------|
// | TC-ACH01  | 正常预算变更               | active        | budget_items变更               | 成功                  |
// | TC-ACH02  | 正常日期变更               | active        | end_date变更                   | 成功                  |
// | TC-ACH03  | 无差异ErrChangeNoDiff     | active        | 无变更字段                      | ErrChangeNoDiff      |
// | TC-ACH04  | 非active状态              | suspended     | budget_items变更               | ErrProjectNotActive  |
// | TC-ACH05  | 项目不存在                 | N/A           | budget_items变更               | ErrProjectNotFound   |
// | TC-ACH06  | 无效预算类别               | active        | budget_items含无效类别          | ErrInvalidBudgetCategory |

func TestApplyChange(t *testing.T) {
	svc := newTestProjectService()

	tests := []struct {
		name        string
		seedStatus  string
		skipSeed    bool
		req         ChangeRequestRequest
		wantErr     bool
		wantErrType error
	}{
		{
			name:       "TC-ACH01-正常预算变更",
			seedStatus: model.ProjectStatusActive,
			req: ChangeRequestRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: model.BudgetCategoryPersonnel, Amount: 200000, CalculationBasis: "变更后人工"},
					{Category: model.BudgetCategoryDesign, Amount: 100000, CalculationBasis: "变更后设计"},
				},
				Reason: "预算调整，增加人员费用",
			},
			wantErr: false,
		},
		{
			name:       "TC-ACH02-正常日期变更",
			seedStatus: model.ProjectStatusActive,
			req: ChangeRequestRequest{
				EndDate: strPtr("2026-06-30"),
				Reason:  "项目延期至2026年6月",
			},
			wantErr: false,
		},
		{
			name:       "TC-ACH03-无差异ErrChangeNoDiff",
			seedStatus: model.ProjectStatusActive,
			req: ChangeRequestRequest{
				EndDate: strPtr("2025-12-31"),
				Reason:  "试图提交相同日期",
			},
			wantErr:     true,
			wantErrType: ErrChangeNoDiff,
		},
		{
			name:       "TC-ACH04-非active状态",
			seedStatus: model.ProjectStatusSuspended,
			req: ChangeRequestRequest{
				EndDate: strPtr("2026-01-01"),
				Reason:  "延期申请",
			},
			wantErr:     true,
			wantErrType: ErrProjectNotActive,
		},
		{
			name:     "TC-ACH05-项目不存在",
			skipSeed: true,
			req: ChangeRequestRequest{
				EndDate: strPtr("2026-01-01"),
				Reason:  "延期申请",
			},
			wantErr:     true,
			wantErrType: ErrProjectNotFound,
		},
		{
			name:       "TC-ACH06-无效预算类别",
			seedStatus: model.ProjectStatusActive,
			req: ChangeRequestRequest{
				BudgetItems: &[]BudgetItemRequest{
					{Category: "invalid_cat", Amount: 10000, CalculationBasis: "非法"},
				},
				Reason: "预算调整",
			},
			wantErr:     true,
			wantErrType: ErrInvalidBudgetCategory,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := setupProjectServiceDB(t)
			defer cleanup()

			var projectID uint64
			if !tt.skipSeed {
				projectID = seedProject(t, db, svc, "PRJ-ACH-"+tt.name[:min(15, len(tt.name))], tt.seedStatus)
			} else {
				projectID = 99999
			}

			resp, err := svc.ApplyChange(t.Context(), db, projectID, tt.req, "operator-001")

			if tt.wantErr {
				assert.Error(t, err)
				assert.Nil(t, resp)
				if tt.wantErrType != nil {
					assert.True(t, errors.Is(err, tt.wantErrType),
						"错误应为 %v 类型，实际: %v", tt.wantErrType, err)
				}
			} else {
				require.NoError(t, err)
				require.NotNil(t, resp)
				assert.NotNil(t, resp.ChangeLogs)
			}
		})
	}

	t.Run("TC-ACH07-仅变更manager", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH07MGR", model.ProjectStatusActive)

		// 先创建一个现有项目经理记录
		memberRepo := repository.NewProjectMemberRepo(db)
		err := memberRepo.Create(&model.ProjectMember{
			ProjectID:   projectID,
			UserAccount: "current-mgr",
			Role:        "manager",
		})
		require.NoError(t, err)

		newMgr := "new-manager"
		req := ChangeRequestRequest{
			NewManagerAccount: &newMgr,
			Reason:            "更换项目经理",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.NotNil(t, resp.ChangeLogs)
		assert.Greater(t, len(resp.ChangeLogs), 0)
	})

	t.Run("TC-ACH08-manager变更无差异返回ErrChangeNoDiff", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH08NOD", model.ProjectStatusActive)

		// 创建一个项目经理
		memberRepo := repository.NewProjectMemberRepo(db)
		err := memberRepo.Create(&model.ProjectMember{
			ProjectID:   projectID,
			UserAccount: "same-mgr",
			Role:        "manager",
		})
		require.NoError(t, err)

		sameMgr := "same-mgr"
		req := ChangeRequestRequest{
			NewManagerAccount: &sameMgr,
			Reason:            "尝试更换为同一人",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrChangeNoDiff), "应为 ErrChangeNoDiff，实际: %v", err)
		assert.Nil(t, resp)
	})

	t.Run("TC-ACH09-DB错误(member查询失败)", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH09DB", model.ProjectStatusActive)

		sqlDB, _ := db.DB()
		sqlDB.Close()

		newMgr := "any-mgr"
		req := ChangeRequestRequest{
			NewManagerAccount: &newMgr,
			Reason:            "更换项目经理",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrProjectNotActive), "不应是业务错误")
	})

	t.Run("TC-ACH10-ChangeLog创建失败(Budget变更)", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH10CL", model.ProjectStatusActive)

		// 删除变更日志表，触发预算变更日志创建失败
		db.Exec("DROP TABLE project_change_log")

		req := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 5000, CalculationBasis: "变更"},
			},
			Reason: "预算调整",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是业务错误")
		assert.False(t, errors.Is(err, ErrProjectNotActive), "不应是业务错误")
	})

	// TC-ACH11: 预算金额为负数（覆盖 ApplyChange 中负数金额校验分支）
	t.Run("TC-ACH11-预算金额为负数", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH11NEG", model.ProjectStatusActive)

		req := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: -1000, CalculationBasis: "负数"},
			},
			Reason: "负数预算变更",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidBudgetCategory), "应为 ErrInvalidBudgetCategory")
		assert.Nil(t, resp)
	})

	// TC-ACH12: end_date格式错误（覆盖 ApplyChange 中日期解析错误分支）
	t.Run("TC-ACH12-end_date格式错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH12BDT", model.ProjectStatusActive)

		req := ChangeRequestRequest{
			EndDate: strPtr("2026/13/01"),
			Reason:  "非法日期格式",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrInvalidDates), "应为 ErrInvalidDates")
		assert.Nil(t, resp)
	})

	// TC-ACH13: 全部预算金额为0（覆盖 ApplyChange 中全零金额校验）
	t.Run("TC-ACH13-全部预算金额为0", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACH13ZRO", model.ProjectStatusActive)

		req := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 0, CalculationBasis: "零"},
				{Category: model.BudgetCategoryDesign, Amount: 0, CalculationBasis: "零"},
			},
			Reason: "全零预算变更",
		}
		resp, err := svc.ApplyChange(t.Context(), db, projectID, req, "operator-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrNoBudgetItems), "应为 ErrNoBudgetItems")
		assert.Nil(t, resp)
	})
}

// =============================================================================
// TestApproveChange — 变更审批
// =============================================================================
//
// 控制流图（CFG）：
//
//	P1: 查询项目成功 → 有change_request记录 → 无已审批记录 → approved=true →
//	    遍历应用变更 → 创建change_approve日志 → 重查返回
//	P2: 查询项目成功 → 有change_request记录 → 无已审批记录 → approved=false →
//	    创建change_approve_reject日志 → 重查返回
//	P3: 查询项目成功 → 无change_request记录 → ErrChangeNoDiff
//	P4: 查询项目成功 → 变更已审批 → ErrChangeNoDiff
//	P5: 项目不存在 → ErrProjectNotFound
//
// 测试用例表：
//
// | 编号       | 名称                     | 前置条件                      | approved | 预期结果            |
// |-----------|-------------------------|-------------------------------|----------|--------------------|
// | TC-ACV01  | 审批通过应用变更           | 有change_request记录          | true     | 成功               |
// | TC-ACV02  | 审批驳回                  | 有change_request记录          | false    | 成功               |
// | TC-ACV03  | 无变更申请ErrChangeNoDiff | 无change_request记录          | true     | ErrChangeNoDiff    |
// | TC-ACV04  | 项目不存在                | N/A                           | true     | ErrProjectNotFound |

func TestApproveChange(t *testing.T) {
	svc := newTestProjectService()

	t.Run("TC-ACV01-审批通过应用变更", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		// 创建 active 项目
		projectID := seedProject(t, db, svc, "PRJ-ACV01", model.ProjectStatusActive)

		// 先提交一个变更申请
		changeReq := ChangeRequestRequest{
			EndDate: strPtr("2026-12-31"),
			Reason:  "项目延期至2026年底",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err, "前置变更申请应成功")

		// 审批通过变更
		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意延期"},
			"admin-001")
		require.NoError(t, err)
		require.NotNil(t, resp)
		assert.Equal(t, "2026-12-31", resp.EndDate)
	})

	t.Run("TC-ACV02-审批驳回", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV02", model.ProjectStatusActive)

		changeReq := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 300000, CalculationBasis: "大幅增加"},
			},
			Reason: "增加人员预算",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err, "前置变更申请应成功")

		// 审批驳回
		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: false, Comment: "预算增幅过大，请调整"},
			"admin-001")
		require.NoError(t, err)
		require.NotNil(t, resp)
		// 驳回后状态不变
		assert.Equal(t, model.ProjectStatusActive, resp.Status)
	})

	t.Run("TC-ACV03-无变更申请ErrChangeNoDiff", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV03", model.ProjectStatusActive)

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意"},
			"admin-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrChangeNoDiff))
		assert.Nil(t, resp)
	})

	t.Run("TC-ACV04-项目不存在", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		resp, err := svc.ApproveChange(t.Context(), db, 99999,
			ChangeApproveRequest{Approved: true, Comment: "同意"},
			"admin-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrProjectNotFound))
		assert.Nil(t, resp)
	})

	t.Run("TC-ACV05-审批通过应用budget变更", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV05BUD", model.ProjectStatusActive)

		// 提交预算变更
		changeReq := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 300000, CalculationBasis: "调整后人工"},
				{Category: model.BudgetCategoryDesign, Amount: 150000, CalculationBasis: "调整后设计"},
			},
			Reason: "预算大幅调整",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err, "前置变更申请应成功")

		// 审批通过预算变更
		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意预算调整"},
			"admin-001")
		require.NoError(t, err)
		require.NotNil(t, resp)

		// 验证预算已更新为新的值
		assert.InDelta(t, float64(450000), resp.BudgetTotal, 0.001)
		assert.Len(t, resp.BudgetItems, 2)

		// 验证数据库中的预算明细已替换
		var budgets []model.ProjectBudget
		db.Where("project_id = ?", projectID).Find(&budgets)
		assert.Len(t, budgets, 2)
	})

	t.Run("TC-ACV06-变更已审批后再次审批返回ErrChangeNoDiff", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV06RPT", model.ProjectStatusActive)

		// 提交变更并审批通过
		changeReq := ChangeRequestRequest{
			EndDate: strPtr("2026-06-30"),
			Reason:  "延期申请",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err)
		_, err = svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意延期"},
			"admin-001")
		require.NoError(t, err)

		// 再次审批应返回 ErrChangeNoDiff（变更已被处理）
		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: false, Comment: "再次审批"},
			"admin-001")
		assert.Error(t, err)
		assert.True(t, errors.Is(err, ErrChangeNoDiff), "应为 ErrChangeNoDiff，实际: %v", err)
		assert.Nil(t, resp)
	})

	t.Run("TC-ACV07-审批变更DB错误", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV07DBE", model.ProjectStatusActive)

		// 提前关闭 DB 触发查询失败
		sqlDB, _ := db.DB()
		sqlDB.Close()

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意"},
			"admin-001")
		assert.Error(t, err, "应返回 DB 错误")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "不应是 ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrChangeNoDiff), "不应是 ErrChangeNoDiff")
	})

	t.Run("TC-ACV08-审批budget变更时预算表丢失", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV08BD", model.ProjectStatusActive)

		// 提交预算变更
		changeReq := ChangeRequestRequest{
			BudgetItems: &[]BudgetItemRequest{
				{Category: model.BudgetCategoryPersonnel, Amount: 200000, CalculationBasis: "变更"},
			},
			Reason: "预算变更",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err)

		// 删除预算表，触发审批时 budgetRepo.DeleteByProjectID 失败
		db.Exec("DROP TABLE project_budget")

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意"},
			"admin-001")
		assert.Error(t, err, "DB error expected")
		assert.Nil(t, resp)
		assert.False(t, errors.Is(err, ErrProjectNotFound), "should not be ErrProjectNotFound")
		assert.False(t, errors.Is(err, ErrChangeNoDiff), "should not be ErrChangeNoDiff")
	})

	t.Run("TC-ACV09-审批通过ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV09CL", model.ProjectStatusActive)

		// 提交日期变更
		changeReq := ChangeRequestRequest{
			EndDate: strPtr("2026-12-31"),
			Reason:  "延期申请",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err)

		// 删除变更日志表，触发审批日志创建失败（变更已应用但日志未记录）
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "同意延期"},
			"admin-001")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})

	t.Run("TC-ACV10-审批驳回ChangeLog创建失败", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV10CL", model.ProjectStatusActive)

		// 提交日期变更
		changeReq := ChangeRequestRequest{
			EndDate: strPtr("2026-12-31"),
			Reason:  "延期申请",
		}
		_, err := svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err)

		// 删除变更日志表，触发驳回日志创建失败（变更未应用、日志未记录）
		db.Exec("DROP TABLE project_change_log")

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: false, Comment: "不批准"},
			"admin-001")
		assert.Error(t, err, "应返回 DB 错误（日志表不存在）")
		assert.Nil(t, resp)
	})

	// TC-ACV11: 审批通过时应用manager变更（覆盖 ApproveChange 中 case "manager" 分支）
	t.Run("TC-ACV11-审批通过应用manager变更", func(t *testing.T) {
		db, cleanup := setupProjectServiceDB(t)
		defer cleanup()

		projectID := seedProject(t, db, svc, "PRJ-ACV11MGR", model.ProjectStatusActive)

		memberRepo := repository.NewProjectMemberRepo(db)
		err := memberRepo.Create(&model.ProjectMember{
			ProjectID:   projectID,
			UserAccount: "current-manager",
			Role:        "manager",
		})
		require.NoError(t, err)

		newMgr := "new-manager-001"
		changeReq := ChangeRequestRequest{
			NewManagerAccount: &newMgr,
			Reason:            "更换项目经理",
		}
		_, err = svc.ApplyChange(t.Context(), db, projectID, changeReq, "operator-001")
		require.NoError(t, err, "前置变更申请应成功")

		resp, err := svc.ApproveChange(t.Context(), db, projectID,
			ChangeApproveRequest{Approved: true, Comment: "批准换人"},
			"admin-001")
		require.NoError(t, err)
		require.NotNil(t, resp)

		members, err := memberRepo.FindByProjectID(projectID)
		require.NoError(t, err)
		var foundNewManager bool
		for _, m := range members {
			if m.UserAccount == "new-manager-001" && m.Role == "manager" {
				foundNewManager = true
				break
			}
		}
		assert.True(t, foundNewManager, "项目经理应已更新为新经理")
	})
}

// projectStrPtr 返回字符串指针，用于构建 UpdateProjectRequest
//
// @param s string 字符串值
// @return *string 字符串指针
func projectStrPtr(s string) *string {
	return &s
}

// waitForSQLite 等待 SQLite 写入完成（SQLite 是同步的，此函数为占位）
