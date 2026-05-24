// 项目管理服务层
//
// 功能描述：封装项目创建、列表查询、详情查询、编辑更新的业务逻辑。
// 遵循 UserService 模式 — 结构体不持有 DB 字段，每个方法接收 tx *gorm.DB 参数，
// 在方法内部通过 tx 创建临时 Repository 实例操作数据。
//
// 作者：易研智云团队
// 使用场景：handler/project.go 中所有项目端点的业务逻辑实现
package service

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"os"
	"path/filepath"
	"time"

	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/repository"
)

// ==================== Sentinel Errors ====================

var (
	// ErrProjectCodeDuplicate 项目编号已存在（创建时 project_code 重复）
	ErrProjectCodeDuplicate = errors.New("项目编号已存在")

	// ErrProjectNotFound 项目不存在
	ErrProjectNotFound = errors.New("项目不存在")

	// ErrInvalidDates 日期校验失败（格式错误或开始日期晚于结束日期）
	ErrInvalidDates = errors.New("开始日期不能晚于结束日期")

	// ErrNoBudgetItems 预算明细为空或金额全为 0
	ErrNoBudgetItems = errors.New("至少需要一项预算金额大于0的预算明细")

	// ErrProjectNotActive 项目非进行中状态，不允许编辑
	ErrProjectNotActive = errors.New("仅进行中状态的项目可编辑")

	// ErrInvalidProjectType 无效的项目类型
	ErrInvalidProjectType = errors.New("无效的项目类型")

	// ErrInvalidBudgetCategory 无效的预算类别
	ErrInvalidBudgetCategory = errors.New("无效的预算类别")

	// ErrInvalidStateTransition 不允许的状态变更
	ErrInvalidStateTransition = errors.New("不允许的状态变更")

	// ErrInvalidFileType 不允许的文件类型
	ErrInvalidFileType = errors.New("不允许的文件类型")

	// ErrFileSizeExceeded 文件大小超过限制
	ErrFileSizeExceeded = errors.New("文件大小超过限制")

	// ErrChangeNoDiff 变更申请无实际差异
	ErrChangeNoDiff = errors.New("变更申请无实际差异")
)

// ==================== DTO ====================

// BudgetItemRequest 预算明细请求
type BudgetItemRequest struct {
	Category         string  `json:"category"`         // 预算类别代码（必填，必须在 BudgetCategoryNames 中）
	Amount           float64 `json:"amount"`           // 预算金额
	CalculationBasis string  `json:"calculationBasis"` // 测算依据
}

// CreateProjectRequest 创建项目请求
type CreateProjectRequest struct {
	ProjectCode string              `json:"projectCode"` // 项目编号（必填，需唯一）
	Name        string              `json:"name"`        // 项目名称（必填）
	Type        string              `json:"type"`        // 项目类型（必填，合法值见 ValidProjectTypes）
	StartDate   string              `json:"startDate"`   // 开始日期（必填，格式 2006-01-02）
	EndDate     string              `json:"endDate"`     // 结束日期（必填，需晚于开始日期）
	BudgetItems []BudgetItemRequest `json:"budgetItems"` // 预算明细列表（至少一项金额 > 0）
}

// UpdateProjectRequest 编辑项目请求
//
// 功能描述：所有字段均为可选指针，nil 表示不更新。更新预算时整体替换。
type UpdateProjectRequest struct {
	Name        *string              `json:"name"`        // 项目名称（可选）
	Type        *string              `json:"type"`        // 项目类型（可选）
	StartDate   *string              `json:"startDate"`   // 开始日期（可选）
	EndDate     *string              `json:"endDate"`     // 结束日期（可选）
	BudgetItems *[]BudgetItemRequest `json:"budgetItems"` // 预算明细列表（可选，整体替换）
}

// ApproveProjectRequest 审批项目请求（W6-1 新增）
type ApproveProjectRequest struct {
	Approved bool   `json:"approved"` // 是否通过
	Comment  string `json:"comment"`  // 审批意见
}

// AcceptProjectRequest 验收项目请求（W6-1 新增）
type AcceptProjectRequest struct {
	Accepted bool   `json:"accepted"` // 是否通过
	Comment  string `json:"comment"`  // 验收意见
}

// ChangeRequestRequest 项目变更申请请求（W6-2 新增）
//
// 功能描述：所有变更字段均为可选指针，nil 表示不申请变更。
// Reason 为必填项，用于记录变更原因。
type ChangeRequestRequest struct {
	BudgetItems       *[]BudgetItemRequest `json:"budgetItems"`       // 预算明细变更（可选）
	EndDate           *string              `json:"endDate"`           // 结束日期变更（可选）
	NewManagerAccount *string              `json:"newManagerAccount"` // 新项目经理账号（可选）
	Reason            string               `json:"reason"`            // 变更原因（必填）
}

// ChangeApproveRequest 变更审批请求（W6-2 新增）
type ChangeApproveRequest struct {
	Approved bool   `json:"approved"` // 是否通过
	Comment  string `json:"comment"`  // 审批意见
}

// ProjectListItem 项目列表项
type ProjectListItem struct {
	ProjectID   uint64  `json:"projectId"`   // 项目 ID
	ProjectCode string  `json:"projectCode"` // 项目编号
	Name        string  `json:"name"`        // 项目名称
	Type        string  `json:"type"`        // 项目类型
	BudgetTotal float64 `json:"budgetTotal"` // 预算总额
	UsedBudget  float64 `json:"usedBudget"`  // 已用预算
	StartDate   string  `json:"startDate"`   // 开始日期（2006-01-02）
	EndDate     string  `json:"endDate"`     // 结束日期（2006-01-02）
	Status      string  `json:"status"`      // 项目状态
	CreatedAt   string  `json:"createdAt"`   // 创建时间（2006-01-02 15:04:05）
}

// BudgetItemResponse 预算明细响应
type BudgetItemResponse struct {
	ID               uint64  `json:"id"`               // 预算明细 ID
	Category         string  `json:"category"`         // 预算类别代码
	CategoryName     string  `json:"categoryName"`     // 预算类别中文名
	Amount           float64 `json:"amount"`           // 预算金额
	CalculationBasis string  `json:"calculationBasis"` // 测算依据
}

// ProjectDetailResponse 项目详情响应
type ProjectDetailResponse struct {
	ProjectID   uint64                   `json:"projectId"`   // 项目 ID
	ProjectCode string                   `json:"projectCode"` // 项目编号
	Name        string                   `json:"name"`        // 项目名称
	Type        string                   `json:"type"`        // 项目类型
	BudgetTotal float64                  `json:"budgetTotal"` // 预算总额
	UsedBudget  float64                  `json:"usedBudget"`  // 已用预算
	StartDate   string                   `json:"startDate"`   // 开始日期
	EndDate     string                   `json:"endDate"`     // 结束日期
	Status      string                   `json:"status"`      // 项目状态
	CreatedAt   string                   `json:"createdAt"`   // 创建时间
	BudgetItems []BudgetItemResponse     `json:"budgetItems"` // 预算明细列表
	Members     []model.ProjectMember    `json:"members"`     // 项目成员（W6-1 实现）
	ChangeLogs  []model.ProjectChangeLog `json:"changeLogs"`  // 变更日志（W6-1 实现）
}

