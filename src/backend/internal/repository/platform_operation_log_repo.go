// 平台操作日志仓储
//
// 功能描述：提供平台操作日志的写入和查询（平台库）
// 作者：易研智云团队
// 使用场景：R0 服务商操作审计
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// PlatformOperationLogRepo 平台操作日志仓储
type PlatformOperationLogRepo struct {
	BaseRepo
}

// NewPlatformOperationLogRepo 创建平台操作日志仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *PlatformOperationLogRepo
func NewPlatformOperationLogRepo(db *gorm.DB) *PlatformOperationLogRepo {
	return &PlatformOperationLogRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 写入操作日志
//
// @param log *model.PlatformOperationLog 操作日志对象
// @return error 写入失败时返回错误
func (r *PlatformOperationLogRepo) Create(log *model.PlatformOperationLog) error {
	return r.DB().Create(log).Error
}

// ListByUserID 查询用户的操作日志
//
// @param userID string 用户 ID
// @param page int 页码
// @param pageSize int 每页数量
// @return []model.PlatformOperationLog 日志列表
// @return int64 总数
// @return error 查询失败时返回错误
func (r *PlatformOperationLogRepo) ListByUserID(userID string, page, pageSize int) ([]model.PlatformOperationLog, int64, error) {
	var logs []model.PlatformOperationLog
	var total int64

	query := r.DB().Model(&model.PlatformOperationLog{}).Where("user_id = ?", userID)
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	err := query.Order("created_at DESC").
		Offset(offset).
		Limit(pageSize).
		Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}
	return logs, total, nil
}
