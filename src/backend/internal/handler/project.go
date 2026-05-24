// F1 项目管理处理器（闭包注入版本）
//
// 功能描述：处理项目 CRUD、状态流转、变更审批、附件上传等 HTTP 请求。
// W5-1 实现 4 个核心 CRUD 端点（CreateProject / ListProjects / GetProject / UpdateProject），
// W5-2 实现 4 个状态操作端点（SuspendProject / ResumeProject / CompleteProject / AcceptProject），
// 其余端点（审批/变更/附件）为后续迭代保留桩。
//
// 作者：易研智云团队
// 使用场景：R1 项目经理操作项目管理功能
package handler

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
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
	case errors.Is(err, service.ErrInvalidStateTransition):
		return http.StatusBadRequest, model.ErrCodeProjectInvalidState
	case errors.Is(err, service.ErrChangeNoDiff):
		return http.StatusBadRequest, model.ErrCodeParamValidation
	case errors.Is(err, service.ErrInvalidDates),
		errors.Is(err, service.ErrNoBudgetItems),
		errors.Is(err, service.ErrInvalidProjectType),
		errors.Is(err, service.ErrInvalidBudgetCategory),
		errors.Is(err, service.ErrInvalidFileType),
		errors.Is(err, service.ErrFileSizeExceeded):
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

// ==================== 状态操作 & 保留桩 ====================

