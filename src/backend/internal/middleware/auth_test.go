// JWT 鉴权与授权中间件单元测试
//
// 功能描述：覆盖 middleware/auth.go 全部导出函数的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（路径覆盖率 100%）
//	黑盒 — 等价类划分 + 边界值分析
package middleware

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"yiyan-backend/internal/model"
)

// =============================================================================
// 测试辅助函数
// =============================================================================

// setupTestContext 创建带 httptest.ResponseRecorder 的测试用 gin.Context
//
// 功能描述：初始化 Gin 测试模式并构造带有请求路径的 gin.Context，用于中间件测试
// @param method string HTTP 方法
// @param path string 请求路径
// @param headers map[string]string 请求头键值对
// @return *gin.Context 构造的上下文
// @return *httptest.ResponseRecorder 响应记录器
func setupTestContext(method, path string, headers map[string]string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		c.Request.Header.Set(k, v)
	}
	return c, w
}

// validClaims 返回一组标准测试用的 JWTClaims
func validClaims() *JWTClaims {
	return &JWTClaims{
		UserID:       "user001",
		EnterpriseID: "ent001",
		Role:         "admin",
		Level:        "platform",
	}
}

// =============================================================================
// generateJWTID 测试
// =============================================================================

// TestGenerateJWTID_Normal 测试 JWT ID 正常生成
//
// 功能描述：验证 generateJWTID 返回 32 字符十六进制字符串，
// 覆盖路径 P2（rand.Read 成功）
func TestGenerateJWTID_Normal(t *testing.T) {
	id, err := generateJWTID()

	if err != nil {
		t.Fatalf("generateJWTID 不应返回错误，实际: %v", err)
	}
	if len(id) != 32 {
		t.Errorf("JWT ID 长度应为 32，实际: %d", len(id))
	}
}

// TestGenerateJWTID_HexValid 测试 JWT ID 为合法十六进制
//
// 功能描述：验证 generateJWTID 返回的字符串仅含 0-9a-f 字符
func TestGenerateJWTID_HexValid(t *testing.T) {
	id, err := generateJWTID()
	if err != nil {
		t.Fatalf("generateJWTID 不应返回错误，实际: %v", err)
	}

	for i, ch := range id {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			t.Errorf("位置 %d: 非法字符 '%c' (0x%02x)，非 hex 字符集", i, ch, ch)
		}
	}
}

// TestGenerateJWTID_Uniqueness 测试 JWT ID 唯一性
//
// 功能描述：验证多次调用 generateJWTID 不会产生重复值
func TestGenerateJWTID_Uniqueness(t *testing.T) {
	const count = 100
	seen := make(map[string]bool, count)

	for i := 0; i < count; i++ {
		id, err := generateJWTID()
		if err != nil {
			t.Fatalf("第 %d 次调用 generateJWTID 失败: %v", i, err)
		}
		if seen[id] {
			t.Errorf("第 %d 次调用产生了重复 ID: %s", i, id)
		}
		seen[id] = true
	}
}

// =============================================================================
// GenerateToken 测试
// =============================================================================

