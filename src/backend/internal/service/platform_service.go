// 平台核心业务逻辑层
//
// 功能描述：封装 R0 服务商平台管理所需的全部业务逻辑，包括企业入驻（多 Schema 初始化）、
//
//	企业列表查询、企业详情（跨 Schema 统计）、企业状态变更（状态机校验）、
//	平台监控指标汇总、平台配置读写
//
// 作者：易研智云团队
// 使用场景：handler/platform.go 中所有平台端点的业务逻辑实现
package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"yiyan-backend/internal/model"
	"yiyan-backend/internal/repository"
)

// ==================== Sentinel Errors ====================

var (
	// ErrTaxIDDuplicate 企业税号已存在（入驻时唯一性校验失败）
	ErrTaxIDDuplicate = errors.New("企业税号已存在")

	// ErrEnterpriseNotFound 企业不存在
	ErrEnterpriseNotFound = errors.New("企业不存在")

	// ErrInvalidStatusTransition 不允许的状态变更（违反状态机规则）
	ErrInvalidStatusTransition = errors.New("不允许的状态变更")

	// ErrInvalidLogLevel 无效的日志级别（合法值：debug, info, warn, error）
	ErrInvalidLogLevel = errors.New("无效的日志级别")

	// ErrSchemaCreationFailed Schema（数据库）创建失败
	ErrSchemaCreationFailed = errors.New("schema 创建失败")
)

// enterpriseIDRegex 企业 ID 格式校验（32 位十六进制 UUID 去横线）
//
// 功能描述：用于防御 SQL 注入，确保从 URL 参数传入的 enterpriseID 仅包含安全字符，
//
//	在校验通过后，使用 fmt.Sprintf 拼接 schema/table 名称是安全的
var enterpriseIDRegex = regexp.MustCompile(`^[a-f0-9]{32}$`)

// ==================== 自定义类型 ====================

// DateTime 自定义时间类型，JSON 解析接受前端 "YYYY-MM-DD HH:mm:ss" 格式
//
// 功能描述：封装 time.Time，实现 json.Unmarshaler 和 json.Marshaler 接口，
// 使 JSON 反序列化时能解析前端日期选择器的格式 "2006-01-02 15:04:05"，
// 同时支持 RFC3339 作为 fallback
type DateTime struct {
	time.Time
}

// UnmarshalJSON 实现 json.Unmarshaler，支持 "2006-01-02 15:04:05" 和 RFC3339 两种格式
func (dt *DateTime) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), "\"")
	if s == "" || s == "null" {
		return nil
	}
	// 优先尝试前端日期选择器格式
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
	if err != nil {
		// fallback RFC3339
		t, err = time.Parse(time.RFC3339, s)
		if err != nil {
			return fmt.Errorf("parsing time %q as \"2006-01-02 15:04:05\" or RFC3339: %w", s, err)
		}
	}
	dt.Time = t
	return nil
}

// MarshalJSON 实现 json.Marshaler，输出 "2006-01-02 15:04:05" 格式
func (dt DateTime) MarshalJSON() ([]byte, error) {
	if dt.IsZero() {
		return []byte("null"), nil
	}
	return []byte(`"` + dt.Format("2006-01-02 15:04:05") + `"`), nil
}

// ==================== DTO ====================

// OnboardRequest 企业入驻请求
type OnboardRequest struct {
	Name      string    `json:"name"`                // 企业名称（最长200字符）
	TaxID     string    `json:"taxId"`               // 统一社会信用代码（最长50字符）
	Industry  string    `json:"industry"`            // 行业分类（最长50字符）
	ExpiredAt *DateTime `json:"expiredAt,omitempty"` // 到期时间（可选）
}

// OnboardResponse 企业入驻响应
//
// 功能描述：入驻成功后返回企业 ID、自动生成的管理员账号及随机密码
type OnboardResponse struct {
	EnterpriseID  string `json:"enterpriseId"`  // 企业 ID（32 位 UUID 去横线）
	AdminAccount  string `json:"adminAccount"`  // 管理员账号（固定 "admin"）
	AdminPassword string `json:"adminPassword"` // 管理员随机密码（16 位字母数字）
}

