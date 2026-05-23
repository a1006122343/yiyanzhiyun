// 企微绑定仓储
//
// 功能描述：提供企业微信 OpenID 与系统账户绑定关系的查询操作
// 作者：易研智云团队
// 使用场景：企微 OAuth 登录时查询绑定关系
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// WecomBindingRepo 企微绑定仓储
type WecomBindingRepo struct {
	BaseRepo
}

// NewWecomBindingRepo 创建企微绑定仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *WecomBindingRepo
func NewWecomBindingRepo(db *gorm.DB) *WecomBindingRepo {
	return &WecomBindingRepo{BaseRepo: *NewBaseRepo(db)}
}

// FindByOpenID 根据企微 OpenID 查询绑定关系
//
// 功能描述：在指定租户 Schema 中按 wecom_openid 唯一索引查询绑定记录
//
// @param schema string Schema 名称（如 "tenant_xxx"）
// @param openID string 企微 OpenID
// @return *model.WecomBinding 绑定记录（未找到时返回 nil）
// @return error 查询失败时返回错误（gorm.ErrRecordNotFound 由调用方判断）
func (r *WecomBindingRepo) FindByOpenID(schema string, openID string) (*model.WecomBinding, error) {
	var binding model.WecomBinding
	err := r.DB().Table(r.Tn(schema, "wecom_binding")).
		Where("wecom_openid = ?", openID).
		First(&binding).Error
	if err != nil {
		return nil, err
	}
	return &binding, nil
}

// FindByUserAccountWithTx 使用指定事务按 user_account 查询企微绑定
//
// 功能描述：在已有事务中按 user_account 查询一条绑定记录，用于判断用户是否已绑定企微。
// 调用方已通过 USE 切换到正确 Schema。
//
// @param tx *gorm.DB 租户 Schema 事务实例（调用方已执行 USE）
// @param account string 用户账号
// @return *model.WecomBinding 绑定记录（未找到时返回 nil）
// @return error 查询失败时返回错误（gorm.ErrRecordNotFound 由调用方判断）
func (r *WecomBindingRepo) FindByUserAccountWithTx(tx *gorm.DB, account string) (*model.WecomBinding, error) {
	var binding model.WecomBinding
	err := tx.Where("user_account = ?", account).First(&binding).Error
	if err != nil {
		return nil, err
	}
	return &binding, nil
}
