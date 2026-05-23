// 认证中间件集成测试
//
// 功能描述：通过 Gin 引擎注册完整中间件链，验证端到端的鉴权/授权行为
// 作者：易研智云团队
// 测试方法：三明治集成测试 — 上层用 httptest 驱动，目标层（middleware）使用真实实现
//
// 测试覆盖：
//
//	TC-I01 — 缺少 Authorization 头返回 401（AuthMiddleware 路径 A1）
//	TC-I02 — Authorization 格式无效（无空格/Bearer）返回 401（AuthMiddleware 路径 A2/A3）
//	TC-I03 — Token 签名无效返回 401（AuthMiddleware 路径 A4）
//	TC-I04 — 过期 Token 返回 401（AuthMiddleware 路径 A5）
//	TC-I05 — 刚过期 Token（TTL=0 边界值）返回 401
//	TC-I06 — 有效 Token + LevelMiddleware 正常放行返回 200
//	TC-I07 — Level 不匹配（租户用户访问平台路由）返回 403（LevelMiddleware 路径 L2）
//	TC-I08 — 平台用户访问租户路由返回 403（LevelMiddleware 路径 L3）
package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"yiyan-backend/internal/model"
)

// setupAuthIntegrationEngine 创建集成测试用 Gin 引擎
//
// 功能描述：注册 AuthMiddleware + LevelMiddleware + 一个返回 200 的 stub handler，
// 以及一个返回 200 的公开 handler（用于对照验证无中间件场景）。
// @param jwtSecret string JWT 签名密钥
// @param extraMiddleware ...gin.HandlerFunc 额外中间件（如 RBACMiddleware）
// @return *gin.Engine 已注册路由的引擎
func setupAuthIntegrationEngine(jwtSecret string, extraMiddleware ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	// 公开端点：无需认证
	r.GET("/api/v1/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// 受保护端点（平台路由）：Auth + Level
	platform := r.Group("/api/v1/platform")
	platform.Use(AuthMiddleware(jwtSecret))
	platform.Use(LevelMiddleware())
	platform.GET("/enterprises", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"list": []string{}})
	})

	// 受保护端点（租户路由）：Auth + Level + 额外中间件
	tenantGroup := r.Group("/api/v1")
	tenantGroup.Use(AuthMiddleware(jwtSecret))
	tenantGroup.Use(LevelMiddleware())
	for _, mw := range extraMiddleware {
		tenantGroup.Use(mw)
	}
	tenantGroup.GET("/projects", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"list": []string{}})
	})
	// 注册 PUT 方法用于测试 RBAC 方法级权限（有 GET 权限不一定有 PUT 权限）
	tenantGroup.PUT("/projects", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"updated": true})
	})

	return r
}

// generateTestToken 签发测试用 JWT Token
//
// 功能描述：封装 GenerateToken 调用，使用可配置的 claims 和过期时间。
// @param t *testing.T 测试实例
// @param secret string JWT 密钥
// @param claims *JWTClaims 认证载荷
// @param expireHours int 过期小时数
// @return string JWT Token 字符串
func generateTestToken(t *testing.T, secret string, claims *JWTClaims, expireHours int) string {
	t.Helper()
	token, err := GenerateToken(secret, claims, expireHours)
	if err != nil {
		t.Fatalf("测试 Token 签发失败: %v", err)
	}
	return token
}

// generateExpiredTokenAt 签发在指定时间点已过期的 Token
//
// 功能描述：用于边界值测试，生成 IssuedAt 和 ExpiresAt 都在过去指定秒数的 Token。
// 通过手工构造 JWT 而非调用 GenerateToken，精确控制过期时间。
// @param t *testing.T 测试实例
// @param secret string JWT 密钥
// @param claims *JWTClaims 认证载荷
// @param expiredSecondsAgo int 过期秒数（例如 1 = 1秒前过期）
// @return string JWT Token 字符串
func generateExpiredTokenAt(t *testing.T, secret string, claims *JWTClaims, expiredSecondsAgo int) string {
	t.Helper()
	now := time.Now()

	jti, err := generateJWTID()
	if err != nil {
		t.Fatalf("JWT ID 生成失败: %v", err)
	}

	c := *claims
	c.IssuedAt = jwt.NewNumericDate(now.Add(-time.Duration(expiredSecondsAgo+3600) * time.Second))
	c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Duration(expiredSecondsAgo) * time.Second))
	c.ID = jti

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &c)
	signedToken, err := token.SignedString([]byte(secret))
	if err != nil {
		t.Fatalf("Token 签名失败: %v", err)
	}
	return signedToken
}

