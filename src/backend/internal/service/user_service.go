// 用户管理服务层
//
// 功能描述：封装用户创建、列表查询、信息编辑、禁用/启用的业务逻辑
// 作者：易研智云团队
// 使用场景：handler/admin.go 中 CreateUser / ListUsers / UpdateUser / DisableUser 的业务逻辑实现
package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
)

// ==================== Sentinel Errors ====================

var (
	// ErrAccountExists 账号已存在（创建用户时 account 重复）
	ErrAccountExists = errors.New("账号已存在")

	// ErrRoleNotFound 角色不存在或无效（role_id 在 role 表中不存在）
	ErrRoleNotFound = errors.New("角色不存在")

	// ErrInvalidRole 不能分配该角色（禁止分配平台级角色 R0 给租户用户）
	ErrInvalidRole = errors.New("不能分配该角色")

	// ErrCannotDisableSelf 不能禁用自己
	ErrCannotDisableSelf = errors.New("不能禁用自己")

	// ErrCannotDisableR5Admin 不能禁用超级管理员（role_id=5 为 R5 超级管理员）
	ErrCannotDisableR5Admin = errors.New("不能禁用超级管理员")

	// ErrInvalidStatus 无效的状态值（status 参数只接受 "active" / "disabled" / ""）
	ErrInvalidStatus = errors.New("无效的状态值")
)

// ==================== DTO ====================

// CreateUserRequest 创建用户请求
type CreateUserRequest struct {
	Account         string `json:"account"`         // 用户账号（必填，需唯一）
	Name            string `json:"name"`            // 用户姓名（必填）
	Department      string `json:"department"`      // 所属部门（必填）
	RoleID          int    `json:"roleId"`          // 角色ID（必填，不能为 R0）
	InitialPassword string `json:"initialPassword"` // 初始密码（可选，为空则自动生成 16 位随机密码）
}

// CreateUserResponse 创建用户响应
type CreateUserResponse struct {
	Account         string `json:"account"`         // 用户账号
	InitialPassword string `json:"initialPassword"` // 初始密码明文（仅在创建时返回一次）
}

// UpdateUserRequest 编辑用户请求
type UpdateUserRequest struct {
	Name       *string `json:"name"`       // 用户姓名（可选，nil 表示不更新）
	Department *string `json:"department"` // 所属部门（可选，nil 表示不更新）
	RoleID     *int    `json:"roleId"`     // 角色ID（可选，nil 表示不更新，不能为 R0）
}

// DisableUserRequest 禁用/启用用户请求
type DisableUserRequest struct {
	IsDisabled *bool `json:"isDisabled"` // 是否禁用（使用指针类型以区分"未传"和"传了 false"）
}

// UserListQuery 用户列表查询条件
type UserListQuery struct {
	Page       int    // 页码（默认 1）
	PageSize   int    // 每页数量（默认 20）
	Department string // 部门筛选（空表示不过滤）
	Status     string // 状态筛选："active" / "disabled" / ""
}

// UserListItem 用户列表单项
type UserListItem struct {
	Account      string `json:"account"`              // 用户账号
	Name         string `json:"name"`                 // 用户姓名
	Department   string `json:"department,omitempty"` // 所属部门（空值时不输出）
	RoleID       int    `json:"roleId"`               // 角色ID
	IsDisabled   bool   `json:"isDisabled"`           // 是否已禁用
	IsFirstLogin bool   `json:"isFirstLogin"`         // 是否首次登录
	CreatedAt    string `json:"createdAt"`            // 创建时间（RFC3339 格式）
}

// ==================== UserService ====================

// UserService 用户管理服务
//
// 功能描述：封装用户 CRUD 业务逻辑，直接使用 TenantMiddleware 注入的 tx *gorm.DB
// （已切换到租户 Schema），不依赖额外的 Repo 层
type UserService struct{}

// NewUserService 创建用户管理服务实例
//
// @param db *gorm.DB 平台 Schema 数据库实例（保留参数以备未来扩展）
// @return *UserService 用户管理服务
func NewUserService(db *gorm.DB) *UserService {
	return &UserService{}
}