// EnterpriseDetailResponse 企业详情响应
type EnterpriseDetailResponse struct {
	EnterpriseID string `json:"enterpriseId"`        // 企业 ID
	Name         string `json:"name"`                // 企业名称
	TaxID        string `json:"taxId"`               // 统一社会信用代码
	Industry     string `json:"industry"`            // 行业分类
	Status       string `json:"status"`              // 企业状态（active/suspended/archived）
	CreatedAt    string `json:"createdAt"`           // 创建时间
	ExpiredAt    string `json:"expiredAt,omitempty"` // 到期时间（空值时不输出）
	ActiveUsers  int64  `json:"activeUsers"`         // 最近 30 天活跃用户数
	DataRows     int64  `json:"dataRows"`            // 该企业 schema 下数据总行数（近似）
	APICalls30d  int64  `json:"apiCalls30d"`         // 最近 30 天 API 调用次数（暂未实现）
}

// UpdateStatusRequest 状态变更请求
type UpdateStatusRequest struct {
	Status string `json:"status"`           // 目标状态（active/suspended/archived）
	Reason string `json:"reason,omitempty"` // 变更原因（可选）
}

// PlatformMonitorResponse 平台监控响应
type PlatformMonitorResponse struct {
	TotalEnterprises  int64 `json:"totalEnterprises"`  // 平台企业总数
	ActiveEnterprises int64 `json:"activeEnterprises"` // 活跃企业数（status=active）
	TotalUsers        int64 `json:"totalUsers"`        // 全部租户的用户总数
	APICallsToday     int64 `json:"apiCallsToday"`     // 今日 API 调用次数（暂未实现）
	AvgResponseMs     int64 `json:"avgResponseMs"`     // 平均响应时间（暂未实现）
}

// PlatformConfigRequest 平台配置请求
type PlatformConfigRequest struct {
	LogLevel string `json:"logLevel,omitempty"` // 日志级别（可选，合法值：debug/info/warn/error）
}

// PlatformConfigResponse 平台配置响应
type PlatformConfigResponse struct {
	LogLevel string `json:"logLevel"` // 当前日志级别
}

// ==================== PlatformService ====================

// PlatformService 平台核心业务服务
//
// 功能描述：封装平台层所有业务逻辑，协调多个仓储完成事务性操作
type PlatformService struct {
	db             *gorm.DB                             // 数据库连接（平台 Schema）
	enterpriseRepo *repository.EnterpriseRepo           // 企业仓储
	configRepo     *repository.PlatformConfigRepo       // 平台配置仓储
	logRepo        *repository.PlatformOperationLogRepo // 操作日志仓储
}

// NewPlatformService 创建平台服务实例
//
// @param db *gorm.DB GORM 数据库实例（平台 Schema）
// @return *PlatformService 平台服务
func NewPlatformService(db *gorm.DB) *PlatformService {
	return &PlatformService{
		db:             db,
		enterpriseRepo: repository.NewEnterpriseRepo(db),
		configRepo:     repository.NewPlatformConfigRepo(db),
		logRepo:        repository.NewPlatformOperationLogRepo(db),
	}
}

// ==================== 方法实现 ====================

