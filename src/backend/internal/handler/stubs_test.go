// 桩函数基础测试
//
// 功能描述：对所有 NotImplemented 桩函数进行基础测试，验证返回码 9999 + "功能尚未实现"
// 作者：易研智云团队
// 测试方法：黑盒 — 等价类划分（每个桩函数正常调用验证返回码和消息）
package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/model"
)

// callStubAndAssert 调用桩函数并断言返回 NotImplemented 响应
func callStubAndAssert(t *testing.T, name string, fn func(*gin.Context)) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/test", nil)

	fn(c)

	if w.Code != http.StatusOK {
		t.Errorf("[%s] HTTP 状态码 = %d, 期望 %d", name, w.Code, http.StatusOK)
	}

	var resp model.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("[%s] JSON 解析失败: %v", name, err)
	}
	if resp.Code != model.ErrCodeNotImplemented {
		t.Errorf("[%s] code = %d, 期望 %d", name, resp.Code, model.ErrCodeNotImplemented)
	}
	if resp.Message != "功能尚未实现" {
		t.Errorf("[%s] message = %q, 期望 %q", name, resp.Message, "功能尚未实现")
	}
}

// =============================================================================
// auth.go 桩函数
// =============================================================================

func TestStub_Login(t *testing.T)          { callStubAndAssert(t, "Login", Login) }
func TestStub_LoginWeCom(t *testing.T)     { callStubAndAssert(t, "LoginWeCom", LoginWeCom) }
func TestStub_WeComCallback(t *testing.T)  { callStubAndAssert(t, "WeComCallback", WeComCallback) }
func TestStub_ChangePassword(t *testing.T) { callStubAndAssert(t, "ChangePassword", ChangePassword) }

// =============================================================================
// admin.go 桩函数
// =============================================================================

func TestStub_ListUsers(t *testing.T)       { callStubAndAssert(t, "ListUsers", ListUsers) }
func TestStub_CreateUser(t *testing.T)      { callStubAndAssert(t, "CreateUser", CreateUser) }
func TestStub_UpdateUser(t *testing.T)      { callStubAndAssert(t, "UpdateUser", UpdateUser) }
func TestStub_DisableUser(t *testing.T)     { callStubAndAssert(t, "DisableUser", DisableUser) }
func TestStub_ListRoles(t *testing.T)       { callStubAndAssert(t, "ListRoles", ListRoles) }
func TestStub_UpdateRoles(t *testing.T)     { callStubAndAssert(t, "UpdateRoles", UpdateRoles) }
func TestStub_ListDepartments(t *testing.T) { callStubAndAssert(t, "ListDepartments", ListDepartments) }
func TestStub_CreateDepartment(t *testing.T) {
	callStubAndAssert(t, "CreateDepartment", CreateDepartment)
}
func TestStub_UpdateDepartment(t *testing.T) {
	callStubAndAssert(t, "UpdateDepartment", UpdateDepartment)
}
func TestStub_GetApprovalFlow(t *testing.T) { callStubAndAssert(t, "GetApprovalFlow", GetApprovalFlow) }
func TestStub_UpdateApprovalFlow(t *testing.T) {
	callStubAndAssert(t, "UpdateApprovalFlow", UpdateApprovalFlow)
}
func TestStub_ListSubjects(t *testing.T)    { callStubAndAssert(t, "ListSubjects", ListSubjects) }
func TestStub_UpdateSubjects(t *testing.T)  { callStubAndAssert(t, "UpdateSubjects", UpdateSubjects) }
func TestStub_ListAuditLogs(t *testing.T)   { callStubAndAssert(t, "ListAuditLogs", ListAuditLogs) }
func TestStub_GetAPIConfig(t *testing.T)    { callStubAndAssert(t, "GetAPIConfig", GetAPIConfig) }
func TestStub_UpdateAPIConfig(t *testing.T) { callStubAndAssert(t, "UpdateAPIConfig", UpdateAPIConfig) }

// =============================================================================
// expense.go 桩函数
// =============================================================================

