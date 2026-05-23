// 认证服务层
//
// 功能描述：封装用户登录、企微 OAuth 登录、密码修改、个人信息查询等认证业务逻辑
// 作者：易研智云团队
// 使用场景：handler/auth.go 中所有认证端点的业务逻辑实现
package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"yiyan-backend/config"
	"yiyan-backend/internal/middleware"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/repository"
)

// ==================== Sentinel Errors ====================

var (
	// ErrUserNotFound 账号不存在（仅作为 service 层标记，handler 层会统一映射为密码错误，防止用户枚举）
	ErrUserNotFound = errors.New("账号或密码错误")

	// ErrAccountLocked 账号已锁定（30 分钟内失败 >= 5 次）
	ErrAccountLocked = errors.New("账号已锁定，请30分钟后重试")

	// ErrAccountDisabled 账号已被管理员禁用
	ErrAccountDisabled = errors.New("账号已被禁用，请联系管理员")

	// ErrWrongPassword 密码错误
	ErrWrongPassword = errors.New("账号或密码错误")

	// ErrWeComUnbound 企微 OpenID 未绑定系统账户
	ErrWeComUnbound = errors.New("企业微信未绑定系统账号")

	// ErrWeakPassword 密码强度不足
	ErrWeakPassword = errors.New("密码强度不足，需至少包含大写字母、小写字母、数字中的两种且长度不小于8位")

	// ErrWrongOldPassword 原密码错误
	ErrWrongOldPassword = errors.New("原密码错误")
)

// enterpriseIDLoginRegex 登录时 enterpriseID 字符白名单
// 仅允许字母、数字、下划线，防止 SQL 注入
var enterpriseIDLoginRegex = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// loginLockThreshold 登录锁定阈值（30 分钟内连续失败 N 次触发锁定）
const loginLockThreshold = 5

// loginLockWindow 登录锁定统计窗口时长（30 分钟）
const loginLockWindow = 30 * time.Minute

// dummyHash 时序攻击防护用固定 bcrypt 哈希（用户不存在时使用）
// 使查询用户 + 验密两条路径的耗时趋于一致，防止用户枚举
const dummyHash = "$2a$10$abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ12"

// ==================== DTO ====================

// LoginRequest 账号密码登录请求
type LoginRequest struct {
	Account      string `json:"account"`      // 用户账号
	Password     string `json:"password"`     // 登录密码（明文）
	EnterpriseID string `json:"enterpriseId"` // 企业 ID
}

// LoginResponse 登录成功响应
type LoginResponse struct {
	Token              string `json:"token"`              // JWT Token
	UserID             string `json:"userId"`             // 用户账号（与 account 相同）
	Name               string `json:"name"`               // 用户姓名
	Role               string `json:"role"`               // 角色名称
	Level              string `json:"level"`              // 角色层级
	EnterpriseID       string `json:"enterpriseId"`       // 企业 ID
	NeedChangePassword bool   `json:"needChangePassword"` // 是否需要修改密码（首次登录为 true）
}

// WeComLoginRequest 企微 OAuth 登录请求
type WeComLoginRequest struct {
	Code string `json:"code"` // 企业微信 OAuth 授权码
}

// ChangePasswordRequest 修改密码请求
type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword"` // 原密码
	NewPassword string `json:"newPassword"` // 新密码
}

// ProfileResponse 用户信息响应
type ProfileResponse struct {
	Account      string `json:"account"`              // 用户账号
	Name         string `json:"name"`                 // 用户姓名
	Department   string `json:"department,omitempty"` // 所属部门（空值时不输出）
	Role         string `json:"role"`                 // 角色名称
	Level        string `json:"level"`                // 角色层级
	EnterpriseID string `json:"enterpriseId"`         // 企业 ID
	WecomBound   bool   `json:"wecomBound"`           // 是否已绑定企微
	IsFirstLogin bool   `json:"isFirstLogin"`         // 是否首次登录
}

// ==================== AuthService ====================

// AuthService 认证服务
//
// 功能描述：封装认证相关全部业务逻辑，包括登录（密码/企微）、密码修改和个人信息查询
type AuthService struct {
	db               *gorm.DB                     // 数据库实例（平台 Schema，用于 BEGIN 事务后切换 Schema）
	jwtSecret        string                       // JWT 签名密钥
	expireHours      int                          // Token 过期时间（小时）
	wecomCfg         config.WeComConfig           // 企业微信配置
	loginAttemptRepo *repository.LoginAttemptRepo // 登录尝试仓储
	wecomBindingRepo *repository.WecomBindingRepo // 企微绑定仓储
}

