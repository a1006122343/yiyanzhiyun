// 平台配置仓储
//
// 功能描述：提供平台配置表的读写操作（查询、全量获取、插入或更新）
// 作者：易研智云团队
// 使用场景：平台参数管理模块
package repository

import (
	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// PlatformConfigRepo 平台配置仓储
type PlatformConfigRepo struct {
	BaseRepo
}

// NewPlatformConfigRepo 创建平台配置仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *PlatformConfigRepo
func NewPlatformConfigRepo(db *gorm.DB) *PlatformConfigRepo {
	return &PlatformConfigRepo{BaseRepo: *NewBaseRepo(db)}
}

// Get 根据配置键查询单条平台配置
//
// 功能描述：按 config_key 精确匹配查找配置项，调用方自行处理 gorm.ErrRecordNotFound
//
// @param key string 配置键
// @return *model.PlatformConfig 平台配置对象
// @return error 查询失败时返回错误（含 gorm.ErrRecordNotFound）
func (r *PlatformConfigRepo) Get(key string) (*model.PlatformConfig, error) {
	var cfg model.PlatformConfig
	err := r.DB().Where("config_key = ?", key).First(&cfg).Error
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Upsert 插入或更新平台配置
//
// 功能描述：使用 MySQL ON DUPLICATE KEY UPDATE 语法，
//
//	config_key 已存在时更新 config_value，不存在时插入新行
//
// @param key string 配置键
// @param value string 配置值
// @return error 执行失败时返回错误
func (r *PlatformConfigRepo) Upsert(key, value string) error {
	sql := "INSERT INTO yiyanzhiyun.platform_config (config_key, config_value) VALUES (?, ?) AS new_row ON DUPLICATE KEY UPDATE config_value = new_row.config_value"
	return r.DB().Exec(sql, key, value).Error
}

// GetAll 获取全部平台配置
//
// 功能描述：返回 platform_config 表中的所有配置行，无记录时返回空切片
//
// @return []model.PlatformConfig 配置列表
// @return error 查询失败时返回错误
func (r *PlatformConfigRepo) GetAll() ([]model.PlatformConfig, error) {
	var cfgs []model.PlatformConfig
	err := r.DB().Find(&cfgs).Error
	if err != nil {
		return nil, err
	}
	return cfgs, nil
}