// ApproveProject 审批项目
//
// 功能描述：解析 URL 参数 :project_id 和 JSON 请求体 {approved, comment}，
// 校验 approved 字段存在，从 gin.Context 获取 db 和 operatorAccount，
// 调用 ProjectService.ApproveProject 审批项目（通过/驳回）。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ApproveProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("审批项目-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.ApproveProjectRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("审批项目请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 校验 approved 字段存在（bool 零值为 false，需通过 JSON 是否传了该字段判断）
		if !strings.Contains(string(bodyBytes), "\"approved\"") {
			logger.FromContext(c).Warn("审批项目参数校验失败", "reason", "approved 字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "审批结果不能为空")
			return
		}

		db := c.MustGet("db").(*gorm.DB)
		userID, _ := c.Get("user_id")
		operatorAccount, _ := userID.(string)

		resp, err := svc.ApproveProject(c.Request.Context(), db, projectID,
			req.Approved, req.Comment, operatorAccount)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("审批项目-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrInvalidStateTransition) {
				logger.FromContext(c).Warn("审批项目-状态不允许", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("审批项目失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// SuspendProject 暂停项目
//
// 功能描述：解析 URL 路径参数 :project_id，从 gin.Context 获取事务 db，
// 调用 ProjectService.SuspendProject 将项目状态从 active 变更为 suspended。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func SuspendProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("暂停项目-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.SuspendProject(c.Request.Context(), db, projectID)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("暂停项目-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrInvalidStateTransition) {
				logger.FromContext(c).Warn("暂停项目-状态不允许", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("暂停项目失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// ResumeProject 恢复项目
//
// 功能描述：解析 URL 路径参数 :project_id，从 gin.Context 获取事务 db，
// 调用 ProjectService.ResumeProject 将项目状态从 suspended 变更为 active。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ResumeProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("恢复项目-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.ResumeProject(c.Request.Context(), db, projectID)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("恢复项目-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrInvalidStateTransition) {
				logger.FromContext(c).Warn("恢复项目-状态不允许", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("恢复项目失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// CompleteProject 申请结项
//
// 功能描述：解析 URL 路径参数 :project_id，从 multipart form 中获取上传文件，
// 合并 report_attachment 和 supporting_attachments 字段的文件，
// 调用 ProjectService.ApplyComplete 将项目状态从 active 变更为 pending_acceptance
// 并保存上传的结项附件。
//
// @param svc *service.ProjectService 项目管理服务实例
// @param uploadDir string 上传根目录
// @param maxSizeMB int64 单文件最大大小（MB）
// @return gin.HandlerFunc HTTP 处理器
func CompleteProject(svc *service.ProjectService, uploadDir string, maxSizeMB int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("申请结项-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		// 解析 multipart form
		var files []*multipart.FileHeader
		if err := c.Request.ParseMultipartForm(maxSizeMB * 1024 * 1024); err == nil {
			if c.Request.MultipartForm != nil {
				// 合并 report_attachment 和 supporting_attachments 字段的文件
				if reportFiles, ok := c.Request.MultipartForm.File["report_attachment"]; ok {
					files = append(files, reportFiles...)
				}
				if supportFiles, ok := c.Request.MultipartForm.File["supporting_attachments"]; ok {
					files = append(files, supportFiles...)
				}
			}
		}

		resp, err := svc.ApplyComplete(c.Request.Context(), db, projectID, files, uploadDir, maxSizeMB)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("申请结项-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrInvalidStateTransition) {
				logger.FromContext(c).Warn("申请结项-状态不允许", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("申请结项失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// AcceptProject 验收项目
//
// 功能描述：解析 URL 路径参数 :project_id 和 JSON 请求体 {accepted, comment}，
// 从 gin.Context 获取事务 db，调用 ProjectService.AcceptProject 验收项目（通过/驳回）。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func AcceptProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("验收项目-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.AcceptProjectRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("验收项目请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 校验 accepted 字段存在
		if !strings.Contains(string(bodyBytes), "\"accepted\"") {
			logger.FromContext(c).Warn("验收项目参数校验失败", "reason", "accepted 字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "验收结果不能为空")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		resp, err := svc.AcceptProject(c.Request.Context(), db, projectID, req.Accepted, req.Comment)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("验收项目-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrInvalidStateTransition) {
				logger.FromContext(c).Warn("验收项目-状态不允许", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("验收项目失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// ChangeProject 项目变更申请
//
// 功能描述：解析 URL 路径参数 :project_id 和 JSON 请求体（ChangeRequestRequest），
// 校验 reason 非空，从 gin.Context 获取 db 和 operatorAccount，
// 调用 ProjectService.ApplyChange 提交变更申请。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ChangeProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("变更申请-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.ChangeRequestRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("变更申请请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 校验 reason 非空
		if strings.TrimSpace(req.Reason) == "" {
			logger.FromContext(c).Warn("变更申请参数校验失败", "reason", "reason 字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "变更原因不能为空")
			return
		}

		db := c.MustGet("db").(*gorm.DB)
		userID, _ := c.Get("user_id")
		operatorAccount, _ := userID.(string)

		resp, err := svc.ApplyChange(c.Request.Context(), db, projectID, req, operatorAccount)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("变更申请-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrProjectNotActive) {
				logger.FromContext(c).Warn("变更申请-项目状态不允许", "projectId", projectID)
			} else if errors.Is(err, service.ErrChangeNoDiff) {
				logger.FromContext(c).Warn("变更申请-无实际差异", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("变更申请失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// ChangeApproveProject 变更审批
//
// 功能描述：解析 URL 路径参数 :project_id 和 JSON 请求体 {approved, comment}，
// 从 gin.Context 获取 db 和 operatorAccount，
// 调用 ProjectService.ApproveChange 审批变更申请（通过/驳回）。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func ChangeApproveProject(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("变更审批-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		bodyBytes, _ := io.ReadAll(c.Request.Body)
		c.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
		var req service.ChangeApproveRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			logger.FromContext(c).Warn("变更审批请求参数解析失败", "error", err, "bodyLen", len(bodyBytes))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请求参数格式错误")
			return
		}

		// 校验 approved 字段存在
		if !strings.Contains(string(bodyBytes), "\"approved\"") {
			logger.FromContext(c).Warn("变更审批参数校验失败", "reason", "approved 字段不能为空")
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "审批结果不能为空")
			return
		}

		db := c.MustGet("db").(*gorm.DB)
		userID, _ := c.Get("user_id")
		operatorAccount, _ := userID.(string)

		resp, err := svc.ApproveChange(c.Request.Context(), db, projectID, req, operatorAccount)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("变更审批-项目不存在", "projectId", projectID)
			} else if errors.Is(err, service.ErrChangeNoDiff) {
				logger.FromContext(c).Warn("变更审批-无待审批变更", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("变更审批失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// UploadAttachment 上传项目附件
//
// 功能描述：解析 URL 路径参数 :project_id，从 multipart form 中读取文件，
// 校验 MIME 类型和文件大小后存储文件并创建附件记录。
//
// @param svc *service.ProjectService 项目管理服务实例
// @param uploadDir string 上传根目录
// @param maxSizeMB int64 单文件最大大小（MB）
// @return gin.HandlerFunc HTTP 处理器
func UploadAttachment(svc *service.ProjectService, uploadDir string, maxSizeMB int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 1. 解析 project_id
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("上传附件-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}

		// 2. 从 multipart form 获取文件
		fileHeader, err := c.FormFile("file")
		if err != nil {
			logger.FromContext(c).Warn("上传附件-获取文件失败", "error", err)
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "请选择要上传的文件")
			return
		}

		// 3. 获取 db 和操作者账号
		db := c.MustGet("db").(*gorm.DB)
		userID, exists := c.Get("user_id")
		if !exists {
			Error(c, http.StatusUnauthorized, model.ErrCodeNoPermission, "未获取到用户信息")
			return
		}
		operatorAccount, ok := userID.(string)
		if !ok {
			operatorAccount = fmt.Sprintf("%v", userID)
		}

		// 4. 调用 service 层上传附件
		resp, err := svc.UploadAttachment(c.Request.Context(), db, projectID,
			fileHeader, operatorAccount, uploadDir, maxSizeMB)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("上传附件-项目不存在", "projectId", projectID)
			} else {
				logger.FromContext(c).Error("上传附件失败", "error", err, "projectId", projectID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}
		Success(c, resp)
	}
}

// DownloadAttachment 下载/预览项目附件
//
// 功能描述：通过 project_id 和 attachment_id 查询附件记录，
// 校验归属后设置正确的 Content-Type 和 Content-Disposition 头，
// 支持 PDF/图片在线预览（inline）或其他文件下载（attachment）。
//
// @param svc *service.ProjectService 项目管理服务实例
// @return gin.HandlerFunc HTTP 处理器
func DownloadAttachment(svc *service.ProjectService) gin.HandlerFunc {
	return func(c *gin.Context) {
		projectID, err := strconv.ParseUint(c.Param("project_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("下载附件-项目ID格式错误", "param", c.Param("project_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "项目ID格式错误")
			return
		}
		attachmentID, err := strconv.ParseUint(c.Param("attachment_id"), 10, 64)
		if err != nil {
			logger.FromContext(c).Warn("下载附件-附件ID格式错误", "param", c.Param("attachment_id"))
			Error(c, http.StatusBadRequest, model.ErrCodeParamValidation, "附件ID格式错误")
			return
		}

		db := c.MustGet("db").(*gorm.DB)

		att, err := svc.GetAttachment(c.Request.Context(), db, projectID, attachmentID)
		if err != nil {
			if errors.Is(err, service.ErrProjectNotFound) {
				logger.FromContext(c).Warn("下载附件-附件不存在", "projectId", projectID, "attachmentId", attachmentID)
			} else {
				logger.FromContext(c).Error("下载附件失败", "error", err, "projectId", projectID, "attachmentId", attachmentID)
			}
			httpStatus, code := mapProjectServiceError(err)
			Error(c, httpStatus, code, model.ErrorMessage(code))
			return
		}

		// PDF 和图片支持在线预览，其他文件触发下载
		inlineTypes := map[string]bool{
			"application/pdf": true,
			"image/jpeg":      true,
			"image/png":       true,
		}
		if inlineTypes[att.MimeType] {
			c.Header("Content-Disposition", fmt.Sprintf("inline; filename=\"%s\"", att.OriginalName))
		} else {
			c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", att.OriginalName))
		}
		c.File(att.FilePath)
	}
}