func TestStub_CollectExpenses(t *testing.T) { callStubAndAssert(t, "CollectExpenses", CollectExpenses) }
func TestStub_CreateManualExpense(t *testing.T) {
	callStubAndAssert(t, "CreateManualExpense", CreateManualExpense)
}
func TestStub_AllocateExpenses(t *testing.T) {
	callStubAndAssert(t, "AllocateExpenses", AllocateExpenses)
}
func TestStub_ConfirmExpenses(t *testing.T) { callStubAndAssert(t, "ConfirmExpenses", ConfirmExpenses) }
func TestStub_ListExpenseDrafts(t *testing.T) {
	callStubAndAssert(t, "ListExpenseDrafts", ListExpenseDrafts)
}
func TestStub_ListExpenseDetail(t *testing.T) {
	callStubAndAssert(t, "ListExpenseDetail", ListExpenseDetail)
}
func TestStub_CreateMonthlySalary(t *testing.T) {
	callStubAndAssert(t, "CreateMonthlySalary", CreateMonthlySalary)
}
func TestStub_UpdateMonthlySalary(t *testing.T) {
	callStubAndAssert(t, "UpdateMonthlySalary", UpdateMonthlySalary)
}
func TestStub_ListMonthlySalary(t *testing.T) {
	callStubAndAssert(t, "ListMonthlySalary", ListMonthlySalary)
}
func TestStub_CreateSalesRevenue(t *testing.T) {
	callStubAndAssert(t, "CreateSalesRevenue", CreateSalesRevenue)
}

// =============================================================================
// hosted.go 桩函数
// =============================================================================

func TestStub_ListHostedClients(t *testing.T) {
	callStubAndAssert(t, "ListHostedClients", ListHostedClients)
}
func TestStub_SwitchHostedClient(t *testing.T) {
	callStubAndAssert(t, "SwitchHostedClient", SwitchHostedClient)
}
func TestStub_SubmitHostedOperation(t *testing.T) {
	callStubAndAssert(t, "SubmitHostedOperation", SubmitHostedOperation)
}
func TestStub_CompleteHostedOperation(t *testing.T) {
	callStubAndAssert(t, "CompleteHostedOperation", CompleteHostedOperation)
}
func TestStub_ListHostedLogs(t *testing.T) { callStubAndAssert(t, "ListHostedLogs", ListHostedLogs) }
func TestStub_GetHostedDailyReport(t *testing.T) {
	callStubAndAssert(t, "GetHostedDailyReport", GetHostedDailyReport)
}

// =============================================================================
// notification.go 桩函数
// =============================================================================

func TestStub_ListNotifications(t *testing.T) {
	callStubAndAssert(t, "ListNotifications", ListNotifications)
}
func TestStub_MarkNotificationRead(t *testing.T) {
	callStubAndAssert(t, "MarkNotificationRead", MarkNotificationRead)
}

// =============================================================================
// ledger.go 桩函数
// =============================================================================

func TestStub_GenerateLedger(t *testing.T)  { callStubAndAssert(t, "GenerateLedger", GenerateLedger) }
func TestStub_ListLedgers(t *testing.T)     { callStubAndAssert(t, "ListLedgers", ListLedgers) }
func TestStub_GetLedger(t *testing.T)       { callStubAndAssert(t, "GetLedger", GetLedger) }
func TestStub_ReconcileLedger(t *testing.T) { callStubAndAssert(t, "ReconcileLedger", ReconcileLedger) }
func TestStub_ExportLedger(t *testing.T)    { callStubAndAssert(t, "ExportLedger", ExportLedger) }
func TestStub_ListExports(t *testing.T)     { callStubAndAssert(t, "ListExports", ListExports) }

// =============================================================================
// timesheet.go 桩函数
// =============================================================================

func TestStub_CreateTimesheet(t *testing.T) { callStubAndAssert(t, "CreateTimesheet", CreateTimesheet) }
func TestStub_BatchCreateTimesheet(t *testing.T) {
	callStubAndAssert(t, "BatchCreateTimesheet", BatchCreateTimesheet)
}
func TestStub_ListTimesheets(t *testing.T)  { callStubAndAssert(t, "ListTimesheets", ListTimesheets) }
func TestStub_GetTimesheet(t *testing.T)    { callStubAndAssert(t, "GetTimesheet", GetTimesheet) }
func TestStub_UpdateTimesheet(t *testing.T) { callStubAndAssert(t, "UpdateTimesheet", UpdateTimesheet) }
func TestStub_SubmitTimesheet(t *testing.T) { callStubAndAssert(t, "SubmitTimesheet", SubmitTimesheet) }
func TestStub_ApproveTimesheet(t *testing.T) {
	callStubAndAssert(t, "ApproveTimesheet", ApproveTimesheet)
}
func TestStub_RejectTimesheet(t *testing.T) { callStubAndAssert(t, "RejectTimesheet", RejectTimesheet) }
func TestStub_WithdrawTimesheet(t *testing.T) {
	callStubAndAssert(t, "WithdrawTimesheet", WithdrawTimesheet)
}
func TestStub_StatisticsTimesheet(t *testing.T) {
	callStubAndAssert(t, "StatisticsTimesheet", StatisticsTimesheet)
}
func TestStub_ImportTimesheet(t *testing.T) { callStubAndAssert(t, "ImportTimesheet", ImportTimesheet) }