// NewAuthService 创建认证服务实例
//
// @param db *gorm.DB GORM 数据库实例（平台 Schema）
// @param jwtSecret string JWT 签名密钥
// @param expireHours int Token 过期时间（小时）
// @param wecomCfg config.WeComConfig 企业微信配置
// @param loginAttemptRepo *repository.LoginAttemptRepo 登录尝试仓储
// @param wecomBindingRepo *repository.WecomBindingRepo 企微绑定仓储
// @return *AuthService 认证服务
func NewAuthService(db *gorm.DB, jwtSecret string, expireHours int, wecomCfg config.WeComConfig, loginAttemptRepo *repository.LoginAttemptRepo, wecomBindingRepo *repository.WecomBindingRepo) *AuthService {
	return &AuthService{
		db:               db,
		jwtSecret:        jwtSecret,
		expireHours:      expireHours,
		wecomCfg:         wecomCfg,
		loginAttemptRepo: loginAttemptRepo,
		wecomBindingRepo: wecomBindingRepo,
	}
}

// ==================== 方法实现 ====================

// Login 账号密码登录
//
// 功能描述：在事务内切换租户 Schema，校验账号状态、密码正确性和登录锁定策略，
// 成功登录后签发 JWT Token
//
// 登录锁定策略：30 分钟内同一账号连续失败 >= 5 次时临时锁定
//
// @param ctx context.Context 请求上下文
// @param req LoginRequest 登录请求参数
// @param clientIP string 客户端 IP（用于登录记录）
// @return *LoginResponse 登录成功响应（含 JWT Token）
// @return error 登录失败时返回对应 sentinel error
func (s *AuthService) Login(ctx context.Context, req LoginRequest, clientIP string) (*LoginResponse, error) {
	// 校验 enterpriseID 字符白名单，防止 SQL 注入
	if !enterpriseIDLoginRegex.MatchString(req.EnterpriseID) {
		return nil, ErrUserNotFound
	}

	schemaName := "tenant_" + req.EnterpriseID

	// 开启事务，后续所有操作在同一连接上执行
	tx := s.db.Begin()
	if tx.Error != nil {
		return nil, fmt.Errorf("开启事务失败: %w", tx.Error)
	}
	tx = tx.WithContext(ctx) // 关联 HTTP 上下文，客户端断开时自动中止 DB 操作

	// 事务内 USE 切换 Schema
	if err := tx.Exec("USE " + schemaName).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("schema 切换失败: %w", err)
	}

	// 在事务内直接查询用户（tx 已切换到正确 Schema）
	var user model.User
	err := tx.Where("account = ?", req.Account).First(&user).Error
	userNotFound := errors.Is(err, gorm.ErrRecordNotFound)
	if err != nil && !userNotFound {
		tx.Rollback()
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}

	// 时序攻击防护：无论用户是否存在，都执行 bcrypt 比对，使两种路径耗时趋于一致
	hashToCompare := user.PasswordHash
	if userNotFound {
		hashToCompare = dummyHash
	}
	bcryptErr := bcrypt.CompareHashAndPassword([]byte(hashToCompare), []byte(req.Password))

	if userNotFound {
		tx.Rollback()
		return nil, ErrUserNotFound
	}

	// 检查账号是否被禁用
	if user.IsDisabled {
		tx.Rollback()
		return nil, ErrAccountDisabled
	}

	// 检查登录锁定（30 分钟内失败 >= 5 次）
	locked, err := s.isAccountLocked(tx, ctx, req.Account)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("检查登录锁定状态失败: %w", err)
	}
	if locked {
		tx.Rollback()
		return nil, ErrAccountLocked
	}

	// bcrypt 验密
	if bcryptErr != nil {
		// 回滚主事务（失败记录需要独立提交，不受主事务回滚影响）
		tx.Rollback()

		// 独立事务：记录失败尝试（立即提交，确保锁定计数生效）
		recTx := s.db.Begin()
		recTx.Exec("USE " + schemaName)
		s.recordLoginAttempt(recTx, req.Account, false, clientIP)
		recTx.Commit()

		// 独立事务：检查本次失败是否触发锁定
		chkTx := s.db.Begin()
		chkTx.Exec("USE " + schemaName)
		nowLocked, _ := s.isAccountLocked(chkTx, ctx, req.Account)
		chkTx.Rollback()
		if nowLocked {
			return nil, ErrAccountLocked
		}
		return nil, ErrWrongPassword
	}

	// 验密成功：记录成功尝试（主事务内，随 Commit 一起持久化）
	s.recordLoginAttempt(tx, req.Account, true, clientIP)

	// 查询角色信息（租户 Schema 内的 role 表，用于 JWT 中的 role name 和 level）
	var role model.Role
	if err := tx.Where("role_id = ?", user.RoleID).First(&role).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("查询角色信息失败: %w", err)
	}

	// 签发 JWT Token
	claims := &middleware.JWTClaims{
		UserID:       user.Account,
		EnterpriseID: req.EnterpriseID,
		Role:         role.Name,
		Level:        role.Level,
	}
	token, err := middleware.GenerateToken(s.jwtSecret, claims, s.expireHours)
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("签发Token失败: %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		return nil, fmt.Errorf("提交事务失败: %w", err)
	}

	return &LoginResponse{
		Token:              token,
		UserID:             user.Account,
		Name:               user.Name,
		Role:               role.Name,
		Level:              role.Level,
		EnterpriseID:       req.EnterpriseID,
		NeedChangePassword: user.IsFirstLogin,
	}, nil
}