// ==================== ProjectService ====================

// ProjectService 项目管理服务
//
// 功能描述：封装项目全生命周期业务逻辑。结构体不持有 DB 字段，
// 每个方法通过参数 tx *gorm.DB 获取当前事务实例。
type ProjectService struct{}

// NewProjectService 创建项目管理服务实例
//
// @return *ProjectService
func NewProjectService() *ProjectService {
	return &ProjectService{}
}

// ==================== 公开方法 ====================

// CreateProject 创建项目
//
// 功能描述：在租户事务中完成校验和操作。必填字段非空由 handler 层保证，
// service 层专注业务规则校验（类型枚举、日期先后、预算类别与金额、编号唯一性）。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例（来自 TenantMiddleware）
// @param operatorAccount string 操作者账号（预留 W6-1 变更日志使用）
// @param req CreateProjectRequest 创建项目请求
// @return *ProjectDetailResponse 项目详情
// @return error 校验或插入失败时返回对应 sentinel error
func (s *ProjectService) CreateProject(ctx context.Context, tx *gorm.DB, operatorAccount string, req CreateProjectRequest) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	budgetRepo := repository.NewProjectBudgetRepo(tx)

	// 1. 校验项目类型枚举
	if !model.ValidProjectTypes[req.Type] {
		return nil, ErrInvalidProjectType
	}

	// 2. 解析并校验日期
	startDate, err := time.Parse("2006-01-02", req.StartDate)
	if err != nil {
		slog.Warn("CreateProject-开始日期格式错误", "error", err, "startDate", req.StartDate)
		return nil, ErrInvalidDates
	}
	endDate, err := time.Parse("2006-01-02", req.EndDate)
	if err != nil {
		slog.Warn("CreateProject-结束日期格式错误", "error", err, "endDate", req.EndDate)
		return nil, ErrInvalidDates
	}
	if !endDate.After(startDate) {
		return nil, ErrInvalidDates
	}

	// 3. 校验预算明细
	if len(req.BudgetItems) == 0 {
		return nil, ErrNoBudgetItems
	}
	hasPositiveAmount := false
	for i, item := range req.BudgetItems {
		if _, ok := model.BudgetCategoryNames[item.Category]; !ok {
			return nil, ErrInvalidBudgetCategory
		}
		if item.Amount < 0 {
			slog.Warn("CreateProject-预算金额不能为负数", "index", i, "amount", item.Amount)
			return nil, ErrInvalidBudgetCategory
		}
		if item.Amount > 0 {
			hasPositiveAmount = true
		}
	}
	if !hasPositiveAmount {
		return nil, ErrNoBudgetItems
	}

	// 4. 校验项目编号唯一性
	exists, err := projectRepo.CheckCodeExists(req.ProjectCode)
	if err != nil {
		slog.Error("CreateProject-检查项目编号唯一性失败", "error", err, "projectCode", req.ProjectCode)
		return nil, err
	}
	if exists {
		return nil, ErrProjectCodeDuplicate
	}

	// 5. 计算预算总额
	var budgetTotal float64
	for _, item := range req.BudgetItems {
		budgetTotal += item.Amount
	}

	// 6. 插入项目记录
	project := &model.Project{
		ProjectCode: req.ProjectCode,
		Name:        req.Name,
		Type:        req.Type,
		BudgetTotal: budgetTotal,
		UsedBudget:  0,
		StartDate:   startDate,
		EndDate:     endDate,
		Status:      model.ProjectStatusPendingApproval,
	}
	if err := projectRepo.Create(project); err != nil {
		// MySQL 1062 并发安全兜底
		if isMySQLDuplicateError(err) {
			return nil, ErrProjectCodeDuplicate
		}
		slog.Error("CreateProject-插入项目记录失败", "error", err, "projectCode", req.ProjectCode)
		return nil, err
	}

	// 7. 批量插入预算明细
	budgetItems := make([]model.ProjectBudget, 0, len(req.BudgetItems))
	for _, item := range req.BudgetItems {
		budgetItems = append(budgetItems, model.ProjectBudget{
			ProjectID:        project.ProjectID,
			Category:         item.Category,
			CategoryName:     model.BudgetCategoryNames[item.Category],
			Amount:           item.Amount,
			CalculationBasis: item.CalculationBasis,
		})
	}
	if err := budgetRepo.BatchCreate(budgetItems); err != nil {
		slog.Error("CreateProject-批量插入预算明细失败", "error", err, "projectId", project.ProjectID)
		return nil, err
	}

	return buildDetailResponse(project, budgetItems, nil, nil), nil
}