// OnboardEnterprise 企业入驻
//
// 功能描述：在事务中完成企业注册、Schema 创建、DDL 克隆、角色/策略复制、
//
//	管理员创建、操作日志写入共 9 个步骤，任一步骤失败自动回滚
//
// @param ctx context.Context 请求上下文
// @param req OnboardRequest 入驻请求参数
// @param operatorID string 操作人 ID
// @param clientIP string 客户端 IP
// @return *OnboardResponse 入驻成功响应（企业 ID + 管理员账号密码）
// @return error 入驻失败时返回对应 sentinel error
func (s *PlatformService) OnboardEnterprise(ctx context.Context, req OnboardRequest, operatorID, clientIP string) (*OnboardResponse, error) {
	// 生成企业 ID（32 位 UUID 去横线）
	enterpriseID := strings.ReplaceAll(uuid.New().String(), "-", "")
	// 生成管理员随机密码
	password, err := generatePassword(16)
	if err != nil {
		slog.Error("企业入驻-生成管理员密码失败", "error", err)
		return nil, fmt.Errorf("生成管理员密码失败: %w", err)
	}
	schemaName := "tenant_" + enterpriseID

	// Step A（事务前）: CREATE DATABASE（MySQL DDL 会隐式提交事务，必须放在事务外）
	createDBSQL := fmt.Sprintf("CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci", schemaName)
	if err := s.db.Exec(createDBSQL).Error; err != nil {
		slog.Error("企业入驻-Schema创建失败", "error", err, "schema", schemaName)
		return nil, ErrSchemaCreationFailed
	}

	// Step B（事务前）: 克隆 DDL — 从 information_schema 获取 tenant_template 所有表
	var tables []string
	if err := s.db.Raw("SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'tenant_template'").Scan(&tables).Error; err != nil {
		slog.Error("企业入驻-获取模板表列表失败", "error", err)
		// 补偿清理已创建的 Schema（忽略清理错误，由运维定期清理）
		s.db.Exec("DROP DATABASE IF EXISTS `" + schemaName + "`")
		return nil, fmt.Errorf("获取模板表列表失败: %w", err)
	}
	for _, table := range tables {
		createTableSQL := fmt.Sprintf("CREATE TABLE `%s`.`%s` LIKE `tenant_template`.`%s`", schemaName, table, table)
		if err := s.db.Exec(createTableSQL).Error; err != nil {
			slog.Error("企业入驻-克隆表失败", "error", err, "table", table, "schema", schemaName)
			// 补偿清理
			s.db.Exec("DROP DATABASE IF EXISTS `" + schemaName + "`")
			return nil, fmt.Errorf("克隆表 %s 失败: %w", table, err)
		}
	}

	// Step C（事务内）: DML 操作，事务具备回滚能力（DDL 已在外层完成）
	err = s.db.Transaction(func(tx *gorm.DB) error {
		entRepo := repository.NewEnterpriseRepo(tx)

		// C1: 检查 tax_id 唯一性
		exists, err := entRepo.ExistsByTaxID(req.TaxID)
		if err != nil {
			slog.Error("企业入驻-检查税号唯一性失败", "error", err, "taxId", req.TaxID)
			return fmt.Errorf("检查税号唯一性失败: %w", err)
		}
		if exists {
			return ErrTaxIDDuplicate
		}

		// C2: INSERT 企业记录
		var expiredAtPtr *time.Time
		if req.ExpiredAt != nil {
			t := req.ExpiredAt.Time
			expiredAtPtr = &t
		}
		ent := &model.Enterprise{
			EnterpriseID: enterpriseID,
			Name:         req.Name,
			TaxID:        req.TaxID,
			Industry:     req.Industry,
			Status:       "active",
			ExpiredAt:    expiredAtPtr,
		}
		if err := entRepo.Create(ent); err != nil {
			// 捕获 MySQL 1062 Duplicate entry 错误（并发安全性兜底）
			if isMySQLDuplicateError(err) {
				return ErrTaxIDDuplicate
			}
			slog.Error("企业入驻-创建企业记录失败", "error", err, "enterpriseId", enterpriseID)
			return fmt.Errorf("创建企业记录失败: %w", err)
		}

		// C3: 复制角色（DML 语句，事务内可回滚）
		copyRoleSQL := fmt.Sprintf("INSERT INTO `%s`.role SELECT * FROM tenant_template.role", schemaName)
		if err := tx.Exec(copyRoleSQL).Error; err != nil {
			slog.Error("企业入驻-复制角色失败", "error", err, "schema", schemaName)
			return fmt.Errorf("复制角色失败: %w", err)
		}

		// C4: 复制 Casbin 策略
		copyCasbinSQL := fmt.Sprintf("INSERT INTO `%s`.casbin_rule SELECT * FROM tenant_template.casbin_rule", schemaName)
		if err := tx.Exec(copyCasbinSQL).Error; err != nil {
			slog.Error("企业入驻-复制Casbin策略失败", "error", err, "schema", schemaName)
			return fmt.Errorf("复制Casbin策略失败: %w", err)
		}

		// C5: 创建 R5 管理员（role_id=5）
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
		if err != nil {
			slog.Error("企业入驻-管理员密码哈希生成失败", "error", err)
			return fmt.Errorf("密码哈希生成失败: %w", err)
		}
		insertAdminSQL := fmt.Sprintf("INSERT INTO `%s`.user (account, password_hash, name, enterprise_id, role_id, is_first_login, is_disabled) VALUES (?, ?, ?, ?, 5, 1, 0)", schemaName)
		if err := tx.Exec(insertAdminSQL, "admin", string(hash), "系统管理员", enterpriseID).Error; err != nil {
			slog.Error("企业入驻-创建管理员用户失败", "error", err, "enterpriseId", enterpriseID)
			return fmt.Errorf("创建管理员用户失败: %w", err)
		}

		// C6: 写操作日志
		logRepo := repository.NewPlatformOperationLogRepo(tx)
		opLog := &model.PlatformOperationLog{
			UserID:    operatorID,
			Action:    "CREATE_ENTERPRISE",
			Target:    enterpriseID,
			Detail:    "企业入驻: " + req.Name,
			IPAddress: clientIP,
		}
		if err := logRepo.Create(opLog); err != nil {
			slog.Error("企业入驻-写入操作日志失败", "error", err, "enterpriseId", enterpriseID)
			return fmt.Errorf("写入操作日志失败: %w", err)
		}

		return nil
	})

	if err != nil {
		slog.Error("企业入驻事务失败", "error", err, "name", req.Name, "taxId", req.TaxID)
		// 事务失败时补偿清理已创建的 Schema（忽略清理错误，由运维定期清理）
		s.db.Exec("DROP DATABASE IF EXISTS `" + schemaName + "`")
		return nil, err
	}

	return &OnboardResponse{
		EnterpriseID:  enterpriseID,
		AdminAccount:  "admin",
		AdminPassword: password,
	}, nil
}

