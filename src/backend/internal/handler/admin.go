// F7 系统管理处理器（闭包注入版本）
//
// 功能描述：处理用户管理、角色权限、审批流配置、科目配置、操作日志等 HTTP 请求。
// CreateUser / ListUsers / UpdateUser / DisableUser 已从占位桩重构为闭包注入模式，
// 通过参数注入 UserService，内部完成请求解析、参数校验、service 调用、错误映射和响应构造。
//
// 作者：易研智云团队
// 使用场景：R5 系统管理员操作系统管理后台
package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// mapUserServiceError 将 UserService 层 error 映射为 HTTP 状态码和业务错误码
//
// 功能描述：根据 errors.Is 匹配各哨兵错误，返回对应的 HTTP 状态码和业务错误码。
// ErrUserNotFound 映射为 ErrCodeUserNotFound（4505），ErrAccountExists 映射为 ErrCodeAccountExists（4501）等。
//
// @param err error service 层返回的错误
// @return int HTTP 状态码（如 400/500）
// @return int 业务错误码（如 ErrCodeUserNotFound）
func mapUserServiceError(err error) (int, int) {
	switch {
	case errors.Is(err, service.ErrAccountExists):
		return http.StatusBadRequest, model.ErrCodeAccountExists
	case errors.Is(err, service.ErrRoleNotFound):
		return http.StatusBadRequest, model.ErrCodeRoleNotFound
	case errors.Is(err, service.ErrInvalidRole):
		return http.StatusBadRequest, model.ErrCodeInvalidRole
	case errors.Is(err, service.ErrCannotDisableSelf):
		return http.StatusBadRequest, model.ErrCodeCannotDisableSelf
	case errors.Is(err, service.ErrCannotDisableR5Admin):
		return http.StatusBadRequest, model.ErrCodeCannotDisableR5Admin
	case errors.Is(err, service.ErrUserNotFound):
		return http.StatusBadRequest, model.ErrCodeUserNotFound
	case errors.Is(err, service.ErrInvalidStatus):
		return http.StatusBadRequest, model.ErrCodeParamValidation
	case errors.Is(err, service.ErrWeakPassword):
		return http.StatusBadRequest, model.ErrCodeWeakPassword
	default:
		return http.StatusInternalServerError, model.ErrCodeInternalServer
	}
}

// CreateUser 创建用户
//
// 功能描述：解析 JSON 请求体中的账号、姓名、部门、角色 ID 和可选初始密码，
// 从 gin.Context 获取 enterprise_id 和事务 db，调用 UserService.CreateUser 创建用户。
//
// @param svc *service.UserService 用户管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func CreateUser(svc *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.CreateUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("创建用户请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		if req.Account == "" || req.Name == "" || req.Department == "" || req.RoleID == 0 {
			logger.FromContext(c).Warn("创建用户参数校验失败", "error", "账号、姓名、部门和角色ID不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "账号、姓名、部门和角色ID不能为空")
			return
		}
		enterpriseID, _ := c.Get("enterprise_id")
		eid, _ := enterpriseID.(string)
		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.CreateUser(c.Request.Context(), db, req, eid)
		if err != nil {
			httpStatus, code := mapUserServiceError(err)
			if httpStatus >= 500 {
				logger.FromContext(c).Error("创建用户失败", "error", err, "account", req.Account)
			} else {
				logger.FromContext(c).Warn("创建用户失败", "error", err, "account", req.Account)
			}
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		c.JSON(http.StatusCreated, model.NewSuccessResponse(resp))
	}
}