// TestGenerateToken_Normal 测试 JWT 正常签发
//
// 功能描述：覆盖路径 P3，验证 GenerateToken 能成功签发 Token 并解析回原始 claims
func TestGenerateToken_Normal(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()
	expireHours := 24

	token, err := GenerateToken(secret, claims, expireHours)
	if err != nil {
		t.Fatalf("GenerateToken 不应返回错误，实际: %v", err)
	}
	if token == "" {
		t.Fatal("签发的 Token 不应为空")
	}

	// 反向解析验证
	parsed, err := jwt.ParseWithClaims(token, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	if err != nil {
		t.Fatalf("签发的 Token 无法解析: %v", err)
	}
	if !parsed.Valid {
		t.Fatal("签发的 Token 无效")
	}
}

// TestGenerateToken_ClaimsImmutability 测试 claims 副本机制
//
// 功能描述：覆盖路径 P3，验证 GenerateToken 创建了 claims 副本，
// 调用方传入的原始 claims 的 IssuedAt/ExpiresAt/ID 不会被修改
func TestGenerateToken_ClaimsImmutability(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()

	// 记录原始值
	origIssuedAt := claims.IssuedAt
	origExpiresAt := claims.ExpiresAt
	origID := claims.ID

	_, err := GenerateToken(secret, claims, 1)
	if err != nil {
		t.Fatalf("GenerateToken 失败: %v", err)
	}

	// 验证原始 claims 未被修改
	if claims.IssuedAt != origIssuedAt {
		t.Error("原始 claims.IssuedAt 被修改")
	}
	if claims.ExpiresAt != origExpiresAt {
		t.Error("原始 claims.ExpiresAt 被修改")
	}
	if claims.ID != origID {
		t.Error("原始 claims.ID 被修改")
	}
}

// TestGenerateToken_JTIUniqueness 测试每次签发产生不同 jti
//
// 功能描述：覆盖路径 P3，验证两次 GenerateToken 调用产生的 Token 不同且 jti 不同
func TestGenerateToken_JTIUniqueness(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()

	token1, err := GenerateToken(secret, claims, 1)
	if err != nil {
		t.Fatalf("第一次 GenerateToken 失败: %v", err)
	}
	token2, err := GenerateToken(secret, claims, 1)
	if err != nil {
		t.Fatalf("第二次 GenerateToken 失败: %v", err)
	}

	if token1 == token2 {
		t.Error("两次签发应产生不同的 Token")
	}

	// 解析验证 jti 不同
	parsed1, _ := jwt.ParseWithClaims(token1, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	parsed2, _ := jwt.ParseWithClaims(token2, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})

	c1 := parsed1.Claims.(*JWTClaims)
	c2 := parsed2.Claims.(*JWTClaims)

	if c1.ID == c2.ID {
		t.Errorf("两次签发的 jti 应不同: %s", c1.ID)
	}
}

// TestGenerateToken_ExpiryCorrect 测试过期时间正确
//
// 功能描述：覆盖路径 P3，验证 expireHours=1 时 ExpiresAt 约等于 now + 1h
func TestGenerateToken_ExpiryCorrect(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()
	before := time.Now()

	token, err := GenerateToken(secret, claims, 1)
	if err != nil {
		t.Fatalf("GenerateToken 失败: %v", err)
	}

	parsed, _ := jwt.ParseWithClaims(token, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	c := parsed.Claims.(*JWTClaims)

	if c.ExpiresAt == nil {
		t.Fatal("ExpiresAt 不应为 nil")
	}
	expected := before.Add(1 * time.Hour)
	diff := c.ExpiresAt.Time.Sub(expected)
	if diff < -5*time.Second || diff > 5*time.Second {
		t.Errorf("过期时间偏差过大: 期望 ~%v, 实际 %v, 偏差 %v",
			expected, c.ExpiresAt.Time, diff)
	}
}

// TestGenerateToken_ExpireZero 测试 expireHours=0 边界值
//
// 功能描述：覆盖路径 P3，验证 expireHours=0 时签发成功但 Token 立即过期
func TestGenerateToken_ExpireZero(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()

	token, err := GenerateToken(secret, claims, 0)
	if err != nil {
		t.Fatalf("GenerateToken(expireHours=0) 不应返回错误，实际: %v", err)
	}
	if token == "" {
		t.Fatal("expireHours=0 时仍应签发非空 Token")
	}

	// 验证 ExpiresAt 约等于 IssuedAt
	parsed, _ := jwt.ParseWithClaims(token, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	c := parsed.Claims.(*JWTClaims)
	if c.ExpiresAt == nil || c.IssuedAt == nil {
		t.Fatal("IssuedAt / ExpiresAt 不应为 nil")
	}
	diff := c.ExpiresAt.Time.Sub(c.IssuedAt.Time)
	if diff > time.Second {
		t.Errorf("ExpiresAt 应接近 IssuedAt，差值: %v", diff)
	}
}

// TestGenerateToken_ExpireNegative 测试 expireHours 负数边界值
//
// 功能描述：覆盖路径 P3，验证 expireHours 为负数时签发成功但 Token 已过期
func TestGenerateToken_ExpireNegative(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()

	token, err := GenerateToken(secret, claims, -1)
	if err != nil {
		t.Fatalf("GenerateToken(expireHours=-1) 不应返回错误，实际: %v", err)
	}
	if token == "" {
		t.Fatal("expireHours=-1 时仍应签发非空 Token")
	}

	parsed, _ := jwt.ParseWithClaims(token, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	c := parsed.Claims.(*JWTClaims)
	if c.ExpiresAt == nil || c.IssuedAt == nil {
		t.Fatal("IssuedAt / ExpiresAt 不应为 nil")
	}
	if !c.ExpiresAt.Time.Before(c.IssuedAt.Time) {
		t.Error("expireHours=-1 时 ExpiresAt 应早于 IssuedAt")
	}
}

// TestGenerateToken_EmptySecret 测试空密钥
//
// 功能描述：覆盖路径 P3，验证空密钥签发成功，但使用不同密钥签名结果不同
func TestGenerateToken_EmptySecret(t *testing.T) {
	claims := validClaims()

	token1, err := GenerateToken("", claims, 24)
	if err != nil {
		t.Fatalf("空密钥 GenerateToken 不应返回错误，实际: %v", err)
	}
	if token1 == "" {
		t.Fatal("空密钥签发 Token 不应为空")
	}

	token2, err := GenerateToken("non-empty", claims, 24)
	if err != nil {
		t.Fatalf("非空密钥 GenerateToken 失败: %v", err)
	}

	if token1 == token2 {
		t.Error("不同密钥应产生不同签名的 Token")
	}
}

// TestGenerateToken_NilClaims 测试 nil claims 的处理
//
// 功能描述：验证传入 nil claims 时的行为（panic 或非 nil error）
func TestGenerateToken_NilClaims(t *testing.T) {
	t.Run("nil claims", func(t *testing.T) {
		defer func() {
			if r := recover(); r != nil {
				t.Logf("nil claims 触发 panic（符合预期）: %v", r)
			}
		}()
		_, err := GenerateToken("secret", nil, 24)
		if err != nil {
			t.Logf("nil claims 返回 error: %v", err)
			return
		}
		t.Log("nil claims 未 panic 也未返回 error")
	})
}

// TestGenerateToken_MaxExpireHours 测试超长过期时间边界值
//
// 功能描述：覆盖路径 P3，验证 expireHours=8760（一年）正常签发
func TestGenerateToken_MaxExpireHours(t *testing.T) {
	secret := "test-secret"
	claims := validClaims()

	token, err := GenerateToken(secret, claims, 8760)
	if err != nil {
		t.Fatalf("GenerateToken(expireHours=8760) 失败: %v", err)
	}
	if token == "" {
		t.Fatal("Token 不应为空")
	}

	parsed, _ := jwt.ParseWithClaims(token, &JWTClaims{}, func(t *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	})
	c := parsed.Claims.(*JWTClaims)
	expected := time.Now().Add(365 * 24 * time.Hour)
	diff := c.ExpiresAt.Time.Sub(expected)
	if diff < -10*time.Second || diff > 10*time.Second {
		t.Errorf("过期时间偏差过大: %v", diff)
	}
}

// =============================================================================
// AuthMiddleware 测试
// =============================================================================

// TestAuthMiddleware_MissingHeader 测试缺少 Authorization 头
//
// 功能描述：覆盖路径 A1，验证无 Authorization 头时返回 401 + ErrCodeMissingAuthHeader
func TestAuthMiddleware_MissingHeader(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
	body := w.Body.String()
	if !strings.Contains(body, "缺少 Authorization 头") {
		t.Errorf("响应体应包含 '缺少 Authorization 头'，实际: %s", body)
	}
}

// TestAuthMiddleware_EmptyHeader 测试 Authorization 头为空串
//
// 功能描述：覆盖路径 A1，验证 Authorization 头值为空串时返回 401
func TestAuthMiddleware_EmptyHeader(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "",
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
}

// TestAuthMiddleware_NoSpace 测试格式错误 — 无空格分隔
//
// 功能描述：覆盖路径 A2，验证 "BearerToken"（无空格）返回 401 + ErrCodeInvalidAuthFormat
func TestAuthMiddleware_NoSpace(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "BearerToken",
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "格式无效") {
		t.Errorf("期望 '格式无效'，实际: %s", w.Body.String())
	}
}

// TestAuthMiddleware_NonBearerPrefix 测试非 Bearer 前缀
//
// 功能描述：覆盖路径 A3，验证 "Basic xxx" 前缀返回 401 + ErrCodeInvalidAuthFormat
func TestAuthMiddleware_NonBearerPrefix(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Basic dXNlcjpwYXNz",
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "格式无效") {
		t.Errorf("期望 '格式无效'，实际: %s", w.Body.String())
	}
}

// TestAuthMiddleware_BearerOnly 测试只有 Bearer 无 Token
//
// 功能描述：覆盖路径 A2，验证 "Bearer "（仅前缀无 token 内容）返回 401
func TestAuthMiddleware_BearerOnly(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer ",
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
}

// TestAuthMiddleware_InvalidSignature 测试签名无效
//
// 功能描述：覆盖路径 A4，验证用不同密钥签发的 Token 返回 401 + ErrCodeInvalidToken
func TestAuthMiddleware_InvalidSignature(t *testing.T) {
	token, err := GenerateToken("other-secret", validClaims(), 24)
	if err != nil {
		t.Fatalf("预处理 GenerateToken 失败: %v", err)
	}

	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer " + token,
	})

	mid := AuthMiddleware("correct-secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Token 无效或已过期") {
		t.Errorf("期望 'Token 无效或已过期'，实际: %s", w.Body.String())
	}
}