// ListEnterprises 企业列表分页查询
//
// 功能描述：按条件分页查询企业列表，支持按 status 筛选和 keyword 模糊搜索
//
// @param ctx context.Context 请求上下文
// @param page int 页码（< 1 时默认为 1）
// @param pageSize int 每页数量（< 1 时默认 20，> 100 时截断为 100）
// @param status string 状态筛选（空字符串表示不过滤）
// @param keyword string 关键字模糊搜索 name/tax_id（空字符串表示不过滤）
// @return *model.PageResponse 分页响应（List=[]model.Enterprise, Total=总记录数）
// @return error 查询失败时返回错误
func (s *PlatformService) ListEnterprises(ctx context.Context, page, pageSize int, status, keyword string) (*model.PageResponse, error) {
	// 默认值处理
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	enterprises, total, err := s.enterpriseRepo.ListWithFilter(page, pageSize, status, keyword)
	if err != nil {
		slog.Error("查询企业列表失败", "error", err)
		return nil, fmt.Errorf("查询企业列表失败: %w", err)
	}

	return &model.PageResponse{
		List:     enterprises,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

// GetEnterpriseDetail 获取企业详情
//
// 功能描述：查询企业基础信息，并跨 Schema 统计活跃用户数、数据总行数
//
// @param ctx context.Context 请求上下文
// @param enterpriseID string 企业 ID
// @return *EnterpriseDetailResponse 企业详情响应
// @return error 企业不存在或查询失败时返回错误
func (s *PlatformService) GetEnterpriseDetail(ctx context.Context, enterpriseID string) (*EnterpriseDetailResponse, error) {
	// enterpriseID 来自 URL 参数，必须校验格式后才可用于拼接 SQL
	if !enterpriseIDRegex.MatchString(enterpriseID) {
		return nil, ErrEnterpriseNotFound
	}

	ent, err := s.enterpriseRepo.FindByID(enterpriseID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrEnterpriseNotFound
		}
		slog.Error("查询企业详情失败", "error", err, "enterpriseId", enterpriseID)
		return nil, fmt.Errorf("查询企业失败: %w", err)
	}

	resp := &EnterpriseDetailResponse{
		EnterpriseID: ent.EnterpriseID,
		Name:         ent.Name,
		TaxID:        ent.TaxID,
		Industry:     ent.Industry,
		Status:       ent.Status,
		CreatedAt:    ent.CreatedAt.Format("2006-01-02 15:04:05"),
	}

	if ent.ExpiredAt != nil {
		resp.ExpiredAt = ent.ExpiredAt.Format("2006-01-02 15:04:05")
	}

	schemaName := "tenant_" + enterpriseID

	// 跨 Schema 查询活跃用户数（最近 30 天有成功登录记录）
	resp.ActiveUsers = s.countActiveUsers(schemaName)

	// 跨 Schema 查询数据行数（information_schema 近似值）
	resp.DataRows = s.countDataRows(schemaName)

	// API 调用次数暂未实现
	resp.APICalls30d = 0

	return resp, nil
}

// UpdateEnterpriseStatus 更新企业状态
//
// 功能描述：执行状态机校验后，在事务中更新企业状态并记录操作日志
//
//	状态转换规则：
//	  active    → suspended | archived
//	  suspended → active | archived
//	  archived  → 无（终态，不可变更）
//	相同状态 PUT 为幂等操作，不视为错误
//
// @param ctx context.Context 请求上下文
// @param enterpriseID string 企业 ID
// @param req UpdateStatusRequest 状态变更请求
// @param operatorID string 操作人 ID
// @param clientIP string 客户端 IP
// @return error 变更失败时返回 sentinel error
func (s *PlatformService) UpdateEnterpriseStatus(ctx context.Context, enterpriseID string, req UpdateStatusRequest, operatorID, clientIP string) error {
	// enterpriseID 来自 URL 参数，必须校验格式后才可用于拼接 SQL
	if !enterpriseIDRegex.MatchString(enterpriseID) {
		return ErrEnterpriseNotFound
	}

	// 校验目标状态合法性
	if !isValidEnterpriseStatus(req.Status) {
		return ErrInvalidStatusTransition
	}

	// 查询企业当前状态
	ent, err := s.enterpriseRepo.FindByID(enterpriseID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrEnterpriseNotFound
		}
		slog.Error("更新企业状态-查询企业失败", "error", err, "enterpriseId", enterpriseID)
		return fmt.Errorf("查询企业失败: %w", err)
	}

	// 幂等性：相同状态不视为错误
	if ent.Status == req.Status {
		return nil
	}

	// 状态机校验
	if !isValidStatusTransition(ent.Status, req.Status) {
		return ErrInvalidStatusTransition
	}

	// 事务内原子更新状态 + 记录日志
	err = s.db.Transaction(func(tx *gorm.DB) error {
		entRepo := repository.NewEnterpriseRepo(tx)

		// 使用 WHERE status = ? 原子更新，防止 TOCTOU 竞态
		rowsAffected, err := entRepo.UpdateStatusAtomic(enterpriseID, ent.Status, req.Status)
		if err != nil {
			slog.Error("更新企业状态-原子更新失败", "error", err, "enterpriseId", enterpriseID)
			return fmt.Errorf("更新企业状态失败: %w", err)
		}
		if rowsAffected == 0 {
			// 并发冲突：企业状态已被其他请求修改
			return ErrInvalidStatusTransition
		}

		logRepo := repository.NewPlatformOperationLogRepo(tx)
		detail := fmt.Sprintf("状态变更: %s → %s", ent.Status, req.Status)
		if req.Reason != "" {
			detail += "，原因: " + req.Reason
		}
		opLog := &model.PlatformOperationLog{
			UserID:    operatorID,
			Action:    "UPDATE_ENTERPRISE_STATUS",
			Target:    enterpriseID,
			Detail:    detail,
			IPAddress: clientIP,
		}
		if err := logRepo.Create(opLog); err != nil {
			slog.Error("更新企业状态-写入操作日志失败", "error", err, "enterpriseId", enterpriseID)
			return fmt.Errorf("写入操作日志失败: %w", err)
		}

		return nil
	})

	if err != nil {
		return err
	}

	return nil
}

