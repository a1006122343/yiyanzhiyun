// Casbin RBAC 权限校验中间件集成测试
//
// 功能描述：三明治集成测试，验证 EnforcerFactory → GormAdapter → Casbin Enforcer → RBACMiddleware
// 完整调用链。上层由 setupTestContext 驱动，下层由 SQLite 内存数据库替代真实 MySQL，中间层
// EnforcerFactory 使用真实 GormAdapter 从 DB 加载策略。
// 作者：易研智云团队
package middleware

import (
	"net/http"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// =============================================================================
// 集成测试 — PolicyLoad + Enforce 完整链路
// =============================================================================

// TestRBACIntegration_PolicyLoadAndEnforce 验证策略加载与执行完整链路
//
// 功能描述：三明治集成测试，上层驱动模块通过 setupTestContext 构造 Gin 上下文驱动
// RBACMiddleware，中间层 EnforcerFactory 使用真实 GormAdapter + Casbin Enforcer，
// 下层 SQLite 内存数据库替代真实 MySQL 存储策略。
// 包含两个子用例：
//   - TC-RB01：创建 EnforcerFactory → GetEnforcer 触发 GormAdapter 初始化 →
//     AddPolicy → Enforce 完整链路验证
//   - TC-RB02：验证 LoadPolicy 重载后策略保持一致
func TestRBACIntegration_PolicyLoadAndEnforce(t *testing.T) {
	// TC-RB01：创建 EnforcerFactory → GormAdapter 初始化 → 策略加载 → Enforce 验证
	//
	// 功能描述：使用 SQLite 内存数据库模拟 casbin_rule 表，验证 NewEnforcerFactory
	// 懒初始化 → GormAdapter 创建 → LoadPolicy → Enforce 的完整调用链。
	// 覆盖 EnforcerFactory.GetEnforcer() 的完整初始化路径：加锁 → 双重检查 →
	// Model 创建 → Adapter 创建 → Enforcer 创建 → LoadPolicy。
	t.Run("TC-RB01-EnforcerFactory-Init-And-Enforce", func(t *testing.T) {
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		if err != nil {
			t.Fatalf("打开 SQLite 内存数据库失败: %v", err)
		}

		// 创建 EnforcerFactory，延迟到首次 GetEnforcer 时才初始化
		ef := &EnforcerFactory{db: db}

		// GetEnforcer 触发完整懒初始化：加锁 → 双重检查 → Model 创建 →
		// GormAdapter 创建（AutoMigrate casbin_rule 表）→ Enforcer 创建 → LoadPolicy
		enc, err := ef.GetEnforcer()
		if err != nil {
			t.Fatalf("GetEnforcer 失败: %v", err)
		}
		if enc == nil {
			t.Fatal("GetEnforcer 不应返回 nil Enforcer")
		}

		// 加载 R1 完整策略，验证 Enforce 正确
		policies := [][3]string{
			{"R1", "/api/v1/projects", "GET"},
			{"R1", "/api/v1/projects", "POST"},
			{"R1", "/api/v1/projects/*", "(GET|PUT)"},
			{"R1", "/api/v1/projects/*/approve", "PUT"},
			{"R1", "/api/v1/projects/*/suspend", "PUT"},
			{"R1", "/api/v1/projects/*/resume", "PUT"},
			{"R1", "/api/v1/projects/*/apply-complete", "PUT"},
			{"R1", "/api/v1/projects/*/accept", "PUT"},
			{"R1", "/api/v1/projects/*/change-request", "PUT"},
			{"R1", "/api/v1/projects/*/change-request-approve", "PUT"},
			{"R1", "/api/v1/projects/*/attachment", "POST"},
			{"R1", "/api/v1/projects/*/attachments/*/download", "GET"},
		}
		for _, p := range policies {
			if _, err := enc.AddPolicy(p[0], p[1], p[2]); err != nil {
				t.Fatalf("AddPolicy 失败 %v: %v", p, err)
			}
		}

		// 正向 Enforce：R1 GET /api/v1/projects 应放行
		allowed, err := enc.Enforce("R1", "/api/v1/projects", "GET")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if !allowed {
			t.Error("R1 GET /api/v1/projects 应放行")
		}

		// 正向 Enforce：R1 PUT /api/v1/projects/123 应放行（通配符 + 正则方法匹配）
		allowed, err = enc.Enforce("R1", "/api/v1/projects/123", "PUT")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if !allowed {
			t.Error("R1 PUT /api/v1/projects/123 应放行（(GET|PUT) 正则匹配）")
		}

		// 正向 Enforce：附件下载双层通配符
		allowed, err = enc.Enforce("R1", "/api/v1/projects/1/attachments/456/download", "GET")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if !allowed {
			t.Error("R1 GET attachments/download 应放行（双层通配符 */* 匹配）")
		}

		// 负向 Enforce：R1 DELETE /api/v1/projects 应拒绝（无 DELETE 策略）
		allowed, err = enc.Enforce("R1", "/api/v1/projects", "DELETE")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if allowed {
			t.Error("R1 DELETE /api/v1/projects 应拒绝（无 DELETE 策略）")
		}

		// 负向 Enforce：R1 PATCH /api/v1/projects 应拒绝（R1 无 PATCH 策略）
		allowed, err = enc.Enforce("R1", "/api/v1/projects", "PATCH")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if allowed {
			t.Error("R1 PATCH /api/v1/projects 应拒绝（R1 无 PATCH 策略）")
		}

		// 负向 Enforce：R1 DELETE /api/v1/projects/123 应拒绝（keyMatch 前缀匹配
		// 通过，但 R1 策略中无 DELETE 方法，regexMatch 不通过）
		allowed, err = enc.Enforce("R1", "/api/v1/projects/123", "DELETE")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if allowed {
			t.Error("R1 DELETE /api/v1/projects/123 应拒绝（无 DELETE 策略）")
		}

		// 验证 EnforcerFactory 缓存：第二次 GetEnforcer 应返回同一实例
		enc2, err := ef.GetEnforcer()
		if err != nil {
			t.Fatalf("第二次 GetEnforcer 失败: %v", err)
		}
		if enc != enc2 {
			t.Error("两次 GetEnforcer 应返回同一 Enforcer 实例（缓存命中）")
		}
	})

	// TC-RB02：LoadPolicy 重载后策略一致性验证
	//
	// 功能描述：验证通过 AddPolicy 写入 DB 后，LoadPolicy 重载能正确从 DB 读回策略，
	// 确保 GormAdapter 的读（LoadPolicy）/写（AddPolicy）链路一致。AddPolicy 将策略
	// 写入 casbin_rule 表并同步到内存 Enforcer，LoadPolicy 从 casbin_rule 表重新加载
	// 覆盖内存中的策略。
	t.Run("TC-RB02-LoadPolicy-Reload", func(t *testing.T) {
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		if err != nil {
			t.Fatalf("打开 SQLite 内存数据库失败: %v", err)
		}

		ef := &EnforcerFactory{db: db}
		enc, err := ef.GetEnforcer()
		if err != nil {
			t.Fatalf("GetEnforcer 失败: %v", err)
		}

		// 添加测试策略 — AddPolicy 同时写入 DB 和内存 Enforcer
		if _, err := enc.AddPolicy("test_role", "/api/v1/test", "GET"); err != nil {
			t.Fatalf("AddPolicy 失败: %v", err)
		}

		// 验证策略已生效（内存 Enforcer 中）
		allowed, err := enc.Enforce("test_role", "/api/v1/test", "GET")
		if err != nil {
			t.Fatalf("Enforce 失败: %v", err)
		}
		if !allowed {
			t.Error("AddPolicy 后应放行")
		}

		// LoadPolicy 重载 — 从 casbin_rule 表重新读取覆盖内存
		if err := enc.LoadPolicy(); err != nil {
			t.Fatalf("LoadPolicy 失败: %v", err)
		}

		// 验证重载后策略仍然存在（DB 中有记录，LoadPolicy 正确读取）
		allowed, err = enc.Enforce("test_role", "/api/v1/test", "GET")
		if err != nil {
			t.Fatalf("重载后 Enforce 失败: %v", err)
		}
		if !allowed {
			t.Error("LoadPolicy 重载后策略应仍然存在")
		}

		// 负向验证：重载后不同方法仍应拒绝
		allowed, err = enc.Enforce("test_role", "/api/v1/test", "POST")
		if err != nil {
			t.Fatalf("重载后 Enforce 失败: %v", err)
		}
		if allowed {
			t.Error("LoadPolicy 重载后 POST 方法应拒绝（仅有 GET 策略）")
		}
	})

	// TC-RB03：中间件集成 — EnforcerFactory 经 RBACMiddleware 执行完整权限校验
	//
	// 功能描述：三明治集成测试核心用例，上层驱动模块 setupTestContext 构造 Gin 上下文
	// 模拟 HTTP 请求，中间层 RBACMiddleware → EnforcerFactory → Casbin Enforcer（真实代码），
	// 下层 SQLite 内存数据库作为 DB 桩（替代真实 MySQL），验证完整调用链的权限判定结果。
	t.Run("TC-RB03-Middleware-With-GormAdapter", func(t *testing.T) {
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		if err != nil {
			t.Fatalf("打开 SQLite 内存数据库失败: %v", err)
		}

		ef := &EnforcerFactory{db: db}

		// 加载 R1 核心策略进行 middleware 集成测试
		enc, err := ef.GetEnforcer()
		if err != nil {
			t.Fatalf("GetEnforcer 失败: %v", err)
		}

		// 加载 R1 项目端点策略
		corePolicies := [][3]string{
			{"R1", "/api/v1/projects", "GET"},
			{"R1", "/api/v1/projects", "POST"},
			{"R1", "/api/v1/projects/*", "(GET|PUT)"},
			{"R1", "/api/v1/projects/*/approve", "PUT"},
			{"R1", "/api/v1/projects/*/suspend", "PUT"},
		}
		for _, p := range corePolicies {
			if _, err := enc.AddPolicy(p[0], p[1], p[2]); err != nil {
				t.Fatalf("AddPolicy 失败 %v: %v", p, err)
			}
		}

		// 正向：R1 GET /api/v1/projects 经 middleware 应返回 200
		c, w := setupTestContext("GET", "/api/v1/projects", nil)
		c.Set("role", "R1")
		RBACMiddleware(ef)(c)
		if w.Code != http.StatusOK {
			t.Errorf("TC-RB03 正向期望 200，实际: %d", w.Code)
		}

		// 负向：R1 DELETE /api/v1/projects 经 middleware 应返回 403
		c, w = setupTestContext("DELETE", "/api/v1/projects", nil)
		c.Set("role", "R1")
		RBACMiddleware(ef)(c)
		if w.Code != http.StatusForbidden {
			t.Errorf("TC-RB03 负向期望 403（DELETE 无策略），实际: %d", w.Code)
		}
	})
}