// ListProjects 项目列表分页查询
//
// 功能描述：委托 repo.ListWithFilter 分页查询，并将 model.Project 转换为 ProjectListItem。
// page/pageSize 边界保护由 repo 层统一处理，因此 PageResponse 中的 Page/PageSize 使用
// 原始请求值（与 repo 实际使用值存在差异时由 repo 内部修正）。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param page int 页码
// @param pageSize int 每页数量
// @param status string 状态筛选
// @param projectType string 类型筛选
// @param keyword string 关键字模糊搜索
// @return *model.PageResponse 分页响应（List=[]ProjectListItem）
// @return error 查询失败时返回错误
func (s *ProjectService) ListProjects(ctx context.Context, tx *gorm.DB, page, pageSize int, status, projectType, keyword string) (*model.PageResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)

	// 归一化分页参数（与 handler 层保持一致）
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	projects, total, err := projectRepo.ListWithFilter(page, pageSize, status, projectType, keyword)
	if err != nil {
		slog.Error("ListProjects-查询项目列表失败", "error", err)
		return nil, err
	}

	list := make([]ProjectListItem, 0, len(projects))
	for _, p := range projects {
		list = append(list, ProjectListItem{
			ProjectID:   p.ProjectID,
			ProjectCode: p.ProjectCode,
			Name:        p.Name,
			Type:        p.Type,
			BudgetTotal: p.BudgetTotal,
			UsedBudget:  p.UsedBudget,
			StartDate:   p.StartDate.Format("2006-01-02"),
			EndDate:     p.EndDate.Format("2006-01-02"),
			Status:      p.Status,
			CreatedAt:   p.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}

	return &model.PageResponse{
		List:     list,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// GetProject 获取项目详情
//
// 功能描述：根据 projectID 查询项目基本信息、预算明细、成员列表和变更日志。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在或查询失败时返回错误
func (s *ProjectService) GetProject(ctx context.Context, tx *gorm.DB, projectID uint64) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	budgetRepo := repository.NewProjectBudgetRepo(tx)
	memberRepo := repository.NewProjectMemberRepo(tx)
	changeLogRepo := repository.NewProjectChangeLogRepo(tx)

	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.Error("GetProject-查询项目失败", "error", err, "projectId", projectID)
		return nil, err
	}

	budgetItems, err := budgetRepo.FindByProjectID(projectID)
	if err != nil {
		slog.Error("GetProject-查询预算明细失败", "error", err, "projectId", projectID)
		return nil, err
	}

	members, err := memberRepo.FindByProjectID(projectID)
	if err != nil {
		slog.Error("GetProject-查询成员列表失败", "error", err, "projectId", projectID)
		return nil, err
	}

	changeLogs, err := changeLogRepo.FindByProjectID(projectID)
	if err != nil {
		slog.Error("GetProject-查询变更日志失败", "error", err, "projectId", projectID)
		return nil, err
	}

	return buildDetailResponse(project, budgetItems, members, changeLogs), nil
}

// UpdateProject 编辑项目
//
// 功能描述：仅允许对"进行中"状态的项目进行编辑。
// 根据请求中非 nil 字段构建 updates map 并调用 repo.Updates 部分更新。
// 若 BudgetItems 不为 nil，则整体替换预算明细并重算 budget_total。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param req UpdateProjectRequest 编辑请求（所有字段可选）
// @return *ProjectDetailResponse 更新后的项目详情
// @return error 项目不存在、状态不允许或校验失败时返回错误
func (s *ProjectService) UpdateProject(ctx context.Context, tx *gorm.DB, projectID uint64, req UpdateProjectRequest) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	budgetRepo := repository.NewProjectBudgetRepo(tx)

	// 1. 查询项目
	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.Error("UpdateProject-查询项目失败", "error", err, "projectId", projectID)
		return nil, err
	}

	// 2. 状态校验：仅进行中状态可编辑
	if project.Status != model.ProjectStatusActive {
		return nil, ErrProjectNotActive
	}

	// 3. 构建 updates map
	updates := make(map[string]interface{})

	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Type != nil {
		if !model.ValidProjectTypes[*req.Type] {
			return nil, ErrInvalidProjectType
		}
		updates["type"] = *req.Type
	}

	// 已有日期作为交叉校验基准
	currentStartDate := project.StartDate
	currentEndDate := project.EndDate

	if req.StartDate != nil {
		startDate, err := time.Parse("2006-01-02", *req.StartDate)
		if err != nil {
			slog.Warn("UpdateProject-开始日期格式错误", "error", err, "startDate", *req.StartDate)
			return nil, ErrInvalidDates
		}
		// 与结束日期交叉校验（优先使用请求中的结束日期）
		endDate := currentEndDate
		if req.EndDate != nil {
			endDate, err = time.Parse("2006-01-02", *req.EndDate)
			if err != nil {
				slog.Warn("UpdateProject-结束日期格式错误", "error", err, "endDate", *req.EndDate)
				return nil, ErrInvalidDates
			}
		}
		if !endDate.After(startDate) {
			return nil, ErrInvalidDates
		}
		updates["start_date"] = startDate
		currentStartDate = startDate
	}
	if req.EndDate != nil {
		endDate, err := time.Parse("2006-01-02", *req.EndDate)
		if err != nil {
			slog.Warn("UpdateProject-结束日期格式错误", "error", err, "endDate", *req.EndDate)
			return nil, ErrInvalidDates
		}
		if !endDate.After(currentStartDate) {
			return nil, ErrInvalidDates
		}
		updates["end_date"] = endDate
	}

	// 4. 执行基础字段更新
	if len(updates) > 0 {
		if err := projectRepo.Updates(projectID, updates); err != nil {
			slog.Error("UpdateProject-更新项目字段失败", "error", err, "projectId", projectID)
			return nil, err
		}
	}

	// 5. 更新预算明细（如果请求中包含）
	if req.BudgetItems != nil {
		hasPositiveAmount := false
		for i, item := range *req.BudgetItems {
			if _, ok := model.BudgetCategoryNames[item.Category]; !ok {
				return nil, ErrInvalidBudgetCategory
			}
			if item.Amount < 0 {
				slog.Warn("UpdateProject-预算金额不能为负数", "index", i, "amount", item.Amount)
				return nil, ErrInvalidBudgetCategory
			}
			if item.Amount > 0 {
				hasPositiveAmount = true
			}
		}
		if !hasPositiveAmount {
			return nil, ErrNoBudgetItems
		}

		// 先删旧预算再批量插入新预算
		if err := budgetRepo.DeleteByProjectID(projectID); err != nil {
			slog.Error("UpdateProject-删除旧预算明细失败", "error", err, "projectId", projectID)
			return nil, err
		}

		var budgetTotal float64
		newItems := make([]model.ProjectBudget, 0, len(*req.BudgetItems))
		for _, item := range *req.BudgetItems {
			budgetTotal += item.Amount
			newItems = append(newItems, model.ProjectBudget{
				ProjectID:        projectID,
				Category:         item.Category,
				CategoryName:     model.BudgetCategoryNames[item.Category],
				Amount:           item.Amount,
				CalculationBasis: item.CalculationBasis,
			})
		}

		if err := budgetRepo.BatchCreate(newItems); err != nil {
			slog.Error("UpdateProject-批量插入新预算明细失败", "error", err, "projectId", projectID)
			return nil, err
		}

		// 重算预算总额并更新
		if err := projectRepo.Updates(projectID, map[string]interface{}{
			"budget_total": budgetTotal,
		}); err != nil {
			slog.Error("UpdateProject-更新预算总额失败", "error", err, "projectId", projectID)
			return nil, err
		}

		project.BudgetTotal = budgetTotal
	}

	// 6. 重新查询最新数据并构建响应
	latestProject, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.Error("UpdateProject-重新查询项目失败", "error", err, "projectId", projectID)
		return nil, err
	}

	budgetItems, err := budgetRepo.FindByProjectID(projectID)
	if err != nil {
		slog.Error("UpdateProject-查询最新预算明细失败", "error", err, "projectId", projectID)
		return nil, err
	}

	return buildDetailResponse(latestProject, budgetItems, nil, nil), nil
}

// ==================== 私有辅助函数 ====================

