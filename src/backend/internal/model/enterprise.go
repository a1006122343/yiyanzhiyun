// 企业租户数据模型
//
// 功能描述：平台层企业租户实体，记录入驻企业的基本信息与状态
// 作者：易研智云团队
// 使用场景：R0 服务商管理企业租户
package model

import "time"

// 企业状态常量
const (
	EnterpriseStatusActive    = "active"
	EnterpriseStatusSuspended = "suspended"
	EnterpriseStatusArchived  = "archived"
)

// Enterprise 企业租户
type Enterprise struct {
	EnterpriseID       string     `gorm:"column:enterprise_id;primaryKey;size:32" json:"enterpriseId"`
	Name               string     `gorm:"column:name;size:200;not null" json:"name"`
	TaxID              string     `gorm:"column:tax_id;size:50;not null;uniqueIndex" json:"taxId"`
	Industry           string     `gorm:"column:industry;size:50;not null" json:"industry"`
	Status             string     `gorm:"column:status;size:20;not null;default:active" json:"status"`
	HostedConsultantID *string    `gorm:"column:hosted_consultant_id;size:32" json:"hostedConsultantId,omitempty"`
	CreatedAt          time.Time  `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	ExpiredAt          *time.Time `gorm:"column:expired_at" json:"expiredAt,omitempty"`
}

// TableName 指定企业表全限定名（yiyanzhiyun.enterprise），
// 防止连接池中残留的 USE tenant_xxx 导致查询目标 Schema 错误
func (Enterprise) TableName() string {
	return "yiyanzhiyun.enterprise"
}
