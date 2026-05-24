// 项目数据模型
//
// 功能描述：租户层项目实体，记录项目的基本信息、预算、状态。
// 表名 "project"，通过 TenantMiddleware 切换到租户 Schema。
//
// 作者：易研智云团队
// 使用场景：F1 项目管理的 CRUD 与状态流转
package model

import "time"

// Project 项目
type Project struct {
	ProjectID   uint64    `gorm:"primaryKey;autoIncrement" json:"projectId"`
	ProjectCode string    `gorm:"uniqueIndex;not null;size:50" json:"projectCode"`
	Name        string    `gorm:"not null;size:200" json:"name"`
	Type        string    `gorm:"not null;size:30" json:"type"`
	BudgetTotal float64   `gorm:"type:decimal(15,2)" json:"budgetTotal"`
	UsedBudget  float64   `gorm:"type:decimal(15,2);default:0" json:"usedBudget"`
	StartDate   time.Time `gorm:"type:date" json:"startDate"`
	EndDate     time.Time `gorm:"type:date" json:"endDate"`
	Status      string    `gorm:"default:active;size:30" json:"status"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updatedAt"`
}

// TableName 返回项目表名（运行时通过 TenantMiddleware 切换到租户 Schema）
func (Project) TableName() string {
	return "project"
}

// ==================== 项目状态常量 ====================

const (
	// ProjectStatusPendingApproval 待审批 — 项目刚创建，等待审批
	ProjectStatusPendingApproval = "pending_approval"

	// ProjectStatusActive 进行中 — 项目已审批通过，正常执行
	ProjectStatusActive = "active"

	// ProjectStatusSuspended 已暂停 — 项目被暂停，不可继续操作
	ProjectStatusSuspended = "suspended"

	// ProjectStatusPendingAcceptance 待验收 — 项目已申请结项，等待验收
	ProjectStatusPendingAcceptance = "pending_acceptance"

	// ProjectStatusCompleted 已完成 — 项目已验收通过，终态
	ProjectStatusCompleted = "completed"
)

// ValidProjectStatuses 合法项目状态集合
//
// 功能描述：用于参数校验时快速判断传入的状态值是否合法
var ValidProjectStatuses = map[string]bool{
	ProjectStatusPendingApproval:   true,
	ProjectStatusActive:            true,
	ProjectStatusSuspended:         true,
	ProjectStatusPendingAcceptance: true,
	ProjectStatusCompleted:         true,
}

// ==================== 项目类型常量 ====================

const (
	// ProjectTypeSelfDev 自主研发
	ProjectTypeSelfDev = "self_developed"

	// ProjectTypeCommissioned 委托研发
	ProjectTypeCommissioned = "commissioned"

	// ProjectTypeCooperative 合作研发
	ProjectTypeCooperative = "cooperative"
)

// ValidProjectTypes 合法项目类型集合
//
// 功能描述：用于参数校验时快速判断传入的项目类型是否合法
var ValidProjectTypes = map[string]bool{
	ProjectTypeSelfDev:      true,
	ProjectTypeCommissioned: true,
	ProjectTypeCooperative:  true,
}