// buildDetailResponse 构建项目详情响应
//
// 功能描述：将 model.Project 和预算明细列表、成员列表、变更日志列表
// 组装为 ProjectDetailResponse，供 CreateProject / GetProject / UpdateProject 复用。
// CategoryName 从 model.BudgetCategoryNames 映射表填充，保证响应中文名始终一致。
//
// @param project *model.Project 项目实体
// @param budgetItems []model.ProjectBudget 预算明细列表
// @param members []model.ProjectMember 成员列表（nil 时将响应中初始化为空切片）
// @param changeLogs []model.ProjectChangeLog 变更日志列表（nil 时将响应中初始化为空切片）
// @return *ProjectDetailResponse 项目详情响应
func buildDetailResponse(project *model.Project, budgetItems []model.ProjectBudget, members []model.ProjectMember, changeLogs []model.ProjectChangeLog) *ProjectDetailResponse {
	budgetResponses := make([]BudgetItemResponse, 0, len(budgetItems))
	for _, item := range budgetItems {
		budgetResponses = append(budgetResponses, BudgetItemResponse{
			ID:               item.ID,
			Category:         item.Category,
			CategoryName:     model.BudgetCategoryNames[item.Category],
			Amount:           item.Amount,
			CalculationBasis: item.CalculationBasis,
		})
	}

	// 确保 Members/ChangeLogs 输出空数组而非 null（JSON 序列化时 nil slice → null）
	if members == nil {
		members = make([]model.ProjectMember, 0)
	}
	if changeLogs == nil {
		changeLogs = make([]model.ProjectChangeLog, 0)
	}

	return &ProjectDetailResponse{
		ProjectID:   project.ProjectID,
		ProjectCode: project.ProjectCode,
		Name:        project.Name,
		Type:        project.Type,
		BudgetTotal: project.BudgetTotal,
		UsedBudget:  project.UsedBudget,
		StartDate:   project.StartDate.Format("2006-01-02"),
		EndDate:     project.EndDate.Format("2006-01-02"),
		Status:      project.Status,
		CreatedAt:   project.CreatedAt.Format("2006-01-02 15:04:05"),
		BudgetItems: budgetResponses,
		Members:     members,
		ChangeLogs:  changeLogs,
	}
}

// ==================== 状态机 ====================

// isValidProjectStatusTransition 校验项目状态转换是否合法
//
// 功能描述：实现项目状态机规则：
//
//	completed                → 无（终态不可变更）
//	同名状态                   → true（幂等）
//	pending_approval         → active
//	active                   → suspended | pending_acceptance
//	suspended                → active
//	pending_acceptance       → completed | active
//
// @param from string 当前状态
// @param to string 目标状态
// @return bool 合法转换返回 true
func isValidProjectStatusTransition(from, to string) bool {
	// completed 是终态，不可变更
	if from == model.ProjectStatusCompleted {
		return false
	}
	// 同名状态幂等返回 true
	if from == to {
		return true
	}

	switch from {
	case model.ProjectStatusPendingApproval:
		return to == model.ProjectStatusActive
	case model.ProjectStatusActive:
		return to == model.ProjectStatusSuspended || to == model.ProjectStatusPendingAcceptance
	case model.ProjectStatusSuspended:
		return to == model.ProjectStatusActive
	case model.ProjectStatusPendingAcceptance:
		return to == model.ProjectStatusCompleted || to == model.ProjectStatusActive
	default:
		return false
	}
}

// transitionStatus 通用状态变更（查询→幂等检查→状态校验→原子更新→重查）
//
// 功能描述：封装状态操作的通用逻辑，避免四个状态操作方法中重复代码。
// 包含项目查询、幂等检查（已为目标状态直接返回）、状态转换合法性校验、
// 原子 CAS 更新和最终重新查询（含预算明细、成员、变更日志）。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param targetStatus string 目标状态
// @return *ProjectDetailResponse 更新后的项目详情
// @return error 项目不存在、状态不允许或更新失败时返回错误
func (s *ProjectService) transitionStatus(ctx context.Context, tx *gorm.DB, projectID uint64, targetStatus string) (*ProjectDetailResponse, error) {
	projectRepo := repository.NewProjectRepo(tx)

	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "状态变更-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}

	if project.Status == targetStatus {
		budgetItems, _ := repository.NewProjectBudgetRepo(tx).FindByProjectID(projectID)
		members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
		changeLogs, _ := repository.NewProjectChangeLogRepo(tx).FindByProjectID(projectID)
		return buildDetailResponse(project, budgetItems, members, changeLogs), nil
	}

	if !isValidProjectStatusTransition(project.Status, targetStatus) {
		return nil, ErrInvalidStateTransition
	}

	rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, project.Status, targetStatus)
	if err != nil {
		slog.ErrorContext(ctx, "状态变更-原子更新失败", "project_id", projectID,
			"from", project.Status, "to", targetStatus, "error", err)
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, ErrInvalidStateTransition
	}

	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "状态变更-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := repository.NewProjectBudgetRepo(tx).FindByProjectID(projectID)
	members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
	changeLogs, _ := repository.NewProjectChangeLogRepo(tx).FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// SuspendProject 暂停项目
//
// 功能描述：将项目状态从 active 变更为 suspended。
// 使用原子 CAS 更新避免并发冲突。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或更新失败时返回错误
func (s *ProjectService) SuspendProject(ctx context.Context, tx *gorm.DB, projectID uint64) (*ProjectDetailResponse, error) {
	return s.transitionStatus(ctx, tx, projectID, model.ProjectStatusSuspended)
}

// ResumeProject 恢复项目
//
// 功能描述：将项目状态从 suspended 变更为 active。
// 使用原子 CAS 更新避免并发冲突。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或更新失败时返回错误
func (s *ProjectService) ResumeProject(ctx context.Context, tx *gorm.DB, projectID uint64) (*ProjectDetailResponse, error) {
	return s.transitionStatus(ctx, tx, projectID, model.ProjectStatusActive)
}