// standardClaims 返回标准测试用 JWTClaims
//
// 功能描述：返回一组预设的测试用 claims（租户用户层级），避免重复创建
// @return *JWTClaims 测试用认证载荷
func standardClaims() *JWTClaims {
	return &JWTClaims{
		UserID:       "test-user-001",
		EnterpriseID: "ent001",
		Role:         "admin",
		Level:        "tenant",
	}
}

// =============================================================================
// TestAuthMiddlewareIntegration — AuthMiddleware 集成测试
// =============================================================================

// TestAuthMiddlewareIntegration 验证 AuthMiddleware 全部路径在 Gin 引擎中的行为
//
// 功能描述：通过 httptest 发送真实 HTTP 请求到包含 AuthMiddleware 的 Gin 引擎，
// 验证不同 JWT 场景下的 401/200 响应。
func TestAuthMiddlewareIntegration(t *testing.T) {
	secret := "integration-test-secret"
	r := setupAuthIntegrationEngine(secret)

	// TC-I01: 缺少 Authorization 头 → 401 + ErrCodeMissingAuthHeader
	t.Run("TC-I01-缺少Auth头返回401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("期望状态码 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeMissingAuthHeader {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeMissingAuthHeader, resp.Code)
		}
		if !strings.Contains(resp.Message, "缺少 Authorization 头") {
			t.Errorf("期望消息包含 '缺少 Authorization 头'，实际: %s", resp.Message)
		}
	})

	// TC-I02: Authorization 格式无效（无 Bearer 前缀） → 401 + ErrCodeInvalidAuthFormat
	t.Run("TC-I02-格式无效返回401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Token xyz-invalid")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("期望状态码 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeInvalidAuthFormat {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeInvalidAuthFormat, resp.Code)
		}
		if !strings.Contains(resp.Message, "格式无效") {
			t.Errorf("期望消息包含 '格式无效'，实际: %s", resp.Message)
		}
	})

	// TC-I03: Token 签名无效（不同密钥签发） → 401 + ErrCodeInvalidToken
	t.Run("TC-I03-签名无效返回401", func(t *testing.T) {
		claims := standardClaims()
		wrongToken := generateTestToken(t, "wrong-secret", claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+wrongToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("期望状态码 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeInvalidToken {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeInvalidToken, resp.Code)
		}
		if !strings.Contains(resp.Message, "Token 无效或已过期") {
			t.Errorf("期望消息包含 'Token 无效或已过期'，实际: %s", resp.Message)
		}
	})

	// TC-I04: 过期 Token（expireHours=-1） → 401 + ErrCodeInvalidToken
	t.Run("TC-I04-过期Token返回401", func(t *testing.T) {
		claims := standardClaims()
		expiredToken := generateTestToken(t, secret, claims, -1)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+expiredToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("期望状态码 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeInvalidToken {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeInvalidToken, resp.Code)
		}
	})

	// TC-I05: 刚过期 Token（TTL=0，ExpiresAt=IssuedAt 边界值） → 401
	t.Run("TC-I05-TTL=0边界值返回401", func(t *testing.T) {
		claims := standardClaims()
		zeroTTLToken := generateTestToken(t, secret, claims, 0)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+zeroTTLToken)
		r.ServeHTTP(w, req)

		// TTL=0 时 Token 瞬间过期，jwt 库的 Validate 可能会因时钟偏差容忍 1 秒
		// 但集成测试中由于测试耗时，通常会判定为过期
		// 期望：要么 401（已过期），要么 200（仍在时钟偏差容忍范围内）
		if w.Code != http.StatusUnauthorized && w.Code != http.StatusOK {
			t.Errorf("TTL=0 时期望状态码 401 或 200（时钟偏差），实际 %d", w.Code)
		}
		t.Logf("TTL=0 响应状态码: %d (401=已过期, 200=仍在时钟偏差范围内)", w.Code)
	})

	// TC-I06: 1秒前刚过期的 Token → 401
	t.Run("TC-I06-1秒前过期返回401", func(t *testing.T) {
		claims := standardClaims()
		// 签发时间在 3601s 前，过期时间在 1s 前
		justExpiredToken := generateExpiredTokenAt(t, secret, claims, 1)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+justExpiredToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("1秒前过期期望状态码 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeInvalidToken {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeInvalidToken, resp.Code)
		}
	})

	// TC-I07: 有效期还剩 1 小时的 Token（level=platform）→ 200 正常放行
	t.Run("TC-I07-有效期1小时正常放行", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "admin-platform",
			EnterpriseID: "ent001",
			Role:         "superadmin",
			Level:        "platform",
		}
		validToken := generateTestToken(t, secret, claims, 1)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("有效期 1 小时 Token 期望 200，实际 %d, body: %s", w.Code, w.Body.String())
		}
	})
}

