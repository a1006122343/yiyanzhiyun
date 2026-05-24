// 平台操作日志数据模型
//
// 功能描述：记录 R0 服务商的平台层操作审计
// 作者：易研智云团队
// 使用场景：R0 服务商操作审计
package model

import "time"

// PlatformOperationLog 平台操作日志
type PlatformOperationLog struct {
	ID        uint64    `gorm:"column:id;autoIncrement;primaryKey" json:"id"`
	UserID    string    `gorm:"column:user_id;size:32;not null;index" json:"userId"`
	Action    string    `gorm:"column:action;size:50;not null;index" json:"action"`
	Target    string    `gorm:"column:target;size:200" json:"target,omitempty"`
	Detail    string    `gorm:"column:detail;type:text" json:"detail,omitempty"`
	IPAddress string    `gorm:"column:ip_address;size:45" json:"ipAddress,omitempty"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
}

// TableName 指定平台操作日志表全限定名（yiyanzhiyun.platform_operation_log），
// 防止连接池中残留的 USE tenant_xxx 导致查询目标 Schema 错误
func (PlatformOperationLog) TableName() string {
	return "yiyanzhiyun.platform_operation_log"
}