// ApplyComplete 申请结项
//
// 功能描述：将项目状态从 active 变更为 pending_acceptance，支持可选上传结项附件。
// 对每个文件执行 MIME/大小校验，UUID 重命名存储，创建 attachment 记录。
// 若 files 为空则仅做状态转换。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param files []*multipart.FileHeader 上传的文件列表（可为空）
// @param uploadDir string 上传根目录
// @param maxSizeMB int64 单文件最大大小（MB）
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或文件处理失败时返回错误
func (s *ProjectService) ApplyComplete(ctx context.Context, tx *gorm.DB, projectID uint64,
	files []*multipart.FileHeader, uploadDir string, maxSizeMB int64) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	attachmentRepo := repository.NewProjectAttachmentRepo(tx)

	// 1. 校验项目存在且状态为 active
	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "申请结项-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}
	if project.Status != model.ProjectStatusActive {
		return nil, ErrInvalidStateTransition
	}

	// 2. 处理上传文件
	for _, fileHeader := range files {
		// MIME 类型校验：仅允许 PDF、JPEG、PNG
		allowedTypes := map[string]bool{
			"application/pdf": true,
			"image/jpeg":      true,
			"image/png":       true,
		}
		mimeType := fileHeader.Header.Get("Content-Type")
		if !allowedTypes[mimeType] {
			slog.WarnContext(ctx, "申请结项-不允许的文件类型", "mimeType", mimeType, "filename", fileHeader.Filename)
			return nil, fmt.Errorf("%w: %s", ErrInvalidFileType, mimeType)
		}

		// 文件大小校验
		maxSize := maxSizeMB * 1024 * 1024
		if fileHeader.Size > maxSize {
			slog.WarnContext(ctx, "申请结项-文件大小超限", "size", fileHeader.Size, "maxSize", maxSize)
			return nil, fmt.Errorf("%w: 最大 %dMB", ErrFileSizeExceeded, maxSizeMB)
		}

		// UUID 重命名存储
		ext := filepath.Ext(fileHeader.Filename)
		uuid := make([]byte, 16)
		if _, err := rand.Read(uuid); err != nil {
			slog.ErrorContext(ctx, "申请结项-生成UUID失败", "error", err)
			return nil, err
		}
		uuid[6] = (uuid[6] & 0x0f) | 0x40
		uuid[8] = (uuid[8] & 0x3f) | 0x80
		storedFilename := fmt.Sprintf("%x-%x-%x-%x-%x%s",
			uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:], ext)

		dateDir := time.Now().Format("2006-01")
		destDir := filepath.Join(uploadDir, dateDir)
		if err := os.MkdirAll(destDir, 0755); err != nil {
			slog.ErrorContext(ctx, "申请结项-创建目录失败", "error", err, "dir", destDir)
			return nil, err
		}

		destPath := filepath.Join(destDir, storedFilename)

		srcFile, err := fileHeader.Open()
		if err != nil {
			slog.ErrorContext(ctx, "申请结项-打开上传文件失败", "error", err)
			return nil, err
		}
		dstFile, err := os.Create(destPath)
		if err != nil {
			srcFile.Close()
			slog.ErrorContext(ctx, "申请结项-创建目标文件失败", "error", err, "path", destPath)
			return nil, err
		}
		if _, err := io.Copy(dstFile, srcFile); err != nil {
			srcFile.Close()
			dstFile.Close()
			os.Remove(destPath)
			slog.ErrorContext(ctx, "申请结项-文件复制失败", "error", err)
			return nil, err
		}
		srcFile.Close()
		dstFile.Close()

		// 创建附件记录
		att := &model.ProjectAttachment{
			ProjectID:    projectID,
			Filename:     storedFilename,
			OriginalName: fileHeader.Filename,
			FilePath:     destPath,
			FileSize:     fileHeader.Size,
			MimeType:     mimeType,
			UploadedBy:   "", // 结项附件不强制关联操作者
		}
		if err := attachmentRepo.Create(att); err != nil {
			os.Remove(destPath)
			slog.ErrorContext(ctx, "申请结项-创建附件记录失败", "error", err, "projectId", projectID)
			return nil, err
		}
	}

	// 3. 状态转换 active → pending_acceptance
	rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusActive, model.ProjectStatusPendingAcceptance)
	if err != nil {
		slog.ErrorContext(ctx, "申请结项-原子更新失败", "project_id", projectID, "error", err)
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, ErrInvalidStateTransition
	}

	// 4. 重新查询并返回详情
	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "申请结项-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := repository.NewProjectBudgetRepo(tx).FindByProjectID(projectID)
	members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
	changeLogs, _ := repository.NewProjectChangeLogRepo(tx).FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// AcceptProject 验收项目
//
// 功能描述：通过时（accepted=true）将项目状态从 pending_acceptance 变更为 completed（终态），
// 驳回时（accepted=false）将项目状态从 pending_acceptance 退回 active。
// 使用原子 CAS 更新避免并发冲突，并记录变更日志。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param accepted bool 是否通过验收
// @param comment string 验收意见
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或更新失败时返回错误
func (s *ProjectService) AcceptProject(ctx context.Context, tx *gorm.DB, projectID uint64, accepted bool, comment string) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	changeLogRepo := repository.NewProjectChangeLogRepo(tx)

	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "验收项目-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}

	// 仅 pending_acceptance 状态可验收
	if project.Status != model.ProjectStatusPendingAcceptance {
		return nil, ErrInvalidStateTransition
	}

	if accepted {
		// 通过：pending_acceptance → completed
		rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusPendingAcceptance, model.ProjectStatusCompleted)
		if err != nil {
			slog.ErrorContext(ctx, "验收项目-原子更新失败", "project_id", projectID, "error", err)
			return nil, err
		}
		if rowsAffected == 0 {
			return nil, ErrInvalidStateTransition
		}

		// 记录验收通过变更日志
		acceptLog := &model.ProjectChangeLog{
			ProjectID:  projectID,
			ChangeType: "accept",
			OldValue:   &comment,
		}
		if err := changeLogRepo.Create(acceptLog); err != nil {
			slog.ErrorContext(ctx, "验收项目-创建变更日志失败", "project_id", projectID, "error", err)
			return nil, err
		}
	} else {
		// 驳回：pending_acceptance → active
		rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusPendingAcceptance, model.ProjectStatusActive)
		if err != nil {
			slog.ErrorContext(ctx, "验收项目-驳回原子更新失败", "project_id", projectID, "error", err)
			return nil, err
		}
		if rowsAffected == 0 {
			return nil, ErrInvalidStateTransition
		}

		// 记录验收驳回变更日志
		rejectLog := &model.ProjectChangeLog{
			ProjectID:  projectID,
			ChangeType: "reject_acceptance",
			OldValue:   &comment,
		}
		if err := changeLogRepo.Create(rejectLog); err != nil {
			slog.ErrorContext(ctx, "验收项目-创建驳回日志失败", "project_id", projectID, "error", err)
			return nil, err
		}
	}

	// 重新查询并返回详情
	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "验收项目-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := repository.NewProjectBudgetRepo(tx).FindByProjectID(projectID)
	members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
	changeLogs, _ := changeLogRepo.FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// ApproveProject 审批项目
