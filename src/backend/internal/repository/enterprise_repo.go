// 企业仓储
//
// 功能描述：提供企业的增删改查操作（平台库）
// 作者：易研智云团队
// 使用场景：企业管理、租户注册等模块
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// EnterpriseRepo 企业仓储
type EnterpriseRepo struct {
	BaseRepo
}

// NewEnterpriseRepo 创建企业仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *EnterpriseRepo
func NewEnterpriseRepo(db *gorm.DB) *EnterpriseRepo {
	return &EnterpriseRepo{BaseRepo: *NewBaseRepo(db)}
}

// FindByID 根据 ID 查找企业
//
// @param id string 企业 ID（enterprise_id）
// @return *model.Enterprise 企业对象
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) FindByID(id string) (*model.Enterprise, error) {
	var ent model.Enterprise
	err := r.DB().First(&ent, id).Error
	if err != nil {
		return nil, err
	}
	return &ent, nil
}

// FindByCode 根据企业编码查找企业
//
// @param code string 企业编码
// @return *model.Enterprise 企业对象
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) FindByCode(code string) (*model.Enterprise, error) {
	var ent model.Enterprise
	err := r.DB().Where("code = ?", code).First(&ent).Error
	if err != nil {
		return nil, err
	}
	return &ent, nil
}

// List 查询企业列表（分页）
//
// @param page int 页码
// @param pageSize int 每页数量
// @return []model.Enterprise 企业列表
// @return int64 总数
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) List(page, pageSize int) ([]model.Enterprise, int64, error) {
	var ents []model.Enterprise
	var total int64

	if err := r.DB().Model(&model.Enterprise{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err := r.DB().Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&ents).Error
	if err != nil {
		return nil, 0, err
	}
	return ents, total, nil
}

// Create 创建企业
//
// @param ent *model.Enterprise 企业对象
// @return error 创建失败时返回错误
func (r *EnterpriseRepo) Create(ent *model.Enterprise) error {
	return r.DB().Create(ent).Error
}

// UpdateStatus 更新企业状态
//
// @param id uint64 企业 ID
// @param status int 状态值
// @return error 更新失败时返回错误
func (r *EnterpriseRepo) UpdateStatus(id uint64, status int) error {
	return r.DB().Model(&model.Enterprise{}).
		Where("id = ?", id).
		Update("status", status).Error
}