// GetPlatformMonitor 获取平台监控指标
//
// 功能描述：查询平台企业总数、活跃企业数，并跨所有租户 Schema 汇总用户总数
//
// @param ctx context.Context 请求上下文
// @return *PlatformMonitorResponse 平台监控指标
// @return error 查询失败时返回错误
func (s *PlatformService) GetPlatformMonitor(ctx context.Context) (*PlatformMonitorResponse, error) {
	resp := &PlatformMonitorResponse{}

	// 查询企业统计（平台 Schema）
	var totalEnt, activeEnt int64
	sqlEnterprise := "SELECT COUNT(*) as total, COALESCE(SUM(CASE WHEN status = 'active' THEN 1 ELSE 0 END), 0) as active FROM yiyanzhiyun.enterprise"
	if err := s.db.Raw(sqlEnterprise).Row().Scan(&totalEnt, &activeEnt); err != nil {
		slog.Error("获取平台监控-查询企业统计失败", "error", err)
		return nil, fmt.Errorf("查询企业统计失败: %w", err)
	}
	resp.TotalEnterprises = totalEnt
	resp.ActiveEnterprises = activeEnt

	// 跨 Schema 汇总用户总数
	resp.TotalUsers = s.sumAllTenantUsers()

	// API 调用和响应时间暂未实现
	resp.APICallsToday = 0
	resp.AvgResponseMs = 0

	return resp, nil
}

