// 全路由桩函数集成测试
//
// 功能描述：注册全部 API 路由并对所有未实现的桩函数端点发起 HTTP 请求，
// 验证每个端点返回 200 + code=9999 + "功能尚未实现"。
// 确保集成测试覆盖率达标。
//
// 作者：易研智云团队
//
// 测试方法：三明治集成测试
//
//	上层（Driver）：httptest 发送 HTTP 请求到完整路由引擎
//	目标层：全部 Handler 桩函数
//	底层（Stub）：无（桩函数不依赖 DB）
package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// setupFullIntegrationRouter 创建包含全部 API 路由的 Gin 引擎
//
// 功能描述：模拟 router.go 的完整路由注册，包含公开路由、平台路由和租户路由组。
// 简化中间件为直接注入上下文值，使集成测试可以独立验证每个端点。
func setupFullIntegrationRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// 统一注入身份上下文（模拟 AuthMiddleware + LevelMiddleware + TenantMiddleware 完成校验）
	r.Use(func(c *gin.Context) {
		c.Set("user_id", "admin-001")
		c.Set("role", "R0")
		c.Set("level", "platform")
		c.Set("enterprise_id", "ent001")
		c.Next()
	})

	// 桩 PlatformService（为平台路由提供依赖，其余路由不依赖 Service）
	// 使用 nil DB 的 service 仅用于注册路由，不会被实际调用到需要 DB 的逻辑（参数校验阻断）
	svc := service.NewPlatformService(nil)

	api := r.Group("/api/v1")
	{
		// --- 公开路由 ---
		auth := api.Group("/auth")
		{
			auth.POST("/login", Login)
			auth.POST("/login/wecom", LoginWeCom)
			auth.GET("/wecom/callback", WeComCallback)
		}

		// --- 平台路由 ---
		platform := api.Group("/platform")
		{
			platform.POST("/enterprises", CreateEnterprise(svc))
			platform.GET("/enterprises", ListEnterprises(svc))
			platform.GET("/enterprises/:id", GetEnterprise(svc))
			platform.PUT("/enterprises/:id/status", UpdateEnterpriseStatus(svc))
			platform.GET("/monitor", PlatformMonitor(svc))
			platform.PUT("/config", UpdatePlatformConfig(svc))
		}

		// --- 租户路由 ---
		tenant := api.Group("")
		{
			tenant.PUT("/auth/password", ChangePassword)

			tenant.GET("/notifications", ListNotifications)
			tenant.PUT("/notifications/:id/read", MarkNotificationRead)

			// F1 项目管理
			tenant.POST("/projects", CreateProject)
			tenant.GET("/projects", ListProjects)
			tenant.GET("/projects/:code", GetProject)
			tenant.PUT("/projects/:code", UpdateProject)
			tenant.POST("/projects/:code/approve", ApproveProject)
			tenant.POST("/projects/:code/suspend", SuspendProject)
			tenant.POST("/projects/:code/resume", ResumeProject)
			tenant.POST("/projects/:code/complete", CompleteProject)
			tenant.POST("/projects/:code/accept", AcceptProject)
			tenant.POST("/projects/:code/change", ChangeProject)
			tenant.POST("/projects/:code/attachment", UploadAttachment)

			// F2 工时管理
			tenant.POST("/timesheets", CreateTimesheet)
			tenant.POST("/timesheets/batch", BatchCreateTimesheet)
			tenant.GET("/timesheets", ListTimesheets)
			tenant.GET("/timesheets/:id", GetTimesheet)
			tenant.PUT("/timesheets/:id", UpdateTimesheet)
			tenant.PUT("/timesheets/:id/submit", SubmitTimesheet)
			tenant.PUT("/timesheets/:id/approve", ApproveTimesheet)
			tenant.PUT("/timesheets/:id/reject", RejectTimesheet)
			tenant.PUT("/timesheets/:id/withdraw", WithdrawTimesheet)
			tenant.GET("/timesheets/statistics", StatisticsTimesheet)
			tenant.POST("/timesheets/import", ImportTimesheet)

			// F3 费用归集
			tenant.POST("/expenses/collect", CollectExpenses)
			tenant.POST("/expenses/manual", CreateManualExpense)
			tenant.POST("/expenses/allocate", AllocateExpenses)
			tenant.POST("/expenses/confirm", ConfirmExpenses)
			tenant.GET("/expenses/drafts", ListExpenseDrafts)
			tenant.GET("/expenses/detail", ListExpenseDetail)
			tenant.POST("/expenses/monthly-salary", CreateMonthlySalary)
			tenant.PUT("/expenses/monthly-salary/:id", UpdateMonthlySalary)
			tenant.GET("/expenses/monthly-salary", ListMonthlySalary)
			tenant.POST("/expenses/sales-revenue", CreateSalesRevenue)

			// F4 辅助账
			tenant.POST("/ledgers/generate", GenerateLedger)
			tenant.GET("/ledgers", ListLedgers)
			tenant.GET("/ledgers/:id", GetLedger)
			tenant.POST("/ledgers/:id/reconcile", ReconcileLedger)
			tenant.POST("/ledgers/:id/export", ExportLedger)
			tenant.GET("/exports", ListExports)

			// F5 物料资产
			tenant.GET("/materials/catalog", ListMaterialCatalog)
			tenant.POST("/materials/catalog", CreateMaterialCatalog)
			tenant.PUT("/materials/catalog/:sku", UpdateMaterialCatalog)
			tenant.POST("/materials/requisitions", CreateMaterialRequisition)
			tenant.GET("/materials/requisitions", ListMaterialRequisitions)
			tenant.PUT("/materials/requisitions/:id/approve", ApproveMaterialRequisition)
			tenant.POST("/materials/requisitions/:id/issue", IssueMaterial)
			tenant.POST("/materials/returns", CreateMaterialReturn)
			tenant.POST("/materials/import", ImportMaterialRequisition)
			tenant.POST("/materials/equipment-usage", CreateEquipmentUsage)
			tenant.POST("/materials/equipment-usage/import", ImportEquipmentUsage)
			tenant.GET("/materials/assets", ListAssets)
			tenant.POST("/materials/assets", CreateAsset)
			tenant.POST("/materials/intangible", CreateIntangibleAsset)
			tenant.GET("/materials/intangible", ListIntangibleAssets)

			// F6 驾驶舱
			tenant.GET("/dashboard/indicators", GetDashboardIndicators)
			tenant.GET("/dashboard/alerts", ListAlerts)
			tenant.GET("/dashboard/budget-detail", GetBudgetDetail)
			tenant.GET("/dashboard/trend", GetTrend)

			// F7 系统管理
			tenant.GET("/admin/users", ListUsers)
			tenant.POST("/admin/users", CreateUser)
			tenant.PUT("/admin/users/:account", UpdateUser)
			tenant.PUT("/admin/users/:account/disable", DisableUser)
			tenant.GET("/admin/roles", ListRoles)
			tenant.PUT("/admin/roles", UpdateRoles)
			tenant.GET("/admin/departments", ListDepartments)
			tenant.POST("/admin/departments", CreateDepartment)
			tenant.PUT("/admin/departments/:id", UpdateDepartment)
			tenant.GET("/admin/approval-flow", GetApprovalFlow)
			tenant.PUT("/admin/approval-flow", UpdateApprovalFlow)
			tenant.GET("/admin/subjects", ListSubjects)
			tenant.PUT("/admin/subjects", UpdateSubjects)
			tenant.GET("/admin/audit-logs", ListAuditLogs)
			tenant.GET("/admin/api-config", GetAPIConfig)
			tenant.PUT("/admin/api-config", UpdateAPIConfig)

			// F8 托管模式
			tenant.GET("/hosted/clients", ListHostedClients)
			tenant.POST("/hosted/clients/:id/switch", SwitchHostedClient)
			tenant.POST("/hosted/submit", SubmitHostedOperation)
			tenant.POST("/hosted/complete", CompleteHostedOperation)
			tenant.GET("/hosted/logs", ListHostedLogs)
			tenant.GET("/hosted/daily-report", GetHostedDailyReport)
		}
	}

	return r
}