// =============================================================================
// dashboard.go 桩函数
// =============================================================================

func TestStub_GetDashboardIndicators(t *testing.T) {
	callStubAndAssert(t, "GetDashboardIndicators", GetDashboardIndicators)
}
func TestStub_ListAlerts(t *testing.T)      { callStubAndAssert(t, "ListAlerts", ListAlerts) }
func TestStub_GetBudgetDetail(t *testing.T) { callStubAndAssert(t, "GetBudgetDetail", GetBudgetDetail) }
func TestStub_GetTrend(t *testing.T)        { callStubAndAssert(t, "GetTrend", GetTrend) }

// =============================================================================
// material.go 桩函数
// =============================================================================

func TestStub_ListMaterialCatalog(t *testing.T) {
	callStubAndAssert(t, "ListMaterialCatalog", ListMaterialCatalog)
}
func TestStub_CreateMaterialCatalog(t *testing.T) {
	callStubAndAssert(t, "CreateMaterialCatalog", CreateMaterialCatalog)
}
func TestStub_UpdateMaterialCatalog(t *testing.T) {
	callStubAndAssert(t, "UpdateMaterialCatalog", UpdateMaterialCatalog)
}
func TestStub_CreateMaterialRequisition(t *testing.T) {
	callStubAndAssert(t, "CreateMaterialRequisition", CreateMaterialRequisition)
}
func TestStub_ListMaterialRequisitions(t *testing.T) {
	callStubAndAssert(t, "ListMaterialRequisitions", ListMaterialRequisitions)
}
func TestStub_ApproveMaterialRequisition(t *testing.T) {
	callStubAndAssert(t, "ApproveMaterialRequisition", ApproveMaterialRequisition)
}
func TestStub_IssueMaterial(t *testing.T) { callStubAndAssert(t, "IssueMaterial", IssueMaterial) }
func TestStub_CreateMaterialReturn(t *testing.T) {
	callStubAndAssert(t, "CreateMaterialReturn", CreateMaterialReturn)
}
func TestStub_ImportMaterialRequisition(t *testing.T) {
	callStubAndAssert(t, "ImportMaterialRequisition", ImportMaterialRequisition)
}
func TestStub_CreateEquipmentUsage(t *testing.T) {
	callStubAndAssert(t, "CreateEquipmentUsage", CreateEquipmentUsage)
}
func TestStub_ImportEquipmentUsage(t *testing.T) {
	callStubAndAssert(t, "ImportEquipmentUsage", ImportEquipmentUsage)
}
func TestStub_ListAssets(t *testing.T)  { callStubAndAssert(t, "ListAssets", ListAssets) }
func TestStub_CreateAsset(t *testing.T) { callStubAndAssert(t, "CreateAsset", CreateAsset) }
func TestStub_CreateIntangibleAsset(t *testing.T) {
	callStubAndAssert(t, "CreateIntangibleAsset", CreateIntangibleAsset)
}
func TestStub_ListIntangibleAssets(t *testing.T) {
	callStubAndAssert(t, "ListIntangibleAssets", ListIntangibleAssets)
}

// =============================================================================
// project.go 桩函数
// =============================================================================

func TestStub_CreateProject(t *testing.T)   { callStubAndAssert(t, "CreateProject", CreateProject) }
func TestStub_ListProjects(t *testing.T)    { callStubAndAssert(t, "ListProjects", ListProjects) }
func TestStub_GetProject(t *testing.T)      { callStubAndAssert(t, "GetProject", GetProject) }
func TestStub_UpdateProject(t *testing.T)   { callStubAndAssert(t, "UpdateProject", UpdateProject) }
func TestStub_ApproveProject(t *testing.T)  { callStubAndAssert(t, "ApproveProject", ApproveProject) }
func TestStub_SuspendProject(t *testing.T)  { callStubAndAssert(t, "SuspendProject", SuspendProject) }
func TestStub_ResumeProject(t *testing.T)   { callStubAndAssert(t, "ResumeProject", ResumeProject) }
func TestStub_CompleteProject(t *testing.T) { callStubAndAssert(t, "CompleteProject", CompleteProject) }
func TestStub_AcceptProject(t *testing.T)   { callStubAndAssert(t, "AcceptProject", AcceptProject) }
func TestStub_ChangeProject(t *testing.T)   { callStubAndAssert(t, "ChangeProject", ChangeProject) }
func TestStub_UploadAttachment(t *testing.T) {
	callStubAndAssert(t, "UploadAttachment", UploadAttachment)
}