// ==================== 公开方法 ====================

// CreateUser 创建用户
//
// 功能描述：在租户 Schema 事务中完成以下校验和操作：
//  1. 校验账号唯一性
//  2. 校验角色存在且非平台级角色（R0）
//  3. 校验/生成初始密码
//  4. 插入用户记录
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware，已 USE 到正确 Schema）
// @param req CreateUserRequest 创建用户请求
// @param enterpriseID string 企业 ID
// @return *CreateUserResponse 创建成功响应（含账号和明文初始密码）
// @return error 校验或插入失败时返回对应 sentinel error
func (s *UserService) CreateUser(ctx context.Context, tx *gorm.DB, req CreateUserRequest, enterpriseID string) (*CreateUserResponse, error) {
	tx = tx.WithContext(ctx)

	// 1. 检查账号唯一性
	var existing model.User
	err := tx.Where("account = ?", req.Account).First(&existing).Error
	if err == nil {
		return nil, ErrAccountExists
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		slog.Error("CreateUser-查询账号唯一性失败", "error", err, "account", req.Account)
		return nil, err
	}

	// 2. 查询角色，禁止分配平台级角色
	var role model.Role
	if err := tx.Where("role_id = ?", req.RoleID).First(&role).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoleNotFound
		}
		slog.Error("CreateUser-查询角色失败", "error", err, "roleId", req.RoleID)
		return nil, err
	}
	if role.Level == "platform" {
		return nil, ErrInvalidRole
	}

	// 3. 处理密码：显式提供则校验强度，否则自动生成 16 位随机密码
	plainPassword := req.InitialPassword
	if plainPassword != "" {
		if err := validatePasswordStrength(plainPassword); err != nil {
			return nil, err
		}
	} else {
		generated, err := generatePassword(16)
		if err != nil {
			slog.Error("CreateUser-生成随机密码失败", "error", err)
			return nil, err
		}
		plainPassword = generated
	}

	// 4. bcrypt 哈希密码
	hash, err := bcrypt.GenerateFromPassword([]byte(plainPassword), bcrypt.DefaultCost)
	if err != nil {
		slog.Error("CreateUser-密码哈希生成失败", "error", err)
		return nil, err
	}

	// 5. 插入用户
	user := model.User{
		Account:      req.Account,
		PasswordHash: string(hash),
		Name:         req.Name,
		EnterpriseID: enterpriseID,
		Department:   &req.Department,
		RoleID:       req.RoleID,
		IsFirstLogin: true,
		IsDisabled:   false,
	}
	if err := tx.Create(&user).Error; err != nil {
		slog.Error("CreateUser-插入用户记录失败", "error", err, "account", req.Account)
		return nil, err
	}

	return &CreateUserResponse{
		Account:         req.Account,
		InitialPassword: plainPassword,
	}, nil
}

// ListUsers 查询用户列表
//
// 功能描述：支持按部门、状态（启用/禁用）筛选，分页查询用户列表，
// 按创建时间倒序排列
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param query UserListQuery 查询条件
// @return *model.PageResponse 分页响应（List 为 []UserListItem）
// @return error 查询失败或 status 值无效时返回错误
func (s *UserService) ListUsers(ctx context.Context, tx *gorm.DB, query UserListQuery) (*model.PageResponse, error) {
	tx = tx.WithContext(ctx)

	// 构建查询
	db := tx.Model(&model.User{})

	if query.Department != "" {
		db = db.Where("department = ?", query.Department)
	}
	switch query.Status {
	case "":
		// 全部，不加过滤条件
	case "active":
		db = db.Where("is_disabled = ?", false)
	case "disabled":
		db = db.Where("is_disabled = ?", true)
	default:
		return nil, ErrInvalidStatus
	}

	// 计数
	var total int64
	if err := db.Count(&total).Error; err != nil {
		slog.Error("ListUsers-统计用户总数失败", "error", err)
		return nil, err
	}

	// 分页查询
	var users []model.User
	offset := (query.Page - 1) * query.PageSize
	if err := db.Offset(offset).Limit(query.PageSize).Order("created_at DESC").Find(&users).Error; err != nil {
		slog.Error("ListUsers-分页查询用户失败", "error", err)
		return nil, err
	}

	// 转换为 DTO 列表
	list := make([]UserListItem, 0, len(users))
	for _, u := range users {
		item := UserListItem{
			Account:      u.Account,
			Name:         u.Name,
			RoleID:       u.RoleID,
			IsDisabled:   u.IsDisabled,
			IsFirstLogin: u.IsFirstLogin,
			CreatedAt:    u.CreatedAt.Format(time.RFC3339),
		}
		if u.Department != nil {
			item.Department = *u.Department
		}
		list = append(list, item)
	}

	return &model.PageResponse{
		List:     list,
		Total:    total,
		Page:     query.Page,
		PageSize: query.PageSize,
	}, nil
}