// ListUsers 用户列表
//
// 功能描述：解析查询参数 page、pageSize、department、status，
// 从 gin.Context 获取事务 db，调用 UserService.ListUsers 查询用户列表。
//
// @param svc *service.UserService 用户管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ListUsers(svc *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		if page < 1 {
			page = 1
		}
		pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
		if pageSize < 1 {
			pageSize = 20
		}
		if pageSize > 100 {
			pageSize = 100
		}
		db := c.MustGet("db").(*gorm.DB)

		query := service.UserListQuery{
			Page:       page,
			PageSize:   pageSize,
			Department: c.Query("department"),
			Status:     c.Query("status"),
		}
		resp, err := svc.ListUsers(c.Request.Context(), db, query)
		if err != nil {
			httpStatus, code := mapUserServiceError(err)
			if httpStatus >= 500 {
				logger.FromContext(c).Error("查询用户列表失败", "error", err)
			} else {
				logger.FromContext(c).Warn("查询用户列表失败", "error", err)
			}
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// UpdateUser 编辑用户
//
// 功能描述：解析 URL 路径参数 :account 获取目标用户账号，解析 JSON 请求体中的可选更新字段，
// 从 gin.Context 获取事务 db，调用 UserService.UpdateUser 更新用户信息。
//
// @param svc *service.UserService 用户管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func UpdateUser(svc *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		targetAccount := c.Param("account")
		if targetAccount == "" {
			logger.FromContext(c).Warn("编辑用户缺少账号参数")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "缺少用户账号参数")
			return
		}
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.UpdateUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("编辑用户请求参数解析失败", "error", err, "body", string(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		// 至少需要一个有效字段
		if req.Name == nil && req.Department == nil && req.RoleID == nil {
			logger.FromContext(c).Warn("编辑用户参数校验失败", "error", "至少需要提供一个更新字段")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "至少需要提供一个更新字段")
			return
		}
		db := c.MustGet("db").(*gorm.DB)

		if err := svc.UpdateUser(c.Request.Context(), db, targetAccount, req); err != nil {
			httpStatus, code := mapUserServiceError(err)
			if httpStatus >= 500 {
				logger.FromContext(c).Error("编辑用户失败", "error", err, "account", targetAccount)
			} else {
				logger.FromContext(c).Warn("编辑用户失败", "error", err, "account", targetAccount)
			}
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, nil)
	}
}

// DisableUser 禁用/启用用户
//
// 功能描述：解析 URL 路径参数 :account 获取目标用户账号，解析 JSON 请求体中的 isDisabled 字段，
// 从 gin.Context 获取事务 db 和操作者 user_id，调用 UserService.DisableUser 更新用户禁用状态。
//
// @param svc *service.UserService 用户管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func DisableUser(svc *service.UserService) gin.HandlerFunc {
	return func(c *gin.Context) {
		targetAccount := c.Param("account")
		if targetAccount == "" {
			logger.FromContext(c).Warn("禁用用户缺少账号参数")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "缺少用户账号参数")
			return
		}
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.DisableUserRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("禁用用户请求参数解析失败", "error", err, "body", string(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		if req.IsDisabled == nil {
			logger.FromContext(c).Warn("禁用用户参数校验失败", "error", "isDisabled字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "isDisabled 字段不能为空")
			return
		}
		operatorID, _ := c.Get("user_id")
		operatorAccount, _ := operatorID.(string)
		db := c.MustGet("db").(*gorm.DB)

		if err := svc.DisableUser(c.Request.Context(), db, targetAccount, operatorAccount, req); err != nil {
			httpStatus, code := mapUserServiceError(err)
			if httpStatus >= 500 {
				logger.FromContext(c).Error("禁用用户失败", "error", err, "account", targetAccount)
			} else {
				logger.FromContext(c).Warn("禁用用户失败", "error", err, "account", targetAccount)
			}
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, nil)
	}
}

// ListRoles 角色列表
func ListRoles(c *gin.Context) { NotImplemented(c) }

// UpdateRoles 更新角色权限
func UpdateRoles(c *gin.Context) { NotImplemented(c) }

// ListDepartments 部门列表
func ListDepartments(c *gin.Context) { NotImplemented(c) }

// CreateDepartment 创建部门
func CreateDepartment(c *gin.Context) { NotImplemented(c) }

// UpdateDepartment 编辑部门
func UpdateDepartment(c *gin.Context) { NotImplemented(c) }

// GetApprovalFlow 获取审批流配置
func GetApprovalFlow(c *gin.Context) { NotImplemented(c) }

// UpdateApprovalFlow 更新审批流配置
func UpdateApprovalFlow(c *gin.Context) { NotImplemented(c) }

// ListSubjects 科目列表
func ListSubjects(c *gin.Context) { NotImplemented(c) }

// UpdateSubjects 更新科目配置
func UpdateSubjects(c *gin.Context) { NotImplemented(c) }

// ListAuditLogs 操作日志
func ListAuditLogs(c *gin.Context) { NotImplemented(c) }

// GetAPIConfig 接口配置
func GetAPIConfig(c *gin.Context) { NotImplemented(c) }

// UpdateAPIConfig 更新接口配置
func UpdateAPIConfig(c *gin.Context) { NotImplemented(c) }
