// 角色数据模型
//
// 功能描述：定义 R0-R9 角色的层级和 Casbin 策略
// 作者：易研智云团队
// 使用场景：登录认证、角色权限校验
package model

// Role 角色
type Role struct {
	RoleID      int    `gorm:"column:role_id;primaryKey" json:"roleId"`
	Name        string `gorm:"column:name;size:50;not null" json:"name"`
	Level       string `gorm:"column:level;size:20;not null" json:"level"`
	PolicyID    string `gorm:"column:policy_id;size:50" json:"policyId,omitempty"`
	Description string `gorm:"column:description;size:200" json:"description,omitempty"`
}

func (Role) TableName() string {
	return "role"
}