// UpdateUser 编辑用户信息
//
// 功能描述：根据 targetAccount 查找用户，仅更新请求中非 nil 的字段。
// 若 roleID 被设置则校验角色存在且非平台级角色。
// 若所有字段均为 nil 则直接返回 nil（非错误，无字段需要更新）
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param targetAccount string 目标用户账号（来自 URL 路径参数）
// @param req UpdateUserRequest 编辑请求（所有字段为可选指针）
// @return error 用户不存在、角色无效或 DB 操作失败时返回错误
func (s *UserService) UpdateUser(ctx context.Context, tx *gorm.DB, targetAccount string, req UpdateUserRequest) error {
	tx = tx.WithContext(ctx)

	var user model.User
	if err := tx.Where("account = ?", targetAccount).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		slog.Error("UpdateUser-查询用户失败", "error", err, "account", targetAccount)
		return err
	}

	// 构建更新字段
	updates := make(map[string]interface{})

	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Department != nil {
		updates["department"] = *req.Department
	}
	if req.RoleID != nil {
		// 校验角色存在且非平台级
		var role model.Role
		if err := tx.Where("role_id = ?", *req.RoleID).First(&role).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRoleNotFound
			}
			slog.Error("UpdateUser-查询角色失败", "error", err, "roleId", *req.RoleID)
			return err
		}
		if role.Level == "platform" {
			return ErrInvalidRole
		}
		updates["role_id"] = *req.RoleID
	}

	// 无字段需要更新，非错误，直接返回
	if len(updates) == 0 {
		return nil
	}

	if err := tx.Model(&user).Updates(updates).Error; err != nil {
		slog.Error("UpdateUser-更新用户信息失败", "error", err, "account", targetAccount)
		return err
	}
	return nil
}

// DisableUser 禁用/启用用户
//
// 功能描述：根据 targetAccount 查找用户，禁止禁用自己或 R5 超级管理员，
// 然后更新 is_disabled 字段
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param targetAccount string 目标用户账号（来自 URL 路径参数）
// @param operatorAccount string 操作者账号（来自 JWT user_id）
// @param req DisableUserRequest 禁用/启用请求
// @return error 用户不存在、尝试禁用自己、尝试禁用 R5 或 DB 操作失败时返回错误
func (s *UserService) DisableUser(ctx context.Context, tx *gorm.DB, targetAccount string, operatorAccount string, req DisableUserRequest) error {
	tx = tx.WithContext(ctx)

	var user model.User
	if err := tx.Where("account = ?", targetAccount).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrUserNotFound
		}
		slog.Error("DisableUser-查询用户失败", "error", err, "account", targetAccount)
		return err
	}

	// 不能禁用自己
	if targetAccount == operatorAccount {
		return ErrCannotDisableSelf
	}

	// 不能禁用 R5 超级管理员（role_id = 5）
	if user.RoleID == 5 {
		return ErrCannotDisableR5Admin
	}

	if err := tx.Model(&user).Update("is_disabled", *req.IsDisabled).Error; err != nil {
		slog.Error("DisableUser-更新用户禁用状态失败", "error", err, "account", targetAccount)
		return err
	}
	return nil
}

// 注意：generatePassword 定义于 platform_service.go，validatePasswordStrength 定义于 auth_service.go
// ErrUserNotFound 定义于 auth_service.go，均在同一 package 内直接引用
