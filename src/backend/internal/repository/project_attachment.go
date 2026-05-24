// 项目附件仓储
//
// 功能描述：提供项目附件的创建、查询和删除操作（租户 Schema）。
// 嵌入 BaseRepo，直接使用 r.DB() 查询。
//
// 作者：易研智云团队
// 使用场景：W5-5 项目附件上传的数据访问
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// ProjectAttachmentRepo 项目附件仓储
type ProjectAttachmentRepo struct {
	BaseRepo
}

// NewProjectAttachmentRepo 创建项目附件仓储
//
// @param db *gorm.DB GORM 数据库实例（通常为 TenantMiddleware 注入的事务）
// @return *ProjectAttachmentRepo
func NewProjectAttachmentRepo(db *gorm.DB) *ProjectAttachmentRepo {
	return &ProjectAttachmentRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 创建附件记录
//
// @param att *model.ProjectAttachment 附件对象
// @return error 创建失败时返回错误
func (r *ProjectAttachmentRepo) Create(att *model.ProjectAttachment) error {
	return r.DB().Create(att).Error
}

// FindByProjectID 根据项目 ID 查询所有附件
//
// @param projectID uint64 项目 ID
// @return []model.ProjectAttachment 附件列表（按 id ASC 排序）
// @return error 查询失败时返回错误
func (r *ProjectAttachmentRepo) FindByProjectID(projectID uint64) ([]model.ProjectAttachment, error) {
	var attachments []model.ProjectAttachment
	err := r.DB().Where("project_id = ?", projectID).Order("id ASC").Find(&attachments).Error
	if err != nil {
		return nil, err
	}
	return attachments, nil
}

// FindByID 根据附件 ID 查找附件
//
// @param id uint64 附件 ID
// @return *model.ProjectAttachment 附件对象
// @return error 未找到或查询失败时返回错误（未找到时为 gorm.ErrRecordNotFound）
func (r *ProjectAttachmentRepo) FindByID(id uint64) (*model.ProjectAttachment, error) {
	var att model.ProjectAttachment
	err := r.DB().Where("id = ?", id).First(&att).Error
	if err != nil {
		return nil, err
	}
	return &att, nil
}

// DeleteByID 根据附件 ID 删除附件记录
//
// @param id uint64 附件 ID
// @return error 删除失败时返回错误
func (r *ProjectAttachmentRepo) DeleteByID(id uint64) error {
	return r.DB().Where("id = ?", id).Delete(&model.ProjectAttachment{}).Error
}