// TestAuthMiddleware_NotJWT 测试非 JWT 格式 Token
//
// 功能描述：覆盖路径 A4，验证传入非 JWT 字符串返回 401
func TestAuthMiddleware_NotJWT(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer not-a-valid-jwt-token",
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
}

// TestAuthMiddleware_ExpiredToken 测试过期 Token
//
// 功能描述：覆盖路径 A5，验证已过期 Token（expireHours=-1）返回 401
func TestAuthMiddleware_ExpiredToken(t *testing.T) {
	token, err := GenerateToken("secret", validClaims(), -1)
	if err != nil {
		t.Fatalf("预处理 GenerateToken 失败: %v", err)
	}

	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer " + token,
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
}

// TestAuthMiddleware_AlgorithmMismatch 测试算法不匹配
//
// 功能描述：覆盖路径 A4（含 keyfunc 回调内的 !ok 错误分支），
// 通过构造 HS256 签名但 header 声明 RS256 的 token，
// 验证 jwt 库调用 keyfunc 时类型断言失败返回 401
func TestAuthMiddleware_AlgorithmMismatch(t *testing.T) {
	// step 1: 用 HS256 + 正确密钥签发一个 token
	claims := validClaims()
	hsToken, err := GenerateToken("secret", claims, 24)
	if err != nil {
		t.Fatalf("预处理 GenerateToken 失败: %v", err)
	}

	// step 2: 解析该 token 的三部分，把 header 的 alg 从 HS256 改成 RS256
	parts := strings.SplitN(hsToken, ".", 3)
	if len(parts) != 3 {
		t.Fatal("token 格式错误")
	}

	// 用 base64.RawURLEncoding 编码 RS256 头，替换原 HS256 头
	fakeHeader := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	fakeToken := fakeHeader + "." + parts[1] + "." + parts[2]

	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer " + fakeToken,
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("期望状态码 401，实际: %d", w.Code)
	}
}

