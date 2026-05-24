// 平台管理处理器（闭包注入版本）
//
// 功能描述：处理企业入驻、状态管理、平台监控等平台层 HTTP 请求。
// 每个处理器以闭包形式返回 gin.HandlerFunc，通过参数注入 PlatformService，
// 内部完成请求解析、参数校验、service 调用、错误映射和响应构造。
//
// 作者：易研智云团队
// 使用场景：R0 服务商操作平台管理后台
package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// mapServiceError 将 service 层 sentinel error 映射为 HTTP 状态码和业务错误码
//
// 功能描述：根据 errors.Is 匹配 service 层定义的哨兵错误，返回对应的 HTTP 状态码
// 和业务错误码，供 handler 统一构造错误响应
//
// @param err error service 层返回的错误
// @return int HTTP 状态码（如 400/404/500）
// @return int 业务错误码（如 ErrCodeTaxIDDuplicate）
func mapServiceError(err error) (int, int) {
	switch {
	case errors.Is(err, service.ErrTaxIDDuplicate):
		return http.StatusBadRequest, model.ErrCodeTaxIDDuplicate
	case errors.Is(err, service.ErrEnterpriseNotFound):
		return http.StatusNotFound, model.ErrCodeNotFound
	case errors.Is(err, service.ErrInvalidStatusTransition):
		return http.StatusBadRequest, model.ErrCodeEnterpriseStatusInvalid
	case errors.Is(err, service.ErrInvalidLogLevel):
		return http.StatusBadRequest, model.ErrCodeParamValidation
	case errors.Is(err, service.ErrSchemaCreationFailed):
		return http.StatusInternalServerError, model.ErrCodeSchemaCreationFailed
	default:
		return http.StatusInternalServerError, model.ErrCodeInternalServer
	}
}

// CreateEnterprise 企业入驻
//
// 功能描述：解析入驻请求参数，校验必填字段，调用 PlatformService.OnboardEnterprise
// 完成企业注册、Schema 创建和管理员创建，成功返回 201
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func CreateEnterprise(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.OnboardRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("入驻请求参数解析失败", "error", err, "body", string(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		// 参数校验（从 service 层上移到 handler 层，确保返回 400 而非 500）
		if strings.TrimSpace(req.Name) == "" {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "name", "value", req.Name, "reason", "企业名称不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "企业名称不能为空")
			return
		}
		if len([]rune(req.Name)) > 200 {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "name", "value", req.Name, "reason", "企业名称最长200字符")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "企业名称最长200字符")
			return
		}
		if strings.TrimSpace(req.TaxID) == "" {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "taxId", "value", req.TaxID, "reason", "企业税号不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "企业税号不能为空")
			return
		}
		if len([]rune(req.TaxID)) > 50 {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "taxId", "value", req.TaxID, "reason", "企业税号最长50字符")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "企业税号最长50字符")
			return
		}
		if strings.TrimSpace(req.Industry) == "" {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "industry", "value", req.Industry, "reason", "行业分类不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "行业分类不能为空")
			return
		}
		if len([]rune(req.Industry)) > 50 {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "industry", "value", req.Industry, "reason", "行业分类最长50字符")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "行业分类最长50字符")
			return
		}
		// 到期时间校验：不能早于当前时间
		if req.ExpiredAt != nil && req.ExpiredAt.Before(time.Now()) {
			logger.FromContext(c).Warn("入驻参数校验失败", "field", "expiredAt", "value", req.ExpiredAt, "reason", "到期时间不能早于当前时间")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "到期时间不能早于当前时间")
			return
		}
		userID, _ := c.Get("user_id")
		operatorID, _ := userID.(string)
		resp, err := svc.OnboardEnterprise(c.Request.Context(), req, operatorID, c.ClientIP())
		if err != nil {
			logger.FromContext(c).Error("企业入驻失败", "error", err, "name", req.Name, "taxId", req.TaxID)
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		c.JSON(http.StatusCreated, model.NewSuccessResponse(resp))
	}
}

// ListEnterprises 企业列表分页查询
//
// 功能描述：解析分页参数和筛选条件，调用 PlatformService.ListEnterprises 分页查询
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func ListEnterprises(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
		status := c.Query("status")
		keyword := c.Query("keyword")
		resp, err := svc.ListEnterprises(c.Request.Context(), page, pageSize, status, keyword)
		if err != nil {
			logger.FromContext(c).Error("查询企业列表失败", "error", err)
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		Success(c, resp)
	}
}

// GetEnterprise 企业详情
//
// 功能描述：从路径参数获取企业 ID，调用 PlatformService.GetEnterpriseDetail
// 查询企业基础信息、活跃用户数和数据行数
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func GetEnterprise(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		resp, err := svc.GetEnterpriseDetail(c.Request.Context(), id)
		if err != nil {
			if errors.Is(err, service.ErrEnterpriseNotFound) {
				logger.FromContext(c).Warn("企业详情查询-企业不存在", "id", id)
			} else {
				logger.FromContext(c).Error("查询企业详情失败", "error", err, "id", id)
			}
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		Success(c, resp)
	}
}

// UpdateEnterpriseStatus 更新企业状态
//
// 功能描述：解析路径参数和请求体，校验目标状态合法性（仅允许 active/suspended/archived），
// 调用 PlatformService.UpdateEnterpriseStatus 执行状态机校验和变更
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func UpdateEnterpriseStatus(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.UpdateStatusRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("更新企业状态请求参数解析失败", "error", err, "body", string(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		validStatuses := map[string]bool{"active": true, "suspended": true, "archived": true}
		if !validStatuses[req.Status] {
			logger.FromContext(c).Warn("更新企业状态参数校验失败", "value", req.Status, "status", req.Status)
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "状态值无效，只允许 active/suspended/archived")
			return
		}
		userID, _ := c.Get("user_id")
		operatorID, _ := userID.(string)
		if err := svc.UpdateEnterpriseStatus(c.Request.Context(), id, req, operatorID, c.ClientIP()); err != nil {
			logger.FromContext(c).Error("更新企业状态失败", "error", err, "enterpriseId", id, "status", req.Status)
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		Success(c, nil)
	}
}

// PlatformMonitor 平台监控
//
// 功能描述：调用 PlatformService.GetPlatformMonitor 获取平台运营指标，
// 包括企业总数、活跃企业数、用户总数等
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func PlatformMonitor(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		resp, err := svc.GetPlatformMonitor(c.Request.Context())
		if err != nil {
			logger.FromContext(c).Error("获取平台监控指标失败", "error", err)
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		Success(c, resp)
	}
}

// UpdatePlatformConfig 更新平台配置
//
// 功能描述：解析请求体，调用 PlatformService.UpdatePlatformConfig 校验并持久化
// 平台配置（当前仅支持日志级别），返回更新后的配置
//
// @param svc *service.PlatformService 平台服务实例
// @return gin.HandlerFunc HTTP 处理器
func UpdatePlatformConfig(svc *service.PlatformService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req service.PlatformConfigRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("更新平台配置请求参数解析失败", "error", err)
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}
		resp, err := svc.UpdatePlatformConfig(c.Request.Context(), req)
		if err != nil {
			logger.FromContext(c).Error("更新平台配置失败", "error", err)
			httpStatus, code := mapServiceError(err)
			Error(c, httpStatus, code, err.Error())
			return
		}
		Success(c, resp)
	}
}