//
// 功能描述：审批项目的创建申请。通过时（approved=true）CAS 原子更新
// pending_approval → active；驳回时（approved=false）保持 pending_approval 状态。
// 记录审批变更日志后返回项目详情（含预算明细、成员、变更日志）。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param approved bool 是否通过
// @param comment string 审批意见
// @param operatorAccount string 操作者账号
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或更新失败时返回错误
func (s *ProjectService) ApproveProject(ctx context.Context, tx *gorm.DB, projectID uint64,
	approved bool, comment, operatorAccount string) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	changeLogRepo := repository.NewProjectChangeLogRepo(tx)

	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "审批项目-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}

	// 仅 pending_approval 状态可审批
	if project.Status != model.ProjectStatusPendingApproval {
		return nil, ErrInvalidStateTransition
	}

	if approved {
		// 通过：pending_approval → active（CAS 原子更新）
		rowsAffected, err := projectRepo.UpdateStatusAtomic(projectID, model.ProjectStatusPendingApproval, model.ProjectStatusActive)
		if err != nil {
			slog.ErrorContext(ctx, "审批项目-原子更新失败", "project_id", projectID, "error", err)
			return nil, err
		}
		if rowsAffected == 0 {
			return nil, ErrInvalidStateTransition
		}
	}

	// 记录 change_log（通过/驳回均记录）
	changeType := "reject"
	if approved {
		changeType = "approve"
	}
	changeLog := &model.ProjectChangeLog{
		ProjectID:       projectID,
		ChangeType:      changeType,
		OperatorAccount: operatorAccount,
		OldValue:        &comment,
	}
	if err := changeLogRepo.Create(changeLog); err != nil {
		slog.ErrorContext(ctx, "审批项目-创建变更日志失败", "project_id", projectID, "error", err)
		return nil, err
	}

	// 重新查询并返回详情
	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "审批项目-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := repository.NewProjectBudgetRepo(tx).FindByProjectID(projectID)
	members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
	changeLogs, _ := changeLogRepo.FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// ApplyChange 项目变更申请
//
// 功能描述：校验项目状态为 active，对比变更字段与当前值，至少一项有实际差异。
// 对有差异的字段创建 change_log 记录（change_type="change_request"），
// 另建汇总记录存储变更原因。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param req ChangeRequestRequest 变更请求
// @param operatorAccount string 操作者账号
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在、状态不允许或校验失败时返回错误
func (s *ProjectService) ApplyChange(ctx context.Context, tx *gorm.DB, projectID uint64,
	req ChangeRequestRequest, operatorAccount string) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	budgetRepo := repository.NewProjectBudgetRepo(tx)
	changeLogRepo := repository.NewProjectChangeLogRepo(tx)

	// 1. 查询项目，校验状态为 active
	project, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "变更申请-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}
	if project.Status != model.ProjectStatusActive {
		return nil, ErrProjectNotActive
	}

	// 2. 对比变更字段与当前值
	hasDiff := false

	// 2a. budget_items 变更
	if req.BudgetItems != nil {
		currentBudgetItems, err := budgetRepo.FindByProjectID(projectID)
		if err != nil {
			slog.ErrorContext(ctx, "变更申请-查询当前预算失败", "project_id", projectID, "error", err)
			return nil, err
		}
		// 校验新预算
		hasPositiveAmount := false
		for i, item := range *req.BudgetItems {
			if _, ok := model.BudgetCategoryNames[item.Category]; !ok {
				return nil, ErrInvalidBudgetCategory
			}
			if item.Amount < 0 {
				slog.WarnContext(ctx, "变更申请-预算金额不能为负数", "index", i, "amount", item.Amount)
				return nil, ErrInvalidBudgetCategory
			}
			if item.Amount > 0 {
				hasPositiveAmount = true
			}
		}
		if !hasPositiveAmount {
			return nil, ErrNoBudgetItems
		}

		// 构建仅含业务字段的对比结构体（避免 ID/CreatedAt 等元数据字段导致误判）
		type budgetCompare struct {
			Category string  `json:"category"`
			Amount   float64 `json:"amount"`
			Basis    string  `json:"calculationBasis"`
		}
		currentCompare := make([]budgetCompare, 0, len(currentBudgetItems))
		for _, item := range currentBudgetItems {
			currentCompare = append(currentCompare, budgetCompare{
				Category: item.Category,
				Amount:   item.Amount,
				Basis:    item.CalculationBasis,
			})
		}
		newCompare := make([]budgetCompare, 0, len(*req.BudgetItems))
		for _, item := range *req.BudgetItems {
			newCompare = append(newCompare, budgetCompare{
				Category: item.Category,
				Amount:   item.Amount,
				Basis:    item.CalculationBasis,
			})
		}

		currentJSON, _ := json.Marshal(currentCompare)
		newJSON, _ := json.Marshal(newCompare)

		// 对比新旧是否有差异
		if string(currentJSON) != string(newJSON) {
			hasDiff = true

			// 变更日志中存储完整的预算记录 JSON（用于审批时应用变更和可追溯性）
			fullCurrentJSON, _ := json.Marshal(currentBudgetItems)
			fullNewModels := make([]model.ProjectBudget, 0, len(*req.BudgetItems))
			for _, item := range *req.BudgetItems {
				fullNewModels = append(fullNewModels, model.ProjectBudget{
					ProjectID:        projectID,
					Category:         item.Category,
					CategoryName:     model.BudgetCategoryNames[item.Category],
					Amount:           item.Amount,
					CalculationBasis: item.CalculationBasis,
				})
			}
			fullNewJSON, _ := json.Marshal(fullNewModels)
			currentStr := string(fullCurrentJSON)
			newStr := string(fullNewJSON)

			changeLog := &model.ProjectChangeLog{
				ProjectID:       projectID,
				ChangeType:      "change_request",
				FieldName:       strPtr("budget_items"),
				OldValue:        &currentStr,
				NewValue:        &newStr,
				OperatorAccount: operatorAccount,
			}
			if err := changeLogRepo.Create(changeLog); err != nil {
				slog.ErrorContext(ctx, "变更申请-创建预算变更日志失败", "project_id", projectID, "error", err)
				return nil, err
			}
		}
	}
	// 2b. end_date 变更
	if req.EndDate != nil {
		newEndDate, err := time.Parse("2006-01-02", *req.EndDate)
		if err != nil {
			slog.WarnContext(ctx, "变更申请-结束日期格式错误", "endDate", *req.EndDate)
			return nil, ErrInvalidDates
		}
		currentDateStr := project.EndDate.Format("2006-01-02")
		if currentDateStr != *req.EndDate {
			hasDiff = true
			newDateStr := newEndDate.Format("2006-01-02")
			changeLog := &model.ProjectChangeLog{
				ProjectID:       projectID,
				ChangeType:      "change_request",
				FieldName:       strPtr("end_date"),
				OldValue:        &currentDateStr,
				NewValue:        &newDateStr,
				OperatorAccount: operatorAccount,
			}
			if err := changeLogRepo.Create(changeLog); err != nil {
				slog.ErrorContext(ctx, "变更申请-创建日期变更日志失败", "project_id", projectID, "error", err)
				return nil, err
			}
		}
	}

	// 2c. new_manager_account 变更
	if req.NewManagerAccount != nil {
		// 查询当前项目经理
		memberRepo := repository.NewProjectMemberRepo(tx)
		currentMembers, err := memberRepo.FindByProjectID(projectID)
		if err != nil {
			slog.ErrorContext(ctx, "变更申请-查询当前成员失败", "project_id", projectID, "error", err)
			return nil, err
		}
		var currentManagerAccount string
		for _, m := range currentMembers {
			if m.Role == "manager" {
				currentManagerAccount = m.UserAccount
				break
			}
		}
		if currentManagerAccount != *req.NewManagerAccount {
			hasDiff = true
			changeLog := &model.ProjectChangeLog{
				ProjectID:       projectID,
				ChangeType:      "change_request",
				FieldName:       strPtr("manager"),
				OldValue:        &currentManagerAccount,
				NewValue:        req.NewManagerAccount,
				OperatorAccount: operatorAccount,
			}
			if err := changeLogRepo.Create(changeLog); err != nil {
				slog.ErrorContext(ctx, "变更申请-创建经理变更日志失败", "project_id", projectID, "error", err)
				return nil, err
			}
		}
	}

	// 3. 至少一项有实际差异
	if !hasDiff {
		return nil, ErrChangeNoDiff
	}

	// 4. 创建汇总记录（变更原因）
	reasonLog := &model.ProjectChangeLog{
		ProjectID:       projectID,
		ChangeType:      "change_request",
		OldValue:        &req.Reason,
		OperatorAccount: operatorAccount,
	}
	if err := changeLogRepo.Create(reasonLog); err != nil {
		slog.ErrorContext(ctx, "变更申请-创建原因日志失败", "project_id", projectID, "error", err)
		return nil, err
	}

	// 5. 重新查询并返回详情
	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "变更申请-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := budgetRepo.FindByProjectID(projectID)
	members, _ := repository.NewProjectMemberRepo(tx).FindByProjectID(projectID)
	changeLogs, _ := changeLogRepo.FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// ApproveChange 变更审批
