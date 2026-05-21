// 用户仓储
//
// 功能描述：提供用户的增删改查操作，支持租户 schema 隔离
// 作者：易研智云团队
// 使用场景：认证、用户管理等模块
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// UserRepo 用户仓储
type UserRepo struct {
	BaseRepo
}

// NewUserRepo 创建用户仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *UserRepo
func NewUserRepo(db *gorm.DB) *UserRepo {
	return &UserRepo{BaseRepo: *NewBaseRepo(db)}
}

// FindByAccount 根据账号查找用户（平台库）
//
// @param account string 用户账号
// @return *model.User 用户对象
// @return error 查询失败时返回错误
func (r *UserRepo) FindByAccount(account string) (*model.User, error) {
	var user model.User
	err := r.DB().Where("account = ?", account).First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// FindByID 根据 ID 查找用户（租户库）
//
// @param schema string Schema 名称
// @param id uint64 用户 ID
// @return *model.User 用户对象
// @return error 查询失败时返回错误
func (r *UserRepo) FindByID(schema string, id uint64) (*model.User, error) {
	var user model.User
	err := r.DB().Table(r.Tn(schema, "user")).
		Where("id = ?", id).
		First(&user).Error
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// ListByEnterprise 查询企业下所有用户（租户库）
//
// @param schema string Schema 名称
// @return []model.User 用户列表
// @return error 查询失败时返回错误
func (r *UserRepo) ListByEnterprise(schema string) ([]model.User, error) {
	var users []model.User
	err := r.DB().Table(r.Tn(schema, "user")).
		Order("created_at DESC").
		Find(&users).Error
	if err != nil {
		return nil, err
	}
	return users, nil
}

// Create 创建用户（租户库）
//
// @param schema string Schema 名称
// @param user *model.User 用户对象
// @return error 创建失败时返回错误
func (r *UserRepo) Create(schema string, user *model.User) error {
	return r.DB().Table(r.Tn(schema, "user")).Create(user).Error
}

// Update 更新用户（租户库）
//
// @param schema string Schema 名称
// @param user *model.User 用户对象
// @return error 更新失败时返回错误
func (r *UserRepo) Update(schema string, user *model.User) error {
	return r.DB().Table(r.Tn(schema, "user")).Save(user).Error
}

// Delete 删除用户（租户库）
//
// @param schema string Schema 名称
// @param id uint64 用户 ID
// @return error 删除失败时返回错误
func (r *UserRepo) Delete(schema string, id uint64) error {
	return r.DB().Table(r.Tn(schema, "user")).
		Where("id = ?", id).
		Delete(&model.User{}).Error
}
