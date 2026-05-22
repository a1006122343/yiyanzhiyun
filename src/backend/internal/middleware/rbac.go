// Casbin RBAC 权限校验中间件
//
// 功能描述：基于 Casbin 的 RBAC 权限校验，从请求上下文提取角色、路径、HTTP 方法，
// 与平台层 casbin_rule 表中的策略匹配，无权限时返回 403。
// 平台路由（/api/v1/platform/*）的权限由 LevelMiddleware 覆盖，RBACMiddleware 跳过平台路由的检查。
// 作者：易研智云团队
// 使用场景：租户路由链（Auth → Level → Tenant → RBAC）中执行细粒度角色权限校验
package middleware

import (
	"net/http"
	"sync"

	"github.com/casbin/casbin/v2"
	casbinmodel "github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
)

// casbinModel 内嵌的 Casbin RBAC Model 定义
//
// 功能描述：使用 RESTful 路径匹配（keyMatch）与 HTTP 方法正则匹配（regexMatch），
// 策略格式：p = sub（角色名）, obj（URL路径, 支持通配符 *）, act（HTTP 方法, 支持正则）
const casbinModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = r.sub == p.sub && keyMatch(r.obj, p.obj) && regexMatch(r.act, p.act)
`

// EnforcerFactory Casbin 执行器单例工厂
//
// 功能描述：管理全局 Casbin Enforcer 实例，从平台层 casbin_rule 表加载策略。
// 线程安全：通过 sync.Mutex 保护双重检查锁懒加载。
// 持有数据库引用以确保中间件调用 GetEnforcer() 时无需外部传参。
type EnforcerFactory struct {
	db       *gorm.DB         // GORM 数据库实例（平台库，含 casbin_rule 表）
	enforcer *casbin.Enforcer // 全局 Casbin Enforcer 单例
	mu       sync.Mutex
}

// NewEnforcerFactory 创建 Casbin 执行器工厂
//
// 功能描述：保存数据库引用，延迟到首次 GetEnforcer() 调用时才初始化 Enforcer。
// @param db *gorm.DB GORM 数据库实例（需连接至平台库，含 casbin_rule 表）
// @return *EnforcerFactory 执行器工厂指针
func NewEnforcerFactory(db *gorm.DB) *EnforcerFactory {
	return &EnforcerFactory{db: db}
}

// GetEnforcer 获取（或创建）全局 Casbin Enforcer
//
// 功能描述：首次调用时使用内嵌 Model + GORM Adapter 初始化 Enforcer，
// 从平台层 casbin_rule 表加载策略并缓存。
// 后续调用直接返回已缓存的 Enforcer 实例，无需再次访问数据库。
// @return *casbin.Enforcer Casbin 执行器
// @return error 初始化失败时返回错误
func (f *EnforcerFactory) GetEnforcer() (*casbin.Enforcer, error) {
	if f.enforcer != nil {
		return f.enforcer, nil
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	// 双重检查
	if f.enforcer != nil {
		return f.enforcer, nil
	}

	// 创建 Casbin Model
	m, err := casbinmodel.NewModelFromString(casbinModel)
	if err != nil {
		return nil, err
	}

	// 创建 GORM Adapter，使用平台库的 casbin_rule 表
	adapter, err := gormadapter.NewAdapterByDB(f.db)
	if err != nil {
		return nil, err
	}

	// 创建 Enforcer
	e, err := casbin.NewEnforcer(m, adapter)
	if err != nil {
		return nil, err
	}

	// 加载策略
	if err := e.LoadPolicy(); err != nil {
		return nil, err
	}

	f.enforcer = e
	return e, nil
}

// RBACMiddleware 返回 Casbin 权限校验中间件
//
// 功能描述：基于用户角色（从 JWT claims 提取）校验请求路径和 HTTP 方法是否有访问权限。
// 平台路由（/api/v1/platform/*）跳过 RBAC 检查，由 LevelMiddleware 单独处理。
// 缺少 role 或角色无权限时返回 403 错误响应。
// @param ef *EnforcerFactory Casbin 执行器工厂
// @return gin.HandlerFunc 中间件处理器
func RBACMiddleware(ef *EnforcerFactory) gin.HandlerFunc {
	return func(c *gin.Context) {
		// 平台路由跳过 RBAC 检查（由 LevelMiddleware 保证仅 R0 可访问）
		path := c.Request.URL.Path
		if len(path) >= 16 && path[:16] == "/api/v1/platform" {
			c.Next()
			return
		}

		role, exists := c.Get("role")
		if !exists || role == "" {
			logger.FromContext(c).Warn("RBACMiddleware：缺少角色信息")
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "缺少角色信息",
				"data":    nil,
			})
			return
		}

		roleStr, ok := role.(string)
		if !ok || roleStr == "" {
			logger.FromContext(c).Warn("RBACMiddleware：角色信息无效",
				"role_type", role,
			)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "角色信息无效",
				"data":    nil,
			})
			return
		}

		method := c.Request.Method

		// 获取 Casbin Enforcer（已通过工厂持有 db 引用，无需外部传参）
		e, err := ef.GetEnforcer()
		if err != nil {
			logger.FromContext(c).Error("RBACMiddleware：权限引擎未就绪",
				"error", err,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeRBACEngineError,
				"message": "权限引擎未就绪",
				"data":    nil,
			})
			return
		}

		allowed, err := e.Enforce(roleStr, path, method)
		if err != nil {
			logger.FromContext(c).Error("RBACMiddleware：权限校验执行失败",
				"role", roleStr,
				"path", path,
				"method", method,
				"error", err,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeRBACEngineError,
				"message": "权限校验失败",
				"data":    nil,
			})
			return
		}

		if !allowed {
			logger.FromContext(c).Warn("RBACMiddleware：角色无权访问资源",
				"role", roleStr,
				"path", path,
				"method", method,
			)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "无权访问该资源",
				"data":    nil,
			})
			return
		}

		c.Next()
	}
}

// NewEnforcerFactoryForTest 创建测试用 EnforcerFactory
//
// 功能描述：使用内嵌 Model 创建纯内存模式 Enforcer（无数据库连接），
// 供单元测试使用，避免依赖真实数据库。
// @return *EnforcerFactory 测试用执行器工厂指针
func NewEnforcerFactoryForTest() *EnforcerFactory {
	m, err := casbinmodel.NewModelFromString(casbinModel)
	if err != nil {
		panic("测试 Model 创建失败: " + err.Error())
	}
	e, err := casbin.NewEnforcer(m)
	if err != nil {
		panic("测试 Enforcer 创建失败: " + err.Error())
	}
	return &EnforcerFactory{enforcer: e}
}
