// F1 项目管理处理器（闭包注入版本）
//
// 功能描述：处理项目 CRUD、状态流转、变更审批等 HTTP 请求。
// W5-1 实现 4 个核心 CRUD 端点（CreateProject / ListProjects / GetProject / UpdateProject），
// 其余 7 个端点（审批/暂停/恢复/结项/验收/变更/附件）为 W6-1 保留桩。
// 每个处理器以闭包形式返回 gin.HandlerFunc，通过参数注入 ProjectService。
//
// 作者：易研智云团队
// 使用场景：R1 项目经理操作项目管理功能
package handler

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
	"yiyan-backend/internal/service"
)

// mapProjectServiceError 将 ProjectService 层 sentinel error 映射为 HTTP 状态码和业务错误码
//
// 功能描述：根据 errors.Is 匹配各哨兵错误，返回对应的 HTTP 状态码。
// ErrProjectCodeDuplicate 使用 409 Conflict（区分于 400 参数错误），
// ErrProjectNotFound 使用 404，业务校验错误使用 400。
//
// @param err error service 层返回的错误
// @return int HTTP 状态码
// @return int 业务错误码
func mapProjectServiceError(err error) (int, int) {
	switch {
	case errors.Is(err, service.ErrProjectCodeDuplicate):
		return http.StatusConflict, model.ErrCodeProjectCodeDuplicate
	case errors.Is(err, service.ErrProjectNotFound):
		return http.StatusNotFound, model.ErrCodeNotFound
	case errors.Is(err, service.ErrProjectNotActive):
		return http.StatusBadRequest, model.ErrCodeProjectInvalidState
	case errors.Is(err, service.ErrInvalidDates),
		errors.Is(err, service.ErrNoBudgetItems),
		errors.Is(err, service.ErrInvalidProjectType),
		errors.Is(err, service.ErrInvalidBudgetCategory):
		return http.StatusBadRequest, model.ErrCodeParamValidation
	default:
		return http.StatusInternalServerError, model.ErrCodeInternalServer
	}
}

// CreateProject 创建项目
//
// 功能描述：解析 JSON 请求体，校验必填字段（ProjectCode/Name/Type/StartDate/EndDate/至少一项BudgetItems），
// 从 gin.Context 获取事务 db 和操作者 user_id，调用 ProjectService.CreateProject 创建项目。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func CreateProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.CreateProjectRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("创建项目请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 手动校验必填字段（TrimSpace 防止纯空格绕过）
		if strings.TrimSpace(req.ProjectCode) == "" || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Type) == "" {
			logger.FromContext(c).Warn("创建项目参数校验失败", "field", "projectCode/name/type", "reason", "必填字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目编号、名称和类型不能为空")
			return
		}
		if req.StartDate == "" || req.EndDate == "" {
			logger.FromContext(c).Warn("创建项目参数校验失败", "field", "startDate/endDate", "reason", "开始日期和结束日期不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "开始日期和结束日期不能为空")
			return
		}
		if len(req.BudgetItems) == 0 {
			logger.FromContext(c).Warn("创建项目参数校验失败", "field", "budgetItems", "reason", "预算明细不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "至少需要一项预算明细")
			return
		}

		db := c.MustGet("db").(*gorm.DB)
		userID, _ := c.Get("user_id")
		operatorAccount, _ := userID.(string)

		resp, err := svc.CreateProject(c.Request.Context(), db, operatorAccount, req)
		if err != nil {
			if errors.Is(err, service.ErrProjectCodeDuplicate) {
				logger.FromContext(c).Warn("创建项目-项目编号重复", "error", err, "projectCode", req.ProjectCode)
			} else {
				logger.FromContext(c).Error("创建项目失败", "error", err, "projectCode", req.ProjectCode)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		c.JSON(http.StatusCreated, model.NewSuccessResponse(resp))
	}
}

// ListProjects 项目列表
//
// 功能描述：解析查询参数 page/status/type/keyword，从 gin.Context 获取事务 db，
// 调用 ProjectService.ListProjects 分页查询项目列表。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ListProjects(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
		pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
		status := c.Query("status")
		projectType := c.Query("type")
		keyword := c.Query("keyword")

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.ListProjects(c.Request.Context(), db, page, pageSize, status, projectType, keyword)
		if err != nil {
			logger.FromContext(c).Error("查询项目列表失败", "error", err)
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// GetProject 项目详情
//
// 功能描述：解析 URL 路径参数 :project_id，从 gin.Context 获取事务 db，
// 调用 ProjectService.GetProject 查询项目详情。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func GetProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("获取项目详情-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.GetProject(c.Request.Context(), db, projectID)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("获取项目详情-项目不存在", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("获取项目详情失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// UpdateProject 编辑项目
//
// 功能描述：解析 URL 路径参数 :project_id 和 JSON 请求体（所有字段可选指针），
// 从 gin.Context 获取事务 db，调用 ProjectService.UpdateProject 部分更新项目。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func UpdateProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("编辑项目-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.UpdateProjectRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("编辑项目请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 校验至少提供一个更新字段
		if req.Name == nil && req.Type == nil && req.StartDate == nil &&
			req.EndDate == nil && req.BudgetItems == nil {
			logger.FromContext(c).Warn("编辑项目参数校验失败", "error", "至少需要提供一个更新字段")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "至少需要提供一个更新字段")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.UpdateProject(c.Request.Context(), db, projectID, req)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("编辑项目-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrProjectNotActive) {
				logger.FromContext(c).Warn("编辑项目-项目状态不允许编辑", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("编辑项目失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// ==================== W6-1 保留桩 ====================

// ApproveProject 审批项目（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ApproveProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// SuspendProject 暂停项目（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func SuspendProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// ResumeProject 恢复项目（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ResumeProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// CompleteProject 申请结项（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func CompleteProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// AcceptProject 验收项目（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func AcceptProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// ChangeProject 项目变更申请（W6-1 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ChangeProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}

// UploadAttachment 上传附件（W5-5 实现）
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func UploadAttachment(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) { NotImplemented(c) }
}