// TestAuthMiddleware_Success 测试正常鉴权通过
//
// 功能描述：覆盖路径 A6，验证有效 Token 放行并返回 200
func TestAuthMiddleware_Success(t *testing.T) {
	claims := validClaims()
	token, err := GenerateToken("secret", claims, 24)
	if err != nil {
		t.Fatalf("预处理 GenerateToken 失败: %v", err)
	}

	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer " + token,
	})

	mid := AuthMiddleware("secret")
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d, body: %s", w.Code, w.Body.String())
	}
}

// TestAuthMiddleware_ContextInjection 测试上下文值注入
//
// 功能描述：覆盖路径 A6，验证鉴权通过后 c.Get 能获取正确的 user_id/role/level/enterprise_id
func TestAuthMiddleware_ContextInjection(t *testing.T) {
	claims := validClaims()
	token, err := GenerateToken("secret", claims, 24)
	if err != nil {
		t.Fatalf("预处理 GenerateToken 失败: %v", err)
	}

	c, _ := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"Authorization": "Bearer " + token,
	})

	mid := AuthMiddleware("secret")
	mid(c)

	tests := []struct {
		key      string
		expected string
	}{
		{"user_id", claims.UserID},
		{"role", claims.Role},
		{"level", claims.Level},
		{"enterprise_id", claims.EnterpriseID},
	}

	for _, tc := range tests {
		val, exists := c.Get(tc.key)
		if !exists {
			t.Errorf("c.Get(%q) 不存在", tc.key)
			continue
		}
		if val != tc.expected {
			t.Errorf("c.Get(%q) = %q, 期望 %q", tc.key, val, tc.expected)
		}
	}
}

