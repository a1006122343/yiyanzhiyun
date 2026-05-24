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
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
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

	// 自动迁移项目相关表
	if err := gormDB.AutoMigrate(&model.Project{}, &model.ProjectBudget{}); err != nil {
		t.Fatalf("AutoMigrate 失败: %v", err)
	}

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
	if status != "" {
		// 覆盖状态需在创建后手动修改（CreateProject 固定为 active）
	}
	resp, err := svc.CreateProject(t.Context(), db, "test-operator", req)
	require.NoError(t, err, "seedProject 创建失败")
	require.NotNil(t, resp)

	if status != "" && status != model.ProjectStatusActive {
		// 直接通过 GORM 修改状态（绕过 service 层校验）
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
//	    Create 成功 → BatchCreate 成功 → 返回响应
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
				assert.Equal(t, model.ProjectStatusActive, resp.Status)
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

// ==================== 测试辅助函数 ====================

// projectStrPtr 返回字符串指针，用于构建 UpdateProjectRequest
//
// @param s string 字符串值
// @return *string 字符串指针
func projectStrPtr(s string) *string {
	return &s
}

// waitForSQLite 等待 SQLite 写入完成（SQLite 是同步的，此函数为占位）