// UpdatePlatformConfig 更新平台配置
//
// 功能描述：如果请求中 logLevel 非空，则校验并写入；随后读取全部配置构建响应
//
// @param ctx context.Context 请求上下文
// @param req PlatformConfigRequest 平台配置请求
// @return *PlatformConfigResponse 当前平台配置
// @return error 校验失败或写入失败时返回 sentinel error
func (s *PlatformService) UpdatePlatformConfig(ctx context.Context, req PlatformConfigRequest) (*PlatformConfigResponse, error) {
	// 如果 logLevel 不为空，则校验并持久化
	if req.LogLevel != "" {
		if !isValidLogLevel(req.LogLevel) {
			return nil, ErrInvalidLogLevel
		}
		if err := s.configRepo.Upsert("log_level", req.LogLevel); err != nil {
			slog.Error("更新平台配置-写入日志级别失败", "error", err)
			return nil, fmt.Errorf("更新日志级别配置失败: %w", err)
		}
	}

	// 读取全部配置
	configs, err := s.configRepo.GetAll()
	if err != nil {
		slog.Error("更新平台配置-读取平台配置失败", "error", err)
		return nil, fmt.Errorf("读取平台配置失败: %w", err)
	}

	// 从配置列表中提取 log_level 值
	logLevel := findConfigValue(configs, "log_level")
	if logLevel == "" {
		logLevel = "info" // 新系统默认值
	}

	return &PlatformConfigResponse{
		LogLevel: logLevel,
	}, nil
}

// ==================== 私有辅助函数 ====================

// isValidEnterpriseStatus 校验企业状态是否属于合法值
//
// @param status string 状态值
// @return bool 合法返回 true
func isValidEnterpriseStatus(status string) bool {
	switch status {
	case "active", "suspended", "archived":
		return true
	default:
		return false
	}
}

// isValidStatusTransition 校验企业状态转换是否合法
//
// 功能描述：实现企业状态机规则：
//
//	active    → suspended | archived
//	suspended → active | archived
//	archived  → 无（终态不可变更）
//
// @param from string 当前状态
// @param to string 目标状态
// @return bool 合法转换返回 true
func isValidStatusTransition(from, to string) bool {
	// archived 是终态，不可变更
	if from == "archived" {
		return false
	}
	// 同一状态已在上层幂等处理，理论上不会进入此处
	if from == to {
		return true
	}

	switch from {
	case "active":
		return to == "suspended" || to == "archived"
	case "suspended":
		return to == "active" || to == "archived"
	default:
		return false
	}
}

// isValidLogLevel 校验日志级别是否合法
//
// @param level string 日志级别
// @return bool 合法返回 true
func isValidLogLevel(level string) bool {
	switch level {
	case "debug", "info", "warn", "error":
		return true
	default:
		return false
	}
}

// countActiveUsers 查询指定 Schema 下最近 30 天活跃用户数
//
// 功能描述：统计 login_attempt 表中最近 30 天成功登录的去重用户数。
//
//	仅对"表/Schema 不存在"错误（MySQL Error 1146/1049）静默返回 0，
//	其他数据库错误记录日志后返回 0
//
// @param schemaName string Schema 名称（如 "tenant_xxx"）
// @return int64 活跃用户数
func (s *PlatformService) countActiveUsers(schemaName string) int64 {
	var count int64
	sql := fmt.Sprintf("SELECT COUNT(DISTINCT user_account) FROM `%s`.login_attempt WHERE success = 1 AND attempt_time >= DATE_SUB(NOW(), INTERVAL 30 DAY)", schemaName)
	if err := s.db.Raw(sql).Scan(&count).Error; err != nil {
		if !isMySQLTableNotExistError(err) {
			slog.Warn("统计活跃用户数失败", "schema", schemaName, "error", err)
		}
		return 0
	}
	return count
}

