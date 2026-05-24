// 路由注册
//
// 功能描述：按三级路由分组注册（公开 / 平台 / 租户），绑定中间件链
// 作者：易研智云团队
// 使用场景：main.go 启动时调用
package router

import (
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yiyan-backend/config"
	"yiyan-backend/internal/handler"
	"yiyan-backend/internal/middleware"
	"yiyan-backend/internal/repository"
	"yiyan-backend/internal/service"
)

// RegisterRoutes 注册全部路由
//
// @param r *gin.Engine Gin 引擎实例
// @param jwtSecret string JWT 签名密钥
// @param expireHours int Token 过期时间（小时）
// @param wecomCfg config.WeComConfig 企业微信配置
// @param db *gorm.DB 数据库实例（用于初始化 Casbin Enforcer）
// @param uploadDir string 附件上传根目录
// @param maxSizeMB int64 单文件最大大小（MB）
// @return error 路由注册或 Casbin 初始化失败时返回错误
func RegisterRoutes(r *gin.Engine, jwtSecret string, expireHours int, wecomCfg config.WeComConfig, db *gorm.DB, uploadDir string, maxSizeMB int64) error {
	slog.Info("开始注册路由")

	// 初始化认证服务（供公开路由和租户路由共用）
	loginAttemptRepo := repository.NewLoginAttemptRepo(db)
	wecomBindingRepo := repository.NewWecomBindingRepo(db)
	authSvc := service.NewAuthService(db, jwtSecret, expireHours, wecomCfg, loginAttemptRepo, wecomBindingRepo)

	// 健康检查端点（无需认证）
	r.GET("/api/v1/health", handler.HealthCheck)

	api := r.Group("/api/v1")
	{
		// 公开路由 — 无需认证
		public := api.Group("")
		{
			auth := public.Group("/auth")
			{
				auth.POST("/login", handler.Login(authSvc))
				auth.POST("/login/wecom", handler.LoginWeCom(authSvc))
				auth.GET("/wecom/callback", handler.WeComCallback(authSvc))
			}
		}

		// 平台路由 — 仅 R0 服务商
		platformSvc := service.NewPlatformService(db)
		platform := api.Group("/platform")
		platform.Use(middleware.AuthMiddleware(jwtSecret))
		platform.Use(middleware.LevelMiddleware())
		{
			platform.POST("/enterprises", handler.CreateEnterprise(platformSvc))
			platform.GET("/enterprises", handler.ListEnterprises(platformSvc))
			platform.GET("/enterprises/:id", handler.GetEnterprise(platformSvc))
			platform.PUT("/enterprises/:id/status", handler.UpdateEnterpriseStatus(platformSvc))
			platform.GET("/monitor", handler.PlatformMonitor(platformSvc))
			platform.PUT("/config", handler.UpdatePlatformConfig(platformSvc))
		}

		// 初始化 Casbin 执行器（在路由注册时完成预加载，确保中间件使用时已就绪）
		enf := middleware.NewEnforcerFactory(db)
		if _, err := enf.GetEnforcer(); err != nil {
			return fmt.Errorf("casbin Enforcer 初始化失败: %w", err)
		}
		slog.Info("Casbin 权限引擎初始化完成")

		// 初始化用户管理服务
		userSvc := service.NewUserService(db)

		// 初始化项目管理服务
		projectSvc := service.NewProjectService()

		// 租户路由 — R1-R9
		tenant := api.Group("")
		tenant.Use(middleware.AuthMiddleware(jwtSecret))
		tenant.Use(middleware.LevelMiddleware())
		tenant.Use(middleware.TenantMiddleware(db))
		tenant.Use(middleware.RBACMiddleware(enf))
		{
			// F0 认证
			tenant.PUT("/auth/password", handler.ChangePassword(authSvc))
			tenant.GET("/auth/profile", handler.GetProfile(authSvc))

			// 消息通知
			tenant.GET("/notifications", handler.ListNotifications)
			tenant.PUT("/notifications/:id/read", handler.MarkNotificationRead)

			// F1 项目管理
			tenant.POST("/projects", handler.CreateProject(projectSvc))
			tenant.GET("/projects", handler.ListProjects(projectSvc))
			tenant.GET("/projects/:project_id", handler.GetProject(projectSvc))
			tenant.PUT("/projects/:project_id", handler.UpdateProject(projectSvc))
			tenant.PUT("/projects/:project_id/approve", handler.ApproveProject(projectSvc))
			tenant.PUT("/projects/:project_id/suspend", handler.SuspendProject(projectSvc))
			tenant.PUT("/projects/:project_id/resume", handler.ResumeProject(projectSvc))
			tenant.PUT("/projects/:project_id/apply-complete", handler.CompleteProject(projectSvc, uploadDir, maxSizeMB))
			tenant.PUT("/projects/:project_id/accept", handler.AcceptProject(projectSvc))
			tenant.PUT("/projects/:project_id/change-request", handler.ChangeProject(projectSvc))
			tenant.PUT("/projects/:project_id/change-request-approve", handler.ChangeApproveProject(projectSvc))
			tenant.POST("/projects/:project_id/attachment", handler.UploadAttachment(projectSvc, uploadDir, maxSizeMB))
			tenant.GET("/projects/:project_id/attachments/:attachment_id/download", handler.DownloadAttachment(projectSvc))

			// F2 工时管理
			tenant.POST("/timesheets", handler.CreateTimesheet)
			tenant.POST("/timesheets/batch", handler.BatchCreateTimesheet)
			tenant.GET("/timesheets", handler.ListTimesheets)
			tenant.GET("/timesheets/:id", handler.GetTimesheet)
			tenant.PUT("/timesheets/:id", handler.UpdateTimesheet)
			tenant.PUT("/timesheets/:id/submit", handler.SubmitTimesheet)
			tenant.PUT("/timesheets/:id/approve", handler.ApproveTimesheet)
			tenant.PUT("/timesheets/:id/reject", handler.RejectTimesheet)
			tenant.PUT("/timesheets/:id/withdraw", handler.WithdrawTimesheet)
			tenant.GET("/timesheets/statistics", handler.StatisticsTimesheet)
			tenant.POST("/timesheets/import", handler.ImportTimesheet)

			// F3 费用归集
			tenant.POST("/expenses/collect", handler.CollectExpenses)
			tenant.POST("/expenses/manual", handler.CreateManualExpense)
			tenant.POST("/expenses/allocate", handler.AllocateExpenses)
			tenant.POST("/expenses/confirm", handler.ConfirmExpenses)
			tenant.GET("/expenses/drafts", handler.ListExpenseDrafts)
			tenant.GET("/expenses/detail", handler.ListExpenseDetail)
			tenant.POST("/expenses/monthly-salary", handler.CreateMonthlySalary)
			tenant.PUT("/expenses/monthly-salary/:id", handler.UpdateMonthlySalary)
			tenant.GET("/expenses/monthly-salary", handler.ListMonthlySalary)
			tenant.POST("/expenses/sales-revenue", handler.CreateSalesRevenue)

			// F4 辅助账
			tenant.POST("/ledgers/generate", handler.GenerateLedger)
			tenant.GET("/ledgers", handler.ListLedgers)
			tenant.GET("/ledgers/:id", handler.GetLedger)
			tenant.POST("/ledgers/:id/reconcile", handler.ReconcileLedger)
			tenant.POST("/ledgers/:id/export", handler.ExportLedger)
			tenant.GET("/exports", handler.ListExports)

			// F5 物料资产
			tenant.GET("/materials/catalog", handler.ListMaterialCatalog)
			tenant.POST("/materials/catalog", handler.CreateMaterialCatalog)
			tenant.PUT("/materials/catalog/:sku", handler.UpdateMaterialCatalog)
			tenant.POST("/materials/requisitions", handler.CreateMaterialRequisition)
			tenant.GET("/materials/requisitions", handler.ListMaterialRequisitions)
			tenant.PUT("/materials/requisitions/:id/approve", handler.ApproveMaterialRequisition)
			tenant.POST("/materials/requisitions/:id/issue", handler.IssueMaterial)
			tenant.POST("/materials/returns", handler.CreateMaterialReturn)
			tenant.POST("/materials/import", handler.ImportMaterialRequisition)
			tenant.POST("/materials/equipment-usage", handler.CreateEquipmentUsage)
			tenant.POST("/materials/equipment-usage/import", handler.ImportEquipmentUsage)
			tenant.GET("/materials/assets", handler.ListAssets)
			tenant.POST("/materials/assets", handler.CreateAsset)
			tenant.POST("/materials/intangible", handler.CreateIntangibleAsset)
			tenant.GET("/materials/intangible", handler.ListIntangibleAssets)

			// F6 驾驶舱
			tenant.GET("/dashboard/indicators", handler.GetDashboardIndicators)
			tenant.GET("/dashboard/alerts", handler.ListAlerts)
			tenant.GET("/dashboard/budget-detail", handler.GetBudgetDetail)
			tenant.GET("/dashboard/trend", handler.GetTrend)

			// F7 系统管理
			tenant.GET("/admin/users", handler.ListUsers(userSvc))
			tenant.POST("/admin/users", handler.CreateUser(userSvc))
			tenant.PUT("/admin/users/:account", handler.UpdateUser(userSvc))
			tenant.PUT("/admin/users/:account/disable", handler.DisableUser(userSvc))
			tenant.GET("/admin/roles", handler.ListRoles)
			tenant.PUT("/admin/roles", handler.UpdateRoles)
			tenant.GET("/admin/departments", handler.ListDepartments)
			tenant.POST("/admin/departments", handler.CreateDepartment)
			tenant.PUT("/admin/departments/:id", handler.UpdateDepartment)
			tenant.GET("/admin/approval-flow", handler.GetApprovalFlow)
			tenant.PUT("/admin/approval-flow", handler.UpdateApprovalFlow)
			tenant.GET("/admin/subjects", handler.ListSubjects)
			tenant.PUT("/admin/subjects", handler.UpdateSubjects)
			tenant.GET("/admin/audit-logs", handler.ListAuditLogs)
			tenant.GET("/admin/api-config", handler.GetAPIConfig)
			tenant.PUT("/admin/api-config", handler.UpdateAPIConfig)

			// F8 托管模式
			tenant.GET("/hosted/clients", handler.ListHostedClients)
			tenant.POST("/hosted/clients/:id/switch", handler.SwitchHostedClient)
			tenant.POST("/hosted/submit", handler.SubmitHostedOperation)
			tenant.POST("/hosted/complete", handler.CompleteHostedOperation)
			tenant.GET("/hosted/logs", handler.ListHostedLogs)
			tenant.GET("/hosted/daily-report", handler.GetHostedDailyReport)
		}
	}

	slog.Info("路由注册完成")
	return nil
}