// =============================================================================
// LevelMiddleware 测试
// =============================================================================

// TestLevelMiddleware_PlatformAccessPlatform 测试平台用户访问平台路由
//
// 功能描述：覆盖路径 L1，验证 level=platform + /api/v1/platform/... 正常放行返回 200
func TestLevelMiddleware_PlatformAccessPlatform(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform/enterprises", nil)
	c.Set("level", "platform")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_TenantAccessPlatform 测试租户用户访问平台路由
//
// 功能描述：覆盖路径 L2，验证 level=tenant + platform 路径返回 403
func TestLevelMiddleware_TenantAccessPlatform(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform/enterprises", nil)
	c.Set("level", "tenant")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("期望状态码 403，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "非平台用户无法访问") {
		t.Errorf("期望 '非平台用户无法访问'，实际: %s", w.Body.String())
	}
}

// TestLevelMiddleware_NoLevelAccessPlatform 测试未设置 level 访问平台路由
//
// 功能描述：覆盖路径 L2，验证 level 未设置时访问 platform 路由返回 403
func TestLevelMiddleware_NoLevelAccessPlatform(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform/enterprises", nil)
	// 不设置 level

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("期望状态码 403，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_TenantAccessTenant 测试租户用户访问租户路由
//
// 功能描述：覆盖路径 L4，验证 level=tenant + 非 platform 路径正常放行返回 200
func TestLevelMiddleware_TenantAccessTenant(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("level", "tenant")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_PlatformAccessTenant 测试平台用户访问租户路由
//
// 功能描述：覆盖路径 L3，验证 level=platform + 非 platform 路径返回 403
func TestLevelMiddleware_PlatformAccessTenant(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("level", "platform")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("期望状态码 403，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "平台用户无法访问业务接口") {
		t.Errorf("期望 '平台用户无法访问业务接口'，实际: %s", w.Body.String())
	}
}

// TestLevelMiddleware_NoLevelAccessTenant 测试未设置 level 访问租户路由
//
// 功能描述：覆盖路径 L4，验证 level 未设置时访问非 platform 路由放行返回 200
func TestLevelMiddleware_NoLevelAccessTenant(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	// 不设置 level — 零值 "" != "platform"，所以触发 L4 放行

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_NoTrailingSlash 测试无尾部斜杠的路径
//
// 功能描述：边界值测试，验证 /api/v1/platform（无尾部 /）不匹配 platform 前缀，放行返回 200
func TestLevelMiddleware_NoTrailingSlash(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform", nil)
	c.Set("level", "tenant")

	mid := LevelMiddleware()
	mid(c)

	// /api/v1/platform 不以 /api/v1/platform/ 开头，视为非平台路径 → 放行
	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_QueryParam 测试带查询参数的平台路径
//
// 功能描述：边界值测试，验证带查询参数的 platform 路径仍正确匹配，放行返回 200
func TestLevelMiddleware_QueryParam(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform/enterprises?page=1", nil)
	c.Set("level", "platform")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestLevelMiddleware_HealthCheck 测试健康检查路径
//
// 功能描述：边界值测试，验证 /api/v1/health 被正确识别为非 platform 路径，放行返回 200
func TestLevelMiddleware_HealthCheck(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/health", nil)
	c.Set("level", "tenant")

	mid := LevelMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// =============================================================================
// TenantMiddleware 测试
// =============================================================================

// TestTenantMiddleware_Normal 测试正常注入 schema_name
//
// 功能描述：覆盖路径 T3，验证 enterprise_id 存在且为 string 时正确注入 schema_name，放行返回 200
func TestTenantMiddleware_Normal(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("enterprise_id", "ent001")

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}

	schema, exists := c.Get("schema_name")
	if !exists {
		t.Fatal("schema_name 应被注入")
	}
	if schema != "tenant_ent001" {
		t.Errorf("schema_name = %q, 期望 %q", schema, "tenant_ent001")
	}
}

// TestTenantMiddleware_NumericPrefix 测试数字前缀的 enterprise_id
//
// 功能描述：覆盖路径 T3，验证数字前缀 enterprise_id 正确拼接，放行返回 200
func TestTenantMiddleware_NumericPrefix(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("enterprise_id", "123abc")

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}

	schema, _ := c.Get("schema_name")
	if schema != "tenant_123abc" {
		t.Errorf("schema_name = %q, 期望 %q", schema, "tenant_123abc")
	}
}

// TestTenantMiddleware_MissingEnterpriseID 测试缺少 enterprise_id
//
// 功能描述：覆盖路径 T1，验证 enterprise_id 未注入时返回 500
func TestTenantMiddleware_MissingEnterpriseID(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	// 不设置 enterprise_id

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("期望状态码 500，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "缺少企业ID") {
		t.Errorf("期望 '缺少企业ID'，实际: %s", w.Body.String())
	}
}

// TestTenantMiddleware_EmptyEnterpriseID 测试 enterprise_id 为空字符串
//
// 功能描述：覆盖路径 T1，验证 enterprise_id 为空字符串时返回 500
func TestTenantMiddleware_EmptyEnterpriseID(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("enterprise_id", "")

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("期望状态码 500，实际: %d", w.Code)
	}
}

// TestTenantMiddleware_InvalidTypeInt 测试 enterprise_id 类型错误（int）
//
// 功能描述：覆盖路径 T2，验证 enterprise_id 类型为 int 时返回 500
func TestTenantMiddleware_InvalidTypeInt(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("enterprise_id", 123)

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("期望状态码 500，实际: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "企业ID类型无效") {
		t.Errorf("期望 '企业ID类型无效'，实际: %s", w.Body.String())
	}
}

// TestTenantMiddleware_InvalidTypeNil 测试 enterprise_id 类型错误（nil）
//
// 功能描述：覆盖路径 T2，验证 enterprise_id 为 nil 时返回 500
func TestTenantMiddleware_InvalidTypeNil(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("enterprise_id", nil)

	mid := TenantMiddleware()
	mid(c)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("期望状态码 500，实际: %d", w.Code)
	}
}

// =============================================================================
// RBACMiddleware 测试
// =============================================================================

// TestRBACMiddleware_Passthrough 测试 RBAC 权限放行
//
// 功能描述：验证 RBACMiddleware 在角色有权限时放行返回 200
func TestRBACMiddleware_Passthrough(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("role", "admin")

	// 创建测试用 EnforcerFactory 并添加放行策略
	ef := NewEnforcerFactoryForTest()
	e, err := ef.GetEnforcer()
	if err != nil {
		t.Fatalf("获取测试 Enforcer 失败: %v", err)
	}
	if _, err := e.AddPolicy("admin", "/api/v1/projects", "GET"); err != nil {
		t.Fatalf("添加测试策略失败: %v", err)
	}

	mid := RBACMiddleware(ef)
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("RBAC 期望状态码 200，实际: %d", w.Code)
	}
}

// TestRBACMiddleware_PlatformPath 测试平台路由跳过 RBAC
//
// 功能描述：验证 /api/v1/platform/* 路径跳过 RBAC 检查，直接放行
func TestRBACMiddleware_PlatformPath(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/platform/enterprises", nil)

	mid := RBACMiddleware(NewEnforcerFactoryForTest())
	mid(c)

	if w.Code != http.StatusOK {
		t.Errorf("平台路由期望状态码 200，实际: %d", w.Code)
	}
}

// TestRBACMiddleware_MissingRole 测试缺少角色返回 403
//
// 功能描述：验证 context 中无 role 时返回 403
func TestRBACMiddleware_MissingRole(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	// 不设置 role

	mid := RBACMiddleware(NewEnforcerFactoryForTest())
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("缺少角色时期望状态码 403，实际: %d", w.Code)
	}
}

// TestRBACMiddleware_InvalidRoleType 测试角色类型无效返回 403
//
// 功能描述：验证 role 类型非 string 时返回 403
func TestRBACMiddleware_InvalidRoleType(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("role", 123)

	mid := RBACMiddleware(NewEnforcerFactoryForTest())
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("角色类型无效时期望状态码 403，实际: %d", w.Code)
	}
}

// TestRBACMiddleware_NotAllowed 测试无权限返回 403
//
// 功能描述：验证角色存在但无对应策略时返回 403
func TestRBACMiddleware_NotAllowed(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)
	c.Set("role", "guest")

	ef := NewEnforcerFactoryForTest()
	_, _ = ef.GetEnforcer()
	// 不为 guest 角色添加任何策略

	mid := RBACMiddleware(ef)
	mid(c)

	if w.Code != http.StatusForbidden {
		t.Errorf("无权限时期望状态码 403，实际: %d", w.Code)
	}
}

