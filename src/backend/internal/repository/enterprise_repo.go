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

// FindByID 根据企业 ID 查找企业
//
// @param id string 企业 ID（enterprise_id）
// @return *model.Enterprise 企业对象
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) FindByID(id string) (*model.Enterprise, error) {
	var ent model.Enterprise
	err := r.DB().Where("enterprise_id = ?", id).First(&ent).Error
	if err != nil {
		return nil, err
	}
	return &ent, nil
}

// FindByTaxID 根据统一社会信用代码查找企业
//
// @param taxID string 统一社会信用代码
// @return *model.Enterprise 企业对象
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) FindByTaxID(taxID string) (*model.Enterprise, error) {
	var ent model.Enterprise
	err := r.DB().Where("tax_id = ?", taxID).First(&ent).Error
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

// ListWithFilter 按条件分页查询企业列表
//
// 功能描述：支持按 status 筛选 + keyword 模糊搜索（name 和 tax_id），按 created_at DESC 排序
//
//	status 为空时不过滤状态，keyword 为空时不过滤关键字
//
// @param page int 页码
// @param pageSize int 每页数量
// @param status string 状态筛选（空字符串表示不过滤）
// @param keyword string 关键字模糊搜索（空字符串表示不过滤）
// @return []model.Enterprise 企业列表
// @return int64 总数
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) ListWithFilter(page, pageSize int, status, keyword string) ([]model.Enterprise, int64, error) {
	var ents []model.Enterprise
	var total int64

	// 防御性检查：page/pageSize 边界值保护
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	// 构建动态查询：累计 WHERE 条件
	query := r.DB().Model(&model.Enterprise{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Where("(name LIKE ? OR tax_id LIKE ?)", kw, kw)
	}

	// 先 Count（GORM 自动跳过 ORDER BY / LIMIT / OFFSET，保留 WHERE 条件）
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err := query.Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&ents).Error
	if err != nil {
		return nil, 0, err
	}

	return ents, total, nil
}

// ExistsByTaxID 检查指定统一社会信用代码的企业是否已存在
//
// 功能描述：轻量级查重，用于入驻时校验 tax_id 唯一性
//
// @param taxID string 统一社会信用代码
// @return bool 是否存在
// @return error 查询失败时返回错误
func (r *EnterpriseRepo) ExistsByTaxID(taxID string) (bool, error) {
	var count int64
	err := r.DB().Model(&model.Enterprise{}).
		Where("tax_id = ?", taxID).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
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
// @param enterpriseID string 企业 ID（enterprise_id）
// @param status string 状态值（active/suspended/archived）
// @return error 更新失败时返回错误
func (r *EnterpriseRepo) UpdateStatus(enterpriseID string, status string) error {
	return r.DB().Model(&model.Enterprise{}).
		Where("enterprise_id = ?", enterpriseID).
		Update("status", status).Error
}

// UpdateStatusAtomic 原子更新企业状态（带前置条件，防 TOCTOU 竞态）
//
// 功能描述：仅当企业当前状态等于 fromStatus 时，才将状态更新为 toStatus。
//
//	调用方通过 rowsAffected == 0 判断是否发生并发冲突（企业状态已被其他请求修改）
//
// @param enterpriseID string 企业 ID（enterprise_id）
// @param fromStatus string 期望的当前状态（前置条件）
// @param toStatus string 目标状态
// @return int64 受影响行数（1=更新成功，0=前置条件不满足）
// @return error 数据库执行失败时返回错误
func (r *EnterpriseRepo) UpdateStatusAtomic(enterpriseID, fromStatus, toStatus string) (int64, error) {
	result := r.DB().Model(&model.Enterprise{}).
		Where("enterprise_id = ? AND status = ?", enterpriseID, fromStatus).
		Update("status", toStatus)
	return result.RowsAffected, result.Error
}