// =============================================================================
// stubEndpoint 定义单个桩端点的测试参数
// =============================================================================

type stubEndpoint struct {
	method string
	path   string
}

// testAllStubEndpoints 对一批桩端点发起请求，验证全部返回 code=9999 + "功能尚未实现"
func testAllStubEndpoints(t *testing.T, endpoints []stubEndpoint) {
	t.Helper()
	r := setupFullIntegrationRouter()

	for _, ep := range endpoints {
		t.Run(ep.method+" "+ep.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(ep.method, "/api/v1"+ep.path, nil)
			r.ServeHTTP(w, req)

			assert.Equal(t, http.StatusOK, w.Code,
				"[%s %s] HTTP 状态码 = %d, 期望 %d", ep.method, ep.path, w.Code, http.StatusOK)

			var resp model.Response
			err := json.Unmarshal(w.Body.Bytes(), &resp)
			require.NoError(t, err, "[%s %s] JSON 解析失败", ep.method, ep.path)

			assert.Equal(t, model.ErrCodeNotImplemented, resp.Code,
				"[%s %s] code = %d, 期望 %d", ep.method, ep.path, resp.Code, model.ErrCodeNotImplemented)
			assert.Equal(t, "功能尚未实现", resp.Message,
				"[%s %s] message = %q", ep.method, ep.path, resp.Message)
		})
	}
}

