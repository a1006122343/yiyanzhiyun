// 登录尝试仓储
//
// 功能描述：提供登录尝试记录的写入和查询操作，用于登录锁定检查
// 作者：易研智云团队
// 使用场景：AuthService 登录锁定检查
package repository

import (
	"context"
	"fmt"
	"time"

	"yiyan-backend/internal/model"

	"gorm.io/gorm"
)

// LoginAttemptRepo 登录尝试仓储
type LoginAttemptRepo struct {
	BaseRepo
}

// NewLoginAttemptRepo 创建登录尝试仓储
//
// @param db *gorm.DB GORM 数据库实例
// @return *LoginAttemptRepo
func NewLoginAttemptRepo(db *gorm.DB) *LoginAttemptRepo {
	return &LoginAttemptRepo{BaseRepo: *NewBaseRepo(db)}
}

// Create 记录登录尝试
//
// 功能描述：向指定租户 Schema 的 login_attempt 表写入一条登录尝试记录
//
// @param schema string Schema 名称（如 "tenant_xxx"）
// @param attempt *model.LoginAttempt 登录尝试记录
// @return error 写入失败时返回错误
func (r *LoginAttemptRepo) Create(schema string, attempt *model.LoginAttempt) error {
	return r.DB().Table(r.Tn(schema, "login_attempt")).Create(attempt).Error
}

// CountRecentFailures 统计指定账号在指定时间之后的失败登录次数
//
// 功能描述：用于登录锁定检查，统计 user_account 匹配且 success=0 且 attempt_time >= since 的记录数
//
// @param schema string Schema 名称（如 "tenant_xxx"）
// @param account string 用户账号
// @param since time.Time 统计起始时间
// @return int64 失败次数
// @return error 查询失败时返回错误
func (r *LoginAttemptRepo) CountRecentFailures(schema string, account string, since time.Time) (int64, error) {
	var count int64
	err := r.DB().Table(r.Tn(schema, "login_attempt")).
		Where("user_account = ? AND success = 0 AND attempt_time >= ?", account, since).
		Count(&count).Error
	if err != nil {
		return 0, err
	}
	return count, nil
}

// CreateWithTx 使用指定事务写入登录尝试记录（供调用方自行管理事务生命周期）
//
// @param tx *gorm.DB 租户 Schema 事务实例（调用方已执行 USE）
// @param attempt *model.LoginAttempt 登录尝试记录
// @return error 写入失败时返回错误
func (r *LoginAttemptRepo) CreateWithTx(tx *gorm.DB, attempt *model.LoginAttempt) error {
	return tx.Create(attempt).Error
}

// CountRecentFailuresWithTx 使用指定事务统计最近失败次数
//
// 功能描述：在已有事务中统计 user_account 匹配且 success=0 且 attempt_time >= since 的记录数。
// 用于登录锁定检查，调用方已通过 USE 切换到正确 Schema。
//
// @param tx *gorm.DB 租户 Schema 事务实例（调用方已执行 USE）
// @param ctx context.Context 请求上下文（用于 GORM WithContext）
// @param account string 用户账号
// @param since time.Time 统计起始时间
// @return int64 失败次数
// @return error 查询失败时返回错误
func (r *LoginAttemptRepo) CountRecentFailuresWithTx(tx *gorm.DB, ctx context.Context, account string, since time.Time) (int64, error) {
	var count int64
	err := tx.WithContext(ctx).Model(&model.LoginAttempt{}).
		Where("user_account = ? AND success = 0 AND attempt_time >= ?", account, since).
		Count(&count).Error
	return count, err
}

// UpdateLockedUntilWithTx 在事务内更新用户锁定到期时间
//
// 功能描述：调用方已通过 USE 切换到正确 Schema，在事务内更新 user 表 locked_until 字段。
// 传入 nil 表示清除锁定状态。
//
// @param tx *gorm.DB 租户 Schema 事务实例（调用方已执行 USE）
// @param account string 用户账号
// @param lockedUntil *time.Time 锁定到期时间（nil = 清除锁定）
// @return error 更新失败时返回错误
func (r *LoginAttemptRepo) UpdateLockedUntilWithTx(tx *gorm.DB, account string, lockedUntil *time.Time) error {
	return tx.Model(&model.User{}).Where("account = ?", account).Update("locked_until", lockedUntil).Error
}

// CleanupOldAttempts 清理超过保留天数的登录尝试记录
//
// 功能描述：删除指定 Schema 中 attempt_time 早于 cutoff 时间的登录尝试记录，
// 防止 login_attempt 表无限膨胀。
//
// @param schema string Schema 名称（如 "tenant_xxx"）
// @param retentionDays int 保留天数，超过此天数的记录将被删除
// @return int64 被删除的记录数
// @return error 删除失败时返回错误
func (r *LoginAttemptRepo) CleanupOldAttempts(schema string, retentionDays int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	result := r.DB().Table(r.Tn(schema, "login_attempt")).
		Where("attempt_time < ?", cutoff).
		Delete(&model.LoginAttempt{})
	if result.Error != nil {
		return 0, fmt.Errorf("清理登录尝试记录失败: %w", result.Error)
	}
	return result.RowsAffected, nil
}