// LoginWeCom 企业微信扫码登录
//
// 功能描述：当前为骨架实现，仅返回未绑定错误。
//
//	W4-3 完善点：
//	   1. 用 code 调企微 API 获取 OpenID（https://qyapi.weixin.qq.com/cgi-bin/user/getuserinfo）
//	   2. 遍历所有 tenant_* Schema 中的 wecom_binding 表查找 OpenID 对应绑定
//	   3. 找到绑定后在该 Schema 内查用户，签发 JWT，返回 LoginResponse
//	   4. 日志记录企微 API 调用耗时
//
// @param ctx context.Context 请求上下文
// @param req WeComLoginRequest 企微登录请求
// @param clientIP string 客户端 IP
// @return *LoginResponse 登录成功响应
// @return error 当前始终返回 ErrWeComUnbound
func (s *AuthService) LoginWeCom(ctx context.Context, req WeComLoginRequest, clientIP string) (*LoginResponse, error) {
	// 骨架：企微 API 对接是 W4-3 的范畴，当前直接返回未绑定
	// _ = s.wecomCfg // W4-3 使用: wecomCfg.CorpID, wecomCfg.AgentID, wecomCfg.AppSecret
	_ = clientIP
	_ = req
	return nil, ErrWeComUnbound
}

// ChangePassword 修改密码
//
// 功能描述：在传入的事务 db（已由 TenantMiddleware 切换到正确 Schema）中，
// 校验原密码、验证新密码强度，然后更新密码哈希
//
// @param ctx context.Context 请求上下文
// @param db *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param userID string 当前用户账号（来自 JWT user_id）
// @param req ChangePasswordRequest 修改密码请求
// @return error 校验或更新失败时返回对应 sentinel error
func (s *AuthService) ChangePassword(ctx context.Context, db *gorm.DB, userID string, req ChangePasswordRequest) error {
	db = db.WithContext(ctx) // 关联 HTTP 上下文，客户端断开时自动中止 DB 操作
	var user model.User
	if err := db.Where("account = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		return fmt.Errorf("查询用户失败: %w", err)
	}

	// 校验原密码
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.OldPassword)); err != nil {
		return ErrWrongOldPassword
	}

	// 校验新密码强度
	if err := validatePasswordStrength(req.NewPassword); err != nil {
		return err
	}

	// bcrypt 哈希新密码
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码哈希生成失败: %w", err)
	}

	// 更新密码，同时将 is_first_login 置为 false
	if err := db.Model(&user).Updates(map[string]interface{}{
		"password_hash":  string(newHash),
		"is_first_login": false,
	}).Error; err != nil {
		return fmt.Errorf("更新密码失败: %w", err)
	}

	return nil
}