// =============================================================================
// 公开路由集成测试（auth）
// =============================================================================

func TestAuthEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"POST", "/auth/login"},
		{"POST", "/auth/login/wecom"},
		{"GET", "/auth/wecom/callback"},
	})
}

// =============================================================================
// 租户路由集成测试 — 各功能模块
// =============================================================================

func TestTenantAuthIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"PUT", "/auth/password"},
	})
}

func TestNotificationEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"GET", "/notifications"},
		{"PUT", "/notifications/1/read"},
	})
}

func TestProjectEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"POST", "/projects"},
		{"GET", "/projects"},
		{"GET", "/projects/PRJ001"},
		{"PUT", "/projects/PRJ001"},
		{"POST", "/projects/PRJ001/approve"},
		{"POST", "/projects/PRJ001/suspend"},
		{"POST", "/projects/PRJ001/resume"},
		{"POST", "/projects/PRJ001/complete"},
		{"POST", "/projects/PRJ001/accept"},
		{"POST", "/projects/PRJ001/change"},
		{"POST", "/projects/PRJ001/attachment"},
	})
}

func TestTimesheetEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"POST", "/timesheets"},
		{"POST", "/timesheets/batch"},
		{"GET", "/timesheets"},
		{"GET", "/timesheets/1"},
		{"PUT", "/timesheets/1"},
		{"PUT", "/timesheets/1/submit"},
		{"PUT", "/timesheets/1/approve"},
		{"PUT", "/timesheets/1/reject"},
		{"PUT", "/timesheets/1/withdraw"},
		{"GET", "/timesheets/statistics"},
		{"POST", "/timesheets/import"},
	})
}

func TestExpenseEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"POST", "/expenses/collect"},
		{"POST", "/expenses/manual"},
		{"POST", "/expenses/allocate"},
		{"POST", "/expenses/confirm"},
		{"GET", "/expenses/drafts"},
		{"GET", "/expenses/detail"},
		{"POST", "/expenses/monthly-salary"},
		{"PUT", "/expenses/monthly-salary/1"},
		{"GET", "/expenses/monthly-salary"},
		{"POST", "/expenses/sales-revenue"},
	})
}

func TestLedgerEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"POST", "/ledgers/generate"},
		{"GET", "/ledgers"},
		{"GET", "/ledgers/1"},
		{"POST", "/ledgers/1/reconcile"},
		{"POST", "/ledgers/1/export"},
		{"GET", "/exports"},
	})
}

func TestMaterialEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"GET", "/materials/catalog"},
		{"POST", "/materials/catalog"},
		{"PUT", "/materials/catalog/SKU001"},
		{"POST", "/materials/requisitions"},
		{"GET", "/materials/requisitions"},
		{"PUT", "/materials/requisitions/1/approve"},
		{"POST", "/materials/requisitions/1/issue"},
		{"POST", "/materials/returns"},
		{"POST", "/materials/import"},
		{"POST", "/materials/equipment-usage"},
		{"POST", "/materials/equipment-usage/import"},
		{"GET", "/materials/assets"},
		{"POST", "/materials/assets"},
		{"POST", "/materials/intangible"},
		{"GET", "/materials/intangible"},
	})
}

func TestDashboardEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"GET", "/dashboard/indicators"},
		{"GET", "/dashboard/alerts"},
		{"GET", "/dashboard/budget-detail"},
		{"GET", "/dashboard/trend"},
	})
}

func TestAdminEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"GET", "/admin/users"},
		{"POST", "/admin/users"},
		{"PUT", "/admin/users/u001"},
		{"PUT", "/admin/users/u001/disable"},
		{"GET", "/admin/roles"},
		{"PUT", "/admin/roles"},
		{"GET", "/admin/departments"},
		{"POST", "/admin/departments"},
		{"PUT", "/admin/departments/1"},
		{"GET", "/admin/approval-flow"},
		{"PUT", "/admin/approval-flow"},
		{"GET", "/admin/subjects"},
		{"PUT", "/admin/subjects"},
		{"GET", "/admin/audit-logs"},
		{"GET", "/admin/api-config"},
		{"PUT", "/admin/api-config"},
	})
}

func TestHostedEndpointsIntegration(t *testing.T) {
	testAllStubEndpoints(t, []stubEndpoint{
		{"GET", "/hosted/clients"},
		{"POST", "/hosted/clients/1/switch"},
		{"POST", "/hosted/submit"},
		{"POST", "/hosted/complete"},
		{"GET", "/hosted/logs"},
		{"GET", "/hosted/daily-report"},
	})
}
