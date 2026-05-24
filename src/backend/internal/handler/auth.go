// 认证处理器（闭包注入版本）
//
// 功能描述：处理登录、企微 OAuth 登录、修改密码、个人信息查询等认证相关 HTTP 请求。
// 每个处理器以闭包形式返回 gin.HandlerFunc，通过参数注入 AuthService，
// 内部完成请求解析、参数校验、service 调用、错误映射和响应构造。
//
// 作者：易研智云团队
// 使用场景：公开路由和租户路由的认证端点
package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// mapAuthServiceError 将 AuthService 层 error 映射为 HTTP 状态码、业务错误码和附加数据
//
// 功能描述：根据 errors.As 优先识别 LockError（携带剩余锁定时间），
// 其次用 errors.Is 匹配其他哨兵错误。ErrUserNotFound 被映射为 ErrCodeWrongPassword（不暴露用户是否存在）
//
// @param err error service 层返回的错误
// @return int HTTP 状态码（如 400/500）
// @return int 业务错误码（如 ErrCodeWrongPassword）
// @return interface{} 附加数据（LockError 时含 remainingSeconds/lockedUntil，其他情况为 nil）
func mapAuthServiceError(err error) (int, int, interface{}) {
	// 优先识别 LockError，提取剩余锁定时间信息附带到响应 data 中
	var lockErr *service.LockError
	if errors.As(err, &lockErr) {
		return http.StatusBadRequest, model.ErrCodeAccountLocked, map[string]interface{}{
			"remainingSeconds": lockErr.RemainingSeconds,
			"lockedUntil":      lockErr.LockedUntil,
		}
	}
	switch {
	case errors.Is(err, service.ErrUserNotFound):
		// 不暴露账号是否存在，统一返回"账号或密码错误"
		return http.StatusBadRequest, model.ErrCodeWrongPassword, nil
	case errors.Is(err, service.ErrAccountLocked):
		return http.StatusBadRequest, model.ErrCodeAccountLocked, nil
	case errors.Is(err, service.ErrAccountDisabled):
		return http.StatusBadRequest, model.ErrCodeAccountDisabled, nil
	case errors.Is(err, service.ErrWrongPassword):
		return http.StatusBadRequest, model.ErrCodeWrongPassword, nil
	case errors.Is(err, service.ErrWeComUnbound):
		return http.StatusBadRequest, model.ErrCodeWeComUnbound, nil
	case errors.Is(err, service.ErrWeakPassword):
		return http.StatusBadRequest, model.ErrCodeWeakPassword, nil
	case errors.Is(err, service.ErrWrongOldPassword):
		return http.StatusBadRequest, model.ErrCodeWrongOldPassword, nil
	case errors.Is(err, service.ErrOldPasswordRequired):
		return http.StatusBadRequest, model.ErrCodeOldPasswordRequired, nil
	case errors.Is(err, service.ErrEnterpriseSuspended):
		return http.StatusForbidden, model.ErrCodeEnterpriseSuspended, nil
	case errors.Is(err, service.ErrEnterpriseArchived):
		return http.StatusForbidden, model.ErrCodeEnterpriseArchived, nil
	default:
		return http.StatusInternalServerError, model.ErrCodeInternalServer, nil
	}
}

// Login 账号密码登录
//
// 功能描述：解析 JSON 请求体中的账号、密码和企业 ID，调用 AuthService.Login 完成
// 登录逻辑，成功返回 JWT Token 和用户信息
//
// @param svc *service.AuthService 认证服务实例
// @return gin.HandlerFunc HTTP 处理器
func Login(svc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("登录请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		if req.Account == "" || req.Password == "" || req.EnterpriseID == "" {
			logger.FromContext(c).Warn("登录参数校验失败", "error", "账号、密码和企业ID不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "账号、密码和企业ID不能为空")
			return
		}
		resp, err := svc.Login(c.Request.Context(), req, c.ClientIP())
		if err != nil {
			logger.FromContext(c).Warn("登录失败", "error", err, "account", req.Account, "enterpriseId", req.EnterpriseID)
			httpStatus, code, data := mapAuthServiceError(err)
			if data != nil {
				ErrorWithData(c, httpStatus, code, err.Error(), data)
			} else {
				Error(c, httpStatus, code, err.Error())
			}
			return
		}
		Success(c, resp)
	}
}

