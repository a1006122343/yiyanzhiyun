// 项目预算、变更日志、成员数据模型
//
// 功能描述：租户层项目关联实体，记录项目预算明细、变更历史、项目成员信息。
// 表名分别为 "project_budget"、"project_change_log"、"project_member"。
//
// 作者：易研智云团队
// 使用场景：F1 项目管理的预算编制、变更追踪、成员管理
package model

import "time"

// ProjectBudget 项目预算明细
type ProjectBudget struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProjectID        uint64    `gorm:"index" json:"projectId"`
	Category         string    `gorm:"size:30" json:"category"`
	CategoryName     string    `gorm:"size:50" json:"categoryName"`
	Amount           float64   `gorm:"type:decimal(15,2)" json:"amount"`
	CalculationBasis string    `gorm:"size:500" json:"calculationBasis"`
	CreatedAt        time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

// TableName 返回项目预算表名
func (ProjectBudget) TableName() string {
	return "project_budget"
}

// ProjectChangeLog 项目变更日志
type ProjectChangeLog struct {
	ID              uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProjectID       uint64    `gorm:"index" json:"projectId"`
	ChangeType      string    `gorm:"size:30" json:"changeType"`
	FieldName       *string   `gorm:"size:50" json:"fieldName,omitempty"`
	OldValue        *string   `gorm:"size:500" json:"oldValue,omitempty"`
	NewValue        *string   `gorm:"size:500" json:"newValue,omitempty"`
	OperatorAccount string    `gorm:"size:100" json:"operatorAccount"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

// TableName 返回项目变更日志表名
func (ProjectChangeLog) TableName() string {
	return "project_change_log"
}

// ProjectMember 项目成员
type ProjectMember struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ProjectID   uint64    `gorm:"index" json:"projectId"`
	UserAccount string    `gorm:"size:100" json:"userAccount"`
	Role        string    `gorm:"size:20" json:"role"`
	CreatedAt   time.Time `gorm:"autoCreateTime" json:"createdAt"`
}

// TableName 返回项目成员表名
func (ProjectMember) TableName() string {
	return "project_member"
}

// ==================== 预算类别常量 ====================

const (
	// BudgetCategoryPersonnel 人员人工费用
	BudgetCategoryPersonnel = "personnel"

	// BudgetCategoryDirectInput 直接投入费用
	BudgetCategoryDirectInput = "direct_input"

	// BudgetCategoryDepreciation 折旧费用与长期待摊费用
	BudgetCategoryDepreciation = "depreciation"

	// BudgetCategoryIntangibleAmort 无形资产摊销费用
	BudgetCategoryIntangibleAmort = "intangible_amortization"

	// BudgetCategoryDesign 设计费用
	BudgetCategoryDesign = "design"

	// BudgetCategoryEquipmentTrial 装备调试费用与试验费用
	BudgetCategoryEquipmentTrial = "equipment_trial"

	// BudgetCategoryOutsourcedRD 委托外部研究开发费用
	BudgetCategoryOutsourcedRD = "outsourced_rd"

	// BudgetCategoryOther 其他相关费用
	BudgetCategoryOther = "other"
)

// BudgetCategoryNames 预算类别代码 → 中文名映射表
//
// 功能描述：将预算类别英文代码映射为前端展示用中文名称，用于响应构建时填充 CategoryName
var BudgetCategoryNames = map[string]string{
	BudgetCategoryPersonnel:       "人员人工费用",
	BudgetCategoryDirectInput:     "直接投入费用",
	BudgetCategoryDepreciation:    "折旧费用与长期待摊费用",
	BudgetCategoryIntangibleAmort: "无形资产摊销费用",
	BudgetCategoryDesign:          "设计费用",
	BudgetCategoryEquipmentTrial:  "装备调试费用与试验费用",
	BudgetCategoryOutsourcedRD:    "委托外部研究开发费用",
	BudgetCategoryOther:           "其他相关费用",
}
