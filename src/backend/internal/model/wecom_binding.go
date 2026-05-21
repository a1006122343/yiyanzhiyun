// 企微绑定数据模型
//
// 功能描述：记录企业微信 OpenID 与系统账户的绑定关系
// 作者：易研智云团队
// 使用场景：企微 OAuth 登录时查询绑定关系
package model

import "time"

// WecomBinding 企微绑定
type WecomBinding struct {
	ID          uint64    `gorm:"column:id;autoIncrement;primaryKey" json:"id"`
	UserAccount string    `gorm:"column:user_account;size:50;not null;index" json:"userAccount"`
	WecomOpenID string    `gorm:"column:wecom_openid;size:128;not null;uniqueIndex" json:"wecomOpenId"`
	BindTime    time.Time `gorm:"column:bind_time;autoCreateTime" json:"bindTime"`
}

func (WecomBinding) TableName() string {
	return "wecom_binding"
}