//
// 功能描述：查询项目最近未审批的变更申请（change_type="change_request" 且未被审批的记录）。
// 审批通过时遍历变更日志，按 field_name 应用变更（预算替换、日期更新、经理替换），
// 审批驳回时仅记录驳回日志。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param req ChangeApproveRequest 变更审批请求
// @param operatorAccount string 操作者账号
// @return *ProjectDetailResponse 项目详情
// @return error 项目不存在或操作失败时返回错误
func (s *ProjectService) ApproveChange(ctx context.Context, tx *gorm.DB, projectID uint64,
	req ChangeApproveRequest, operatorAccount string) (*ProjectDetailResponse, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	budgetRepo := repository.NewProjectBudgetRepo(tx)
	changeLogRepo := repository.NewProjectChangeLogRepo(tx)
	memberRepo := repository.NewProjectMemberRepo(tx)

	// 1. 查询项目
	_, err := projectRepo.FindByID(projectID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.ErrorContext(ctx, "变更审批-查询项目失败", "project_id", projectID, "error", err)
		return nil, err
	}

	// 2. 查询所有 change_request 记录
	changeRequests, err := changeLogRepo.FindByProjectIDAndType(projectID, "change_request")
	if err != nil {
		slog.ErrorContext(ctx, "变更审批-查询变更请求失败", "project_id", projectID, "error", err)
		return nil, err
	}
	if len(changeRequests) == 0 {
		return nil, ErrChangeNoDiff
	}

	// 3. 检查是否已有审批记录（排除已审批的变更申请）
	// 找到最新的 change_request 记录时间，如已存在该时间之后的 change_approve/change_approve_reject 则认为已处理
	allLogs, err := changeLogRepo.FindByProjectID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "变更审批-查询全部日志失败", "project_id", projectID, "error", err)
		return nil, err
	}
	latestRequestTime := changeRequests[len(changeRequests)-1].CreatedAt
	for _, log := range allLogs {
		if (log.ChangeType == "change_approve" || log.ChangeType == "change_approve_reject") &&
			!log.CreatedAt.Before(latestRequestTime) {
			return nil, ErrChangeNoDiff
		}
	}

	if req.Approved {
		// 4a. 审批通过：遍历 change_log，按 field_name 应用变更
		for _, cr := range changeRequests {
			// 跳过汇总记录（field_name 为 nil 的是变更原因记录）
			if cr.FieldName == nil {
				continue
			}

			switch *cr.FieldName {
			case "budget_items":
				// 删除旧预算，从 new_value 反序列化并批量为新预算
				if cr.NewValue == nil {
					continue
				}
				var newBudgetItems []model.ProjectBudget
				if err := json.Unmarshal([]byte(*cr.NewValue), &newBudgetItems); err != nil {
					slog.ErrorContext(ctx, "变更审批-反序列化新预算失败", "project_id", projectID, "error", err)
					return nil, err
				}

				if err := budgetRepo.DeleteByProjectID(projectID); err != nil {
					slog.ErrorContext(ctx, "变更审批-删除旧预算失败", "project_id", projectID, "error", err)
					return nil, err
				}
				if err := budgetRepo.BatchCreate(newBudgetItems); err != nil {
					slog.ErrorContext(ctx, "变更审批-批量创建新预算失败", "project_id", projectID, "error", err)
					return nil, err
				}

				// 重算预算总额
				var budgetTotal float64
				for _, item := range newBudgetItems {
					budgetTotal += item.Amount
				}
				if err := projectRepo.Updates(projectID, map[string]interface{}{
					"budget_total": budgetTotal,
				}); err != nil {
					slog.ErrorContext(ctx, "变更审批-更新预算总额失败", "project_id", projectID, "error", err)
					return nil, err
				}

			case "end_date":
				if cr.NewValue == nil {
					continue
				}
				newDate, err := time.Parse("2006-01-02", *cr.NewValue)
				if err != nil {
					slog.ErrorContext(ctx, "变更审批-解析新日期失败", "value", *cr.NewValue)
					return nil, ErrInvalidDates
				}
				if err := projectRepo.Updates(projectID, map[string]interface{}{
					"end_date": newDate,
				}); err != nil {
					slog.ErrorContext(ctx, "变更审批-更新结束日期失败", "project_id", projectID, "error", err)
					return nil, err
				}

			case "manager":
				if cr.NewValue == nil {
					continue
				}
				if err := memberRepo.UpsertManager(projectID, *cr.NewValue); err != nil {
					slog.ErrorContext(ctx, "变更审批-Upsert项目经理失败", "project_id", projectID, "error", err)
					return nil, err
				}
			}
		}

		// 记录变更审批通过日志
		approveLog := &model.ProjectChangeLog{
			ProjectID:       projectID,
			ChangeType:      "change_approve",
			OldValue:        &req.Comment,
			OperatorAccount: operatorAccount,
		}
		if err := changeLogRepo.Create(approveLog); err != nil {
			slog.ErrorContext(ctx, "变更审批-创建审批日志失败", "project_id", projectID, "error", err)
			return nil, err
		}
	} else {
		// 4b. 审批驳回：仅记录驳回日志
		rejectLog := &model.ProjectChangeLog{
			ProjectID:       projectID,
			ChangeType:      "change_approve_reject",
			OldValue:        &req.Comment,
			OperatorAccount: operatorAccount,
		}
		if err := changeLogRepo.Create(rejectLog); err != nil {
			slog.ErrorContext(ctx, "变更审批-创建驳回日志失败", "project_id", projectID, "error", err)
			return nil, err
		}
	}

	// 5. 重新查询并返回详情
	updated, err := projectRepo.FindByID(projectID)
	if err != nil {
		slog.ErrorContext(ctx, "变更审批-重新查询失败", "project_id", projectID, "error", err)
		return nil, err
	}
	budgetItems, _ := budgetRepo.FindByProjectID(projectID)
	members, _ := memberRepo.FindByProjectID(projectID)
	changeLogs, _ := changeLogRepo.FindByProjectID(projectID)
	return buildDetailResponse(updated, budgetItems, members, changeLogs), nil
}