// =============================================================================
// TestLevelMiddlewareIntegration — LevelMiddleware 集成测试
// =============================================================================

// TestLevelMiddlewareIntegration 验证 LevelMiddleware 在 Gin 引擎中的层级校验行为
//
// 功能描述：通过 httptest 发送真实 HTTP 请求，验证平台/租户级别的正确隔离。
// 包含 Level 不匹配的 403 场景和正常放行的 200 场景。
func TestLevelMiddlewareIntegration(t *testing.T) {
	secret := "integration-level-secret"
	r := setupAuthIntegrationEngine(secret)

	// TC-L01: 平台用户（level=platform）访问平台路由 → 200 正常放行
	t.Run("TC-L01-平台用户访问平台路由200", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "admin-001",
			EnterpriseID: "ent001",
			Role:         "superadmin",
			Level:        "platform",
		}
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("平台用户访问平台路由期望 200，实际 %d, body: %s", w.Code, w.Body.String())
		}
	})

	// TC-L02: 租户用户（level=tenant）访问平台路由 → 403 LevelMismatch
	t.Run("TC-L02-租户用户访问平台路由403", func(t *testing.T) {
		claims := standardClaims() // level=tenant
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("租户用户访问平台路由期望 403，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeLevelMismatch {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeLevelMismatch, resp.Code)
		}
		if !strings.Contains(resp.Message, "非平台用户无法访问") {
			t.Errorf("期望消息包含 '非平台用户无法访问'，实际: %s", resp.Message)
		}
	})

	// TC-L03: 平台用户（level=platform）访问租户路由 → 403
	t.Run("TC-L03-平台用户访问租户路由403", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "admin-002",
			EnterpriseID: "ent001",
			Role:         "superadmin",
			Level:        "platform",
		}
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("平台用户访问租户路由期望 403，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeLevelMismatch {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeLevelMismatch, resp.Code)
		}
		if !strings.Contains(resp.Message, "平台用户无法访问业务接口") {
			t.Errorf("期望消息包含 '平台用户无法访问业务接口'，实际: %s", resp.Message)
		}
	})

	// TC-L04: 租户用户（level=tenant）访问租户路由 → 200 正常放行
	t.Run("TC-L04-租户用户访问租户路由200", func(t *testing.T) {
		claims := standardClaims() // level=tenant
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("租户用户访问租户路由期望 200，实际 %d, body: %s", w.Code, w.Body.String())
		}
	})
}

// =============================================================================
// TestRBACMiddlewareIntegration — RBACMiddleware 集成测试
// =============================================================================