// countDataRows 查询指定 Schema 下数据行数近似值
//
// 功能描述：通过 information_schema.TABLES 的 TABLE_ROWS 估算该 Schema 总数据行数。
//
//	使用参数化查询防止 SQL 注入。仅对"表/Schema 不存在"错误（MySQL Error 1146/1049）
//	静默返回 0，其他数据库错误记录日志后返回 0
//
// @param schemaName string Schema 名称（如 "tenant_xxx"）
// @return int64 数据行数
func (s *PlatformService) countDataRows(schemaName string) int64 {
	var count int64
	sql := "SELECT COALESCE(SUM(TABLE_ROWS), 0) FROM information_schema.TABLES WHERE TABLE_SCHEMA = ?"
	if err := s.db.Raw(sql, schemaName).Scan(&count).Error; err != nil {
		if !isMySQLTableNotExistError(err) {
			slog.Warn("统计数据行数失败", "schema", schemaName, "error", err)
		}
		return 0
	}
	return count
}

// sumAllTenantUsers 跨 Schema 汇总所有租户的用户总数
//
// 功能描述：先查所有 enterprise_id，逐一构建 UNION ALL 查询各租户 user 表行数
//
//	如果某租户 Schema 不存在则跳过（兼容入驻失败残留记录）
//
// @return int64 所有租户的用户总数
func (s *PlatformService) sumAllTenantUsers() int64 {
	var enterpriseIDs []string
	if err := s.db.Model(&model.Enterprise{}).Select("enterprise_id").Find(&enterpriseIDs).Error; err != nil {
		return 0
	}
	if len(enterpriseIDs) == 0 {
		return 0
	}

	// 构建 UNION ALL 查询
	var parts []string
	for _, eid := range enterpriseIDs {
		schemaName := "tenant_" + eid
		parts = append(parts, fmt.Sprintf("SELECT COUNT(*) as cnt FROM `%s`.user", schemaName))
	}
	unionSQL := "SELECT COALESCE(SUM(cnt), 0) FROM (\n  " + strings.Join(parts, "\n  UNION ALL\n  ") + "\n) t"

	var total int64
	if err := s.db.Raw(unionSQL).Scan(&total).Error; err != nil {
		// 某个 Schema 可能不存在，返回 0 兜底
		return 0
	}
	return total
}

// findConfigValue 从配置列表中根据 key 查找对应的 value
//
// @param configs []model.PlatformConfig 配置列表
// @param key string 配置键
// @return string 配置值（未找到时返回空字符串）
func findConfigValue(configs []model.PlatformConfig, key string) string {
	for _, cfg := range configs {
		if cfg.ConfigKey == key {
			return cfg.ConfigValue
		}
	}
	return ""
}

// generatePassword 生成指定长度的安全随机密码
//
// 功能描述：使用 crypto/rand 从字母数字字符集中随机选取字符，
//
//	生成高熵密码（用于入驻时自动创建管理员账号）
//
// @param length int 密码长度
// @return string 随机密码
// @return error 随机数生成失败时返回错误
func generatePassword(length int) (string, error) {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(charset))))
		if err != nil {
			return "", fmt.Errorf("生成随机密码失败: %w", err)
		}
		b[i] = charset[n.Int64()]
	}
	return string(b), nil
}

// isMySQLDuplicateError 判断是否为 MySQL 1062 重复键错误
//
// 功能描述：解包 GORM 包装的错误链，检测底层的 MySQL Duplicate entry 错误，
//
//	用于入驻时 tax_id 唯一性并发安全兜底
//
// @param err error 待检测的错误
// @return bool 是 MySQL 1062 错误返回 true
func isMySQLDuplicateError(err error) bool {
	var mysqlErr *mysql.MySQLError
	return errors.As(err, &mysqlErr) && mysqlErr.Number == 1062
}

// isMySQLTableNotExistError 判断是否为 MySQL 表/Schema 不存在错误
//
// 功能描述：检测错误链中是否包含 MySQL Error 1146（Table doesn't exist）或
//
//	1049（Unknown database），用于跨 Schema 统计时区分"Schema 未初始化"和"真正故障"
//
// @param err error 待检测的错误
// @return bool 是 1146 或 1049 错误返回 true
func isMySQLTableNotExistError(err error) bool {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == 1146 || mysqlErr.Number == 1049
	}
	return false
}
