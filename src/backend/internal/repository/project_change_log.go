// 项目变更日志仓储
//
// 功能描述：提供项目变更日志的创建和查询操作（租户 Schema）。
// 嵌入 BaseRepo，直接使用 r.DB() 查询。
//
// 作者：易研智云团队
// 使用场景：W6-1 项目审批/变更的变更日志记录与查询
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// ProjectChangeLogRepo 项目变更日志仓储
type ProjectChangeLogRepo struct {
	BaseRepo
}

// NewProjectChangeLogRepo 创建项目变更日志仓储
//
// @param db *gorm.DB GORM 数据库实例（通常为 TenantMiddleware 注入的事务）
// @return *ProjectChangeLogRepo
func NewProjectChangeLogRepo(db *gorm.DB) *ProjectChangeLogRepo {
	return &ProjectChangeLogRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 创建变更日志记录
//
// @param changeLog *model.ProjectChangeLog 变更日志对象
// @return error 创建失败时返回错误
func (r *ProjectChangeLogRepo) Create(changeLog *model.ProjectChangeLog) error {
	return r.DB().Create(changeLog).Error
}

// FindByProjectID 根据项目 ID 查询所有变更日志
//
// @param projectID uint64 项目 ID
// @return []model.ProjectChangeLog 变更日志列表（按 created_at DESC 排序）
// @return error 查询失败时返回错误
func (r *ProjectChangeLogRepo) FindByProjectID(projectID uint64) ([]model.ProjectChangeLog, error) {
	var logs []model.ProjectChangeLog
	err := r.DB().Where("project_id = ?", projectID).Order("created_at DESC").Find(&logs).Error
	if err != nil {
		return nil, err
	}
	return logs, nil
}

// FindByProjectIDAndType 根据项目 ID 和变更类型查询变更日志
//
// @param projectID uint64 项目 ID
// @param changeType string 变更类型
// @return []model.ProjectChangeLog 变更日志列表（按 created_at ASC 排序）
// @return error 查询失败时返回错误
func (r *ProjectChangeLogRepo) FindByProjectIDAndType(projectID uint64, changeType string) ([]model.ProjectChangeLog, error) {
	var logs []model.ProjectChangeLog
	err := r.DB().Where("project_id = ? AND change_type = ?", projectID, changeType).
		Order("created_at ASC").Find(&logs).Error
	if err != nil {
		return nil, err
	}
	return logs, nil
}
