// 平台配置数据模型
//
// 功能描述：平台层配置项实体，存储全局配置键值对（如系统名称、Logo、公告等）
// 作者：易研智云团队
// 使用场景：平台参数管理，PUT /platform/config 端点读写
package model

import "time"

// PlatformConfig 平台配置
type PlatformConfig struct {
	ConfigKey   string    `gorm:"column:config_key;primaryKey;size:100" json:"configKey"`
	ConfigValue string    `gorm:"column:config_value;type:text;not null" json:"configValue"`
	Description *string   `gorm:"column:description;size:500" json:"description,omitempty"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

// TableName 指定平台配置表全限定名（yiyanzhiyun.platform_config），
// 防止连接池中残留的 USE tenant_xxx 导致查询目标 Schema 错误
func (PlatformConfig) TableName() string {
	return "yiyanzhiyun.platform_config"
}