// strPtr 返回字符串指针，用于构建 change_log 的 field_name 字段
func strPtr(s string) *string {
	return &s
}

// ==================== 附件上传 ====================

// UploadAttachment 上传项目附件
//
// 功能描述：校验项目存在性、文件类型（PDF/JPEG/PNG）和文件大小，
// 使用 crypto/rand 生成 UUID 作为存储文件名并保留原始扩展名，
// 按日期创建子目录后存储文件，最后在数据库创建附件记录。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param fileHeader *multipart.FileHeader 上传的文件头
// @param operatorAccount string 操作者账号
// @param uploadDir string 上传根目录
// @param maxSizeMB int64 单文件最大大小（MB）
// @return *model.ProjectAttachment 附件记录
// @return error 校验或存储失败时返回错误
func (s *ProjectService) UploadAttachment(ctx context.Context, tx *gorm.DB, projectID uint64,
	fileHeader *multipart.FileHeader, operatorAccount, uploadDir string, maxSizeMB int64) (*model.ProjectAttachment, error) {
	tx = tx.WithContext(ctx)
	projectRepo := repository.NewProjectRepo(tx)
	attachmentRepo := repository.NewProjectAttachmentRepo(tx)

	// 1. 校验项目存在
	if _, err := projectRepo.FindByID(projectID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		slog.Error("UploadAttachment-查询项目失败", "error", err, "projectId", projectID)
		return nil, err
	}

	// 2. 校验 MIME 类型：仅允许 PDF、JPEG、PNG
	allowedTypes := map[string]bool{
		"application/pdf": true,
		"image/jpeg":      true,
		"image/png":       true,
	}
	mimeType := fileHeader.Header.Get("Content-Type")
	if !allowedTypes[mimeType] {
		slog.Warn("UploadAttachment-不允许的文件类型", "mimeType", mimeType, "filename", fileHeader.Filename)
		return nil, fmt.Errorf("%w: %s", ErrInvalidFileType, mimeType)
	}

	// 3. 校验文件大小
	maxSize := maxSizeMB * 1024 * 1024
	if fileHeader.Size > maxSize {
		slog.Warn("UploadAttachment-文件大小超限", "size", fileHeader.Size, "maxSize", maxSize)
		return nil, fmt.Errorf("%w: 最大 %dMB", ErrFileSizeExceeded, maxSizeMB)
	}

	// 4. 生成 UUID 作为存储文件名，保留原始扩展名
	ext := filepath.Ext(fileHeader.Filename)
	uuid := make([]byte, 16)
	if _, err := rand.Read(uuid); err != nil {
		slog.Error("UploadAttachment-生成UUID失败", "error", err)
		return nil, err
	}
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // UUID version 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // UUID variant
	storedFilename := fmt.Sprintf("%x-%x-%x-%x-%x%s",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:], ext)

	// 5. 创建日期子目录
	dateDir := time.Now().Format("2006-01")
	destDir := filepath.Join(uploadDir, dateDir)
	if err := os.MkdirAll(destDir, 0755); err != nil {
		slog.Error("UploadAttachment-创建目录失败", "error", err, "dir", destDir)
		return nil, err
	}

	// 6. 复制文件内容
	destPath := filepath.Join(destDir, storedFilename)

	srcFile, err := fileHeader.Open()
	if err != nil {
		slog.Error("UploadAttachment-打开上传文件失败", "error", err)
		return nil, err
	}
	defer srcFile.Close()

	dstFile, err := os.Create(destPath)
	if err != nil {
		slog.Error("UploadAttachment-创建目标文件失败", "error", err, "path", destPath)
		return nil, err
	}
	defer dstFile.Close()

	if _, err := io.Copy(dstFile, srcFile); err != nil {
		slog.Error("UploadAttachment-文件复制失败", "error", err)
		// 复制失败后清理本地残留文件
		os.Remove(destPath)
		return nil, err
	}

	// 7. 创建附件记录
	att := &model.ProjectAttachment{
		ProjectID:    projectID,
		Filename:     storedFilename,
		OriginalName: fileHeader.Filename,
		FilePath:     destPath,
		FileSize:     fileHeader.Size,
		MimeType:     mimeType,
		UploadedBy:   operatorAccount,
	}
	if err := attachmentRepo.Create(att); err != nil {
		slog.Error("UploadAttachment-创建附件记录失败", "error", err, "projectId", projectID)
		// 数据库写入失败时清理已落盘的文件
		os.Remove(destPath)
		return nil, err
	}

	return att, nil
}

// GetAttachment 获取项目附件
//
// 功能描述：根据附件 ID 查询附件记录，并校验附件归属的项目 ID 是否匹配。
// 用于附件下载/预览端点，FilePath 字段仅服务端读取，不暴露给前端。
//
// @param ctx context.Context 请求上下文
// @param tx *gorm.DB 租户 Schema 事务实例
// @param projectID uint64 项目 ID
// @param attachmentID uint64 附件 ID
// @return *model.ProjectAttachment 附件记录
// @return error 附件不存在或归属不匹配时返回 ErrProjectNotFound
func (s *ProjectService) GetAttachment(ctx context.Context, tx *gorm.DB, projectID, attachmentID uint64) (*model.ProjectAttachment, error) {
	attachmentRepo := repository.NewProjectAttachmentRepo(tx)
	att, err := attachmentRepo.FindByID(attachmentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	if att.ProjectID != projectID {
		return nil, ErrProjectNotFound
	}
	return att, nil
}
