// 用户数据模型
//
// 功能描述：租户层用户实体，记录用户的账号、角色、认证信息
// 作者：易研智云团队
// 使用场景：登录认证、用户管理
package model

import "time"

// User 用户
type User struct {
	Account      string     `gorm:"column:account;primaryKey;size:50" json:"account"`
	PasswordHash string     `gorm:"column:password_hash;size:255;not null" json:"-"`
	Name         string     `gorm:"column:name;size:100;not null" json:"name"`
	EnterpriseID string     `gorm:"column:enterprise_id;size:32;not null;index" json:"enterpriseId"`
	Department   *string    `gorm:"column:department;size:100" json:"department,omitempty"`
	RoleID       int        `gorm:"column:role_id;not null;index" json:"roleId"`
	WecomOpenID  *string    `gorm:"column:wecom_openid;size:128;index" json:"wecomOpenId,omitempty"`
	IsFirstLogin bool       `gorm:"column:is_first_login;not null;default:1" json:"isFirstLogin"`
	IsDisabled   bool       `gorm:"column:is_disabled;not null;default:0" json:"isDisabled"`
	LockedUntil  *time.Time `gorm:"column:locked_until" json:"lockedUntil,omitempty"`
	CreatedAt    time.Time  `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
}

// TableName 返回用户表名（运行时通过 tenant 中间件切换 Schema）
func (User) TableName() string {
	return "user"
}
