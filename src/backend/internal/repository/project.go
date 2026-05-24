// 项目仓储
//
// 功能描述：提供项目的增删改查操作（租户 Schema，已由 TenantMiddleware 切换）。
// 嵌入 BaseRepo，直接使用 r.DB() 查询。
//
// 作者：易研智云团队
// 使用场景：F1 项目管理的 CRUD 数据访问
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// ProjectRepo 项目仓储
type ProjectRepo struct {
	BaseRepo
}

// NewProjectRepo 创建项目仓储
//
// @param db *gorm.DB GORM 数据库实例（通常为 TenantMiddleware 注入的事务）
// @return *ProjectRepo
func NewProjectRepo(db *gorm.DB) *ProjectRepo {
	return &ProjectRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 创建项目
//
// @param project *model.Project 项目对象
// @return error 创建失败时返回错误
func (r *ProjectRepo) Create(project *model.Project) error {
	return r.DB().Create(project).Error
}

// FindByID 根据项目 ID 查找项目
//
// @param id uint64 项目 ID（project_id）
// @return *model.Project 项目对象
// @return error 未找到或查询失败时返回错误（未找到时为 gorm.ErrRecordNotFound）
func (r *ProjectRepo) FindByID(id uint64) (*model.Project, error) {
	var project model.Project
	err := r.DB().Where("project_id = ?", id).First(&project).Error
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// FindByCode 根据项目编号查找项目
//
// @param code string 项目编号（project_code）
// @return *model.Project 项目对象
// @return error 未找到或查询失败时返回错误
func (r *ProjectRepo) FindByCode(code string) (*model.Project, error) {
	var project model.Project
	err := r.DB().Where("project_code = ?", code).First(&project).Error
	if err != nil {
		return nil, err
	}
	return &project, nil
}

// CheckCodeExists 检查项目编号是否已存在
//
// 功能描述：轻量级 COUNT 查询，用于创建项目时校验 project_code 唯一性
//
// @param code string 项目编号
// @return bool 存在返回 true
// @return error 查询失败时返回错误
func (r *ProjectRepo) CheckCodeExists(code string) (bool, error) {
	var count int64
	err := r.DB().Model(&model.Project{}).Where("project_code = ?", code).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ListWithFilter 按条件分页查询项目列表
//
// 功能描述：支持按 status、projectType 筛选，keyword 模糊搜索 project_code 和 name，
// 按 created_at DESC 排序。page/pageSize 在方法内部做边界值保护。
//
// @param page int 页码（< 1 时默认为 1）
// @param pageSize int 每页数量（< 1 或 > 100 时默认为 20）
// @param status string 状态筛选（空字符串表示不过滤）
// @param projectType string 项目类型筛选（空字符串表示不过滤）
// @param keyword string 关键字模糊搜索（空字符串表示不过滤）
// @return []model.Project 项目列表
// @return int64 总数
// @return error 查询失败时返回错误
func (r *ProjectRepo) ListWithFilter(page, pageSize int, status, projectType, keyword string) ([]model.Project, int64, error) {
	var projects []model.Project
	var total int64

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query := r.DB().Model(&model.Project{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if projectType != "" {
		query = query.Where("type = ?", projectType)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Where("(project_code LIKE ? OR name LIKE ?)", kw, kw)
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err := query.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&projects).Error
	if err != nil {
		return nil, 0, err
	}
	return projects, total, nil
}

// Updates 按项目 ID 部分更新项目字段
//
// @param id uint64 项目 ID（project_id）
// @param updates map[string]interface{} 待更新的字段键值对
// @return error 更新失败时返回错误
func (r *ProjectRepo) Updates(id uint64, updates map[string]interface{}) error {
	return r.DB().Model(&model.Project{}).Where("project_id = ?", id).Updates(updates).Error
}

// UpdateStatusAtomic 原子更新项目状态
//
// 功能描述：使用 WHERE 条件同时匹配 project_id 和当前状态，
// 通过 RowsAffected 判断是否更新成功，避免并发状态冲突。
//
// @param id uint64 项目 ID（project_id）
// @param fromStatus string 当前状态（前置条件）
// @param toStatus string 目标状态
// @return int64 受影响行数（1=更新成功，0=前置条件不满足）
// @return error 数据库执行失败时返回错误
func (r *ProjectRepo) UpdateStatusAtomic(id uint64, fromStatus, toStatus string) (int64, error) {
	result := r.DB().Model(&model.Project{}).
		Where("project_id = ? AND status = ?", id, fromStatus).
		Update("status", toStatus)
	return result.RowsAffected, result.Error
}
