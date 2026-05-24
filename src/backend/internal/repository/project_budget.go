// 项目预算仓储
//
// 功能描述：提供项目预算明细的批量创建、查询和删除操作（租户 Schema）。
//
// 作者：易研智云团队
// 使用场景：F1 项目管理中创建/更新项目时的预算明细管理
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// ProjectBudgetRepo 项目预算仓储
type ProjectBudgetRepo struct {
	BaseRepo
}

// NewProjectBudgetRepo 创建项目预算仓储
//
// @param db *gorm.DB GORM 数据库实例（通常为 TenantMiddleware 注入的事务）
// @return *ProjectBudgetRepo
func NewProjectBudgetRepo(db *gorm.DB) *ProjectBudgetRepo {
	return &ProjectBudgetRepo{BaseRepo: *NewBaseRepo(db)}
}

// BatchCreate 批量创建预算明细
//
// @param items []model.ProjectBudget 预算明细列表
// @return error 创建失败时返回错误
func (r *ProjectBudgetRepo) BatchCreate(items []model.ProjectBudget) error {
	return r.DB().Create(&items).Error
}

// FindByProjectID 根据项目 ID 查询所有预算明细
//
// @param projectID uint64 项目 ID
// @return []model.ProjectBudget 预算明细列表（按 id ASC 排序）
// @return error 查询失败时返回错误
func (r *ProjectBudgetRepo) FindByProjectID(projectID uint64) ([]model.ProjectBudget, error) {
	var items []model.ProjectBudget
	err := r.DB().Where("project_id = ?", projectID).Order("id ASC").Find(&items).Error
	if err != nil {
		return nil, err
	}
	return items, nil
}

// DeleteByProjectID 根据项目 ID 删除所有预算明细
//
// 功能描述：更新项目预算时先清空旧预算再批量插入新预算
//
// @param projectID uint64 项目 ID
// @return error 删除失败时返回错误
func (r *ProjectBudgetRepo) DeleteByProjectID(projectID uint64) error {
	return r.DB().Where("project_id = ?", projectID).Delete(&model.ProjectBudget{}).Error
}
