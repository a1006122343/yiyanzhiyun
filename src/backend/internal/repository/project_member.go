// 项目成员仓储
//
// 功能描述：提供项目成员的创建和查询操作（租户 Schema）。
// 嵌入 BaseRepo，直接使用 r.DB() 查询。
//
// 作者：易研智云团队
// 使用场景：W6-1 项目详情查询时填充成员列表，变更审批时 upsert 项目经理
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProjectMemberRepo 项目成员仓储
type ProjectMemberRepo struct {
	BaseRepo
}

// NewProjectMemberRepo 创建项目成员仓储
//
// @param db *gorm.DB GORM 数据库实例（通常为 TenantMiddleware 注入的事务）
// @return *ProjectMemberRepo
func NewProjectMemberRepo(db *gorm.DB) *ProjectMemberRepo {
	return &ProjectMemberRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 创建项目成员记录
//
// @param member *model.ProjectMember 成员对象
// @return error 创建失败时返回错误
func (r *ProjectMemberRepo) Create(member *model.ProjectMember) error {
	return r.DB().Create(member).Error
}

// FindByProjectID 根据项目 ID 查询所有成员
//
// @param projectID uint64 项目 ID
// @return []model.ProjectMember 成员列表（按 id ASC 排序）
// @return error 查询失败时返回错误
func (r *ProjectMemberRepo) FindByProjectID(projectID uint64) ([]model.ProjectMember, error) {
	var members []model.ProjectMember
	err := r.DB().Where("project_id = ?", projectID).Order("id ASC").Find(&members).Error
	if err != nil {
		return nil, err
	}
	return members, nil
}

// UpsertManager 创建或更新项目经理记录
//
// 功能描述：若该项目已存在 role="manager" 的记录则更新 user_account，
// 否则创建新记录。用于变更审批时更换项目经理。
//
// @param projectID uint64 项目 ID
// @param userAccount string 新项目经理账号
// @return error 操作失败时返回错误
func (r *ProjectMemberRepo) UpsertManager(projectID uint64, userAccount string) error {
	member := model.ProjectMember{
		ProjectID:   projectID,
		UserAccount: userAccount,
		Role:        "manager",
	}
	return r.DB().Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "project_id"}, {Name: "role"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_account"}),
	}).Create(&member).Error
}