// GetProfile 获取当前用户信息
//
// 功能描述：在传入的事务 db（已由 TenantMiddleware 切换到正确 Schema）中，
// 查询用户基本信息、角色信息和企微绑定状态
//
// @param ctx context.Context 请求上下文
// @param db *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param userID string 当前用户账号（来自 JWT user_id）
// @return *ProfileResponse 用户信息响应
// @return error 查询失败时返回错误
func (s *AuthService) GetProfile(ctx context.Context, db *gorm.DB, userID string) (*ProfileResponse, error) {
	db = db.WithContext(ctx) // 关联 HTTP 上下文，客户端断开时自动中止 DB 操作
	var user model.User
	if err := db.Where("account = ?", userID).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("查询用户失败: %w", err)
	}

	// 查询角色信息
	var role model.Role
	if err := db.Where("role_id = ?", user.RoleID).First(&role).Error; err != nil {
		return nil, fmt.Errorf("查询角色信息失败: %w", err)
	}

	// 检查是否已绑定企微（委托给 WecomBindingRepo）
	wecomBound := false
	if _, err := s.wecomBindingRepo.FindByUserAccountWithTx(db, user.Account); err == nil {
		wecomBound = true
	}

	resp := &ProfileResponse{
		Account:      user.Account,
		Name:         user.Name,
		Role:         role.Name,
		Level:        role.Level,
		EnterpriseID: user.EnterpriseID,
		WecomBound:   wecomBound,
		IsFirstLogin: user.IsFirstLogin,
	}

	if user.Department != nil {
		resp.Department = *user.Department
	}

	return resp, nil
}

// ==================== 私有辅助函数 ====================

// isAccountLocked 检查指定账号是否已被登录锁定
//
// 功能描述：委托 LoginAttemptRepo 统计事务内最近 loginLockWindow 时间窗内失败的登录尝试次数，
// 达到或超过 loginLockThreshold 时认为账号已锁定
//
// @param tx *gorm.DB 租户 Schema 事务实例（已执行 USE）
// @param ctx context.Context 请求上下文
// @param account string 用户账号
// @return bool 已锁定返回 true
// @return error 查询失败时返回错误
func (s *AuthService) isAccountLocked(tx *gorm.DB, ctx context.Context, account string) (bool, error) {
	since := time.Now().Add(-loginLockWindow)
	count, err := s.loginAttemptRepo.CountRecentFailuresWithTx(tx, ctx, account, since)
	if err != nil {
		return false, err
	}
	return count >= loginLockThreshold, nil
}

// recordLoginAttempt 记录登录尝试（事务内）
//
// 功能描述：委托 LoginAttemptRepo 向事务内 login_attempt 表插入一条登录尝试记录。
// 写入失败时仅忽略，不影响主流程（非阻塞性操作）
//
// @param tx *gorm.DB 租户 Schema 事务实例（已执行 USE）
// @param account string 用户账号
// @param success bool 是否成功
// @param clientIP string 客户端 IP
func (s *AuthService) recordLoginAttempt(tx *gorm.DB, account string, success bool, clientIP string) {
	_ = s.loginAttemptRepo.CreateWithTx(tx, &model.LoginAttempt{
		UserAccount: account,
		Success:     success,
		IPAddress:   clientIP,
		AttemptTime: time.Now(),
	})
}

// validatePasswordStrength 校验密码强度
//
// 功能描述：密码必须满足以下要求：
//   - 长度 >= 8 位
//   - 至少包含大写字母、小写字母、数字中的两种
//
// @param password string 待校验的明文密码
// @return error 密码强度不足时返回 ErrWeakPassword
func validatePasswordStrength(password string) error {
	// 长度检查
	if len([]rune(password)) < 8 {
		return ErrWeakPassword
	}

	// 分类检查：大写字母、小写字母、数字各算一类
	hasUpper := regexp.MustCompile(`[A-Z]`).MatchString(password)
	hasLower := regexp.MustCompile(`[a-z]`).MatchString(password)
	hasDigit := regexp.MustCompile(`[0-9]`).MatchString(password)

	typeCount := 0
	if hasUpper {
		typeCount++
	}
	if hasLower {
		typeCount++
	}
	if hasDigit {
		typeCount++
	}

	if typeCount < 2 {
		return ErrWeakPassword
	}

	return nil
}