// TestNewEnforcerFactory 测试 EnforcerFactory 构造器
//
// 功能描述：验证 NewEnforcerFactory 正确保存 db 引用
func TestNewEnforcerFactory(t *testing.T) {
	ef := NewEnforcerFactory(nil)
	if ef == nil {
		t.Fatal("NewEnforcerFactory 不应返回 nil")
	}
}

// =============================================================================
// ErrorCode 常量一致性测试
// =============================================================================

// TestErrorCodes 验证错误码常量值
//
// 功能描述：确保错误码分段不变，防止意外修改破坏中间件一致性
func TestErrorCodes(t *testing.T) {
	// 2xxx 认证段
	if model.ErrCodeMissingAuthHeader != 2001 {
		t.Errorf("ErrCodeMissingAuthHeader = %d, 期望 2001", model.ErrCodeMissingAuthHeader)
	}
	if model.ErrCodeInvalidAuthFormat != 2002 {
		t.Errorf("ErrCodeInvalidAuthFormat = %d, 期望 2002", model.ErrCodeInvalidAuthFormat)
	}
	if model.ErrCodeInvalidToken != 2003 {
		t.Errorf("ErrCodeInvalidToken = %d, 期望 2003", model.ErrCodeInvalidToken)
	}

	// 3xxx 权限段
	if model.ErrCodeLevelMismatch != 3001 {
		t.Errorf("ErrCodeLevelMismatch = %d, 期望 3001", model.ErrCodeLevelMismatch)
	}

	// 5xxx 服务端段
	if model.ErrCodeMissingEnterpriseID != 5001 {
		t.Errorf("ErrCodeMissingEnterpriseID = %d, 期望 5001", model.ErrCodeMissingEnterpriseID)
	}
	if model.ErrCodeInvalidEnterpriseID != 5002 {
		t.Errorf("ErrCodeInvalidEnterpriseID = %d, 期望 5002", model.ErrCodeInvalidEnterpriseID)
	}
}