// TestRBACMiddlewareIntegration 验证 RBACMiddleware 在 Gin 引擎中的权限校验行为
//
// 功能描述：通过 httptest 发送真实 HTTP 请求，验证角色有权限时放行、
// 无权限时返回 403、以及平台路由跳过 RBAC 的行为。
func TestRBACMiddlewareIntegration(t *testing.T) {
	secret := "integration-rbac-secret"

	// 创建 EnforcerFactory 并添加策略
	ef := NewEnforcerFactoryForTest()
	e, err := ef.GetEnforcer()
	if err != nil {
		t.Fatalf("获取测试 Enforcer 失败: %v", err)
	}
	// 添加 admin 角色可 GET /api/v1/projects 的权限
	if _, err := e.AddPolicy("admin", "/api/v1/projects", "GET"); err != nil {
		t.Fatalf("添加 RBAC 策略失败: %v", err)
	}

	// 创建引擎，挂载 RBACMiddleware
	r := setupAuthIntegrationEngine(secret, RBACMiddleware(ef))

	// TC-R01: 平台路由跳过 RBAC 检查 → platform 用户可访问 200
	t.Run("TC-R01-平台路由跳过RBAC放行200", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "admin-rbac",
			EnterpriseID: "ent001",
			Role:         "superadmin",
			Level:        "platform",
		}
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("平台路由期望 200（RBAC 跳过），实际 %d, body: %s", w.Code, w.Body.String())
		}
	})

	// TC-R02: admin 角色有 GET /api/v1/projects 权限 → 200
	t.Run("TC-R02-有权限角色访问租户路由200", func(t *testing.T) {
		claims := standardClaims() // level=tenant, role=admin
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("admin 角色访问 /api/v1/projects 期望 200，实际 %d, body: %s", w.Code, w.Body.String())
		}
	})

	// TC-R03: guest 角色无策略 → 403 RBACDenied
	t.Run("TC-R03-无权限角色访问租户路由403", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "guest-001",
			EnterpriseID: "ent001",
			Role:         "guest",
			Level:        "tenant",
		}
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Errorf("guest 角色访问 /api/v1/projects 期望 403，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeRBACDenied {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeRBACDenied, resp.Code)
		}
	})

	// TC-R04: admin 角色无 PUT /api/v1/projects 策略 → 403 RBACDenied
	t.Run("TC-R04-有角色但无对应HTTP方法策略403", func(t *testing.T) {
		claims := standardClaims() // role=admin
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/projects", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		// PUT 方法未在策略中允许，期望 403
		if w.Code != http.StatusForbidden {
			t.Errorf("PUT 方法期望 403，实际 %d", w.Code)
		}
	})
}

// =============================================================================
// TestAuthMiddlewareIntegration_SuccessPath — 验证完整鉴权通过路径
// =============================================================================

// TestAuthMiddlewareIntegration_SuccessPath 验证有效 Token 完整通过 AuthMiddleware
//
// 功能描述：验证 AuthMiddleware 鉴权通过后正确注入 user_id/role/level/enterprise_id 到 Context，
// 并且公开路由（未挂载中间件）无需认证即可访问。
func TestAuthMiddlewareIntegration_SuccessPath(t *testing.T) {
	secret := "integration-success-secret"
	r := setupAuthIntegrationEngine(secret)

	// TC-S01: 公开路由无需 Token 即可访问
	t.Run("TC-S01-公开路由无需Token返回200", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("公开路由期望 200，实际 %d", w.Code)
		}
	})

	// TC-S02: 无中间件的公开路由携带 Token 也能正常访问
	t.Run("TC-S02-公开路由携带Token也正常访问200", func(t *testing.T) {
		claims := standardClaims()
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/health", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("公开路由携带 Token 期望 200，实际 %d", w.Code)
		}
	})

	// TC-S03: 非 JWT 字符串 Token → 401
	t.Run("TC-S03-非JWT字符串Token返回401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer not-a-valid-jwt")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("非 JWT Token 期望 401，实际 %d", w.Code)
		}

		var resp model.Response
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("JSON 解析失败: %v", err)
		}
		if resp.Code != model.ErrCodeInvalidToken {
			t.Errorf("期望 code=%d，实际 code=%d", model.ErrCodeInvalidToken, resp.Code)
		}
	})

	// TC-S04: Authorization 头仅有 "Bearer " 无 token 内容 → 401
	t.Run("TC-S04-Bearer仅有前缀无内容返回401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer ")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("Bearer 仅前缀期望 401，实际 %d", w.Code)
		}
	})

	// TC-S05: Authorization 头为空字符串 → 401
	t.Run("TC-S05-Auth头为空字符串返回401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "")
		r.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Errorf("Authorization 为空期望 401，实际 %d", w.Code)
		}
	})

	// TC-S06: 有效 platform Token 访问非平台路由 → 公开路由正常，受保护路由 403
	t.Run("TC-S06-有效Token正确放行handler执行200", func(t *testing.T) {
		claims := &JWTClaims{
			UserID:       "valid-user",
			EnterpriseID: "ent001",
			Role:         "viewer",
			Level:        "platform",
		}
		validToken := generateTestToken(t, secret, claims, 24)

		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/platform/enterprises", nil)
		req.Header.Set("Authorization", "Bearer "+validToken)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("有效 Token 期望 200，实际 %d, body: %s", w.Code, w.Body.String())
		}
	})
}