// LoginWeCom 企业微信扫码登录
//
// 功能描述：解析 JSON 请求体中的企微授权码，调用 AuthService.LoginWeCom 完成登录。
// 当前为骨架实现，始终返回未绑定错误
//
// @param svc *service.AuthService 认证服务实例
// @return gin.HandlerFunc HTTP 处理器
func LoginWeCom(svc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.WeComLoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("企微登录请求参数解析失败", "error", err, "body", string(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		if req.Code == "" {
			logger.FromContext(c).Warn("企微登录参数校验失败", "error", "授权码不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "授权码不能为空")
			return
		}
		resp, err := svc.LoginWeCom(c.Request.Context(), req, c.ClientIP())
		if err != nil {
			logger.FromContext(c).Warn("企微登录失败", "error", err)
			httpStatus, code, data := mapAuthServiceError(err)
			if data != nil {
				ErrorWithData(c, httpStatus, code, err.Error(), data)
			} else {
				Error(c, httpStatus, code, err.Error())
			}
			return
		}
		Success(c, resp)
	}
}

// WeComCallback 企业微信 OAuth 回调
//
// 功能描述：接收企业微信 OAuth 回调中的 code 参数，调用 AuthService.LoginWeCom
// 获取 Token，成功后 302 重定向到前端首页并携带 Token，失败则重定向到登录页
//
// FIXME: 前端 URL 硬编码，W4-3 应从配置读取
//
// @param svc *service.AuthService 认证服务实例
// @return gin.HandlerFunc HTTP 处理器
func WeComCallback(svc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		code := c.Query("code")
		if code == "" {
			logger.FromContext(c).Warn("企微回调缺少授权码")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "缺少授权码")
			return
		}
		// state 参数预留 OAuth CSRF 防护，W4-3 完善时加入校验
		_ = c.Query("state")

		// FIXME: 前端 URL 应从配置读取（W4-3 完善）
		frontendURL := "http://localhost:5173"

		resp, err := svc.LoginWeCom(c.Request.Context(), service.WeComLoginRequest{Code: code}, c.ClientIP())
		if err != nil {
			logger.FromContext(c).Warn("企微回调登录失败", "error", err)
			// 登录失败，重定向到前端登录页并携带错误信息
			c.Redirect(http.StatusFound, frontendURL+"/login?error="+url.QueryEscape(err.Error()))
			return
		}
		// 登录成功，重定向到前端首页并携带 Token
		c.Redirect(http.StatusFound, frontendURL+"?token="+url.QueryEscape(resp.Token))
	}
}

// ChangePassword 修改密码
//
// 功能描述：解析 JSON 请求体中的旧密码和新密码，从 gin.Context 获取 JWT user_id
// 和 TenantMiddleware 注入的事务 db，调用 AuthService.ChangePassword 完成密码修改
//
// @param svc *service.AuthService 认证服务实例
// @return gin.HandlerFunc HTTP 处理器
func ChangePassword(svc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.ChangePasswordRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("修改密码请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		if req.NewPassword == "" {
			logger.FromContext(c).Warn("修改密码参数校验失败", "error", "新密码不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "新密码不能为空")
			return
		}
		userID, exists := c.Get("user_id")
		if !exists {
			logger.FromContext(c).Error("修改密码缺少用户身份信息")
			Error(c, http.StatusInternalServerError, model.ErrCodeInternalServer, "缺少用户身份信息")
			return
		}
		uid, ok := userID.(string)
		if !ok {
			logger.FromContext(c).Error("修改密码用户身份类型无效")
			Error(c, http.StatusInternalServerError, model.ErrCodeInternalServer, "用户身份类型无效")
			return
		}
		db := c.MustGet("db").(*gorm.DB)

		if err := svc.ChangePassword(c.Request.Context(), db, uid, req); err != nil {
			logger.FromContext(c).Warn("修改密码失败", "error", err, "bodyLen", len(bodyBytes))
			httpStatus, code, data := mapAuthServiceError(err)
			if data != nil {
				ErrorWithData(c, httpStatus, code, err.Error(), data)
			} else {
				Error(c, httpStatus, code, err.Error())
			}
			return
		}
		Success(c, nil)
	}
}

// GetProfile 获取当前用户信息
//
// 功能描述：从 gin.Context 获取 JWT user_id 和 TenantMiddleware 注入的事务 db，
// 调用 AuthService.GetProfile 查询并返回用户基本信息、角色和企微绑定状态
//
// @param svc *service.AuthService 认证服务实例
// @return gin.HandlerFunc HTTP 处理器
func GetProfile(svc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, exists := c.Get("user_id")
		if !exists {
			logger.FromContext(c).Error("获取个人信息缺少用户身份信息")
			Error(c, http.StatusInternalServerError, model.ErrCodeInternalServer, "缺少用户身份信息")
			return
		}
		uid, ok := userID.(string)
		if !ok {
			logger.FromContext(c).Error("获取个人信息用户身份类型无效")
			Error(c, http.StatusInternalServerError, model.ErrCodeInternalServer, "用户身份类型无效")
			return
		}
		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.GetProfile(c.Request.Context(), db, uid)
		if err != nil {
			logger.FromContext(c).Warn("获取个人信息失败", "error", err)
			httpStatus, code, data := mapAuthServiceError(err)
			if data != nil {
				ErrorWithData(c, httpStatus, code, err.Error(), data)
			} else {
				Error(c, httpStatus, code, err.Error())
			}
			return
		}
		Success(c, resp)
	}
}
