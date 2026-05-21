// 登录尝试记录数据模型
//
// 功能描述：记录每次登录尝试，用于登录锁定判断
// 作者：易研智云团队
// 使用场景：AuthService 登录锁定检查
package model

import "time"

// LoginAttempt 登录尝试记录
type LoginAttempt struct {
	ID          uint64    `gorm:"column:id;autoIncrement;primaryKey" json:"id"`
	UserAccount string    `gorm:"column:user_account;size:50;not null;index:idx_user_attempt" json:"userAccount"`
	Success     bool      `gorm:"column:success;not null;default:0" json:"success"`
	IPAddress   string    `gorm:"column:ip_address;size:45" json:"ipAddress,omitempty"`
	AttemptTime time.Time `gorm:"column:attempt_time;autoCreateTime" json:"attemptTime"`
}

func (LoginAttempt) TableName() string {
	return "login_attempt"
}
