// CORS 跨域中间件单元测试
//
// 功能描述：覆盖 middleware/cors.go 中 CORS 函数的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（路径覆盖率 100%）
//	黑盒 — 等价类划分 + 边界值分析
package middleware

import (
	"net/http"
	"testing"

	"yiyan-backend/config"
)

// CORS 测试用例表
//
// +-------+------------------------------------------+------------------+-----------------------------+-------------------------------------+
// | 编号   | 测试用例名称                              | 白盒路径         | 输入                        | 预期输出                            |
// +-------+------------------------------------------+------------------+-----------------------------+-------------------------------------+
// | TC01  | TestCORS_AllowAll                         | P1 (allowAll)    | cfg=[]string{}, GET         | ACAO=*, 状态码 200                  |
// | TC02  | TestCORS_AllowAll_OPTIONS                 | P1+P4 (OPTIONS)  | cfg=[]string{}, OPTIONS     | ACAO=*, 状态码 204, 已 Abort        |
// | TC03  | TestCORS_OriginInWhitelist                | P2+P5            | cfg=["http://a.com"], GET   | ACAO="http://a.com", Credentials    |
// | TC04  | TestCORS_OriginNotInWhitelist             | P3               | cfg=["http://a.com"], GET   | 无 CORS 头, c.Next(), 不 Abort      |
// | TC05  | TestCORS_OriginInWhitelist_OPTIONS         | P2+P4            | cfg=["http://a.com"], OPT   | ACAO="http://a.com", 204, 已 Abort  |
// | TC06  | TestCORS_EmptyOrigin_NotInWhitelist        | P3               | cfg=["http://a.com"], ""    | 无 CORS 头                          |
// | TC07  | TestCORS_SingleDomain                      | P2+P5            | cfg=["http://single.com"]   | ACAO="http://single.com"            |
// | TC08  | TestCORS_MultiDomain                       | P2+P5            | cfg=["a.com","b.com"]       | ACAO="b.com"                        |
// +-------+------------------------------------------+------------------+-----------------------------+-------------------------------------+

// TestCORS_AllowAll 测试白名单为空时允许所有来源
//
// 功能描述：覆盖白盒路径 P1（allowAll=true）+ P5（非 OPTIONS 正常请求），
// 验证 AllowOrigins 为空时设置 Access-Control-Allow-Origin: *
func TestCORS_AllowAll(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{}}
	c, w := setupTestContext("GET", "/api/v1/test", map[string]string{
		"Origin": "http://example.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("ACAO 应为 *，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("GET 请求不应 Abort")
	}
	// 验证公共头被设置
	if w.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Error("Allow-Methods 头不应为空")
	}
}

// TestCORS_AllowAll_OPTIONS 测试白名单为空时的 OPTIONS 预检请求
//
// 功能描述：覆盖白盒路径 P1（allowAll=true）+ P4（OPTIONS 预检），
// 验证 OPTIONS 请求返回 204 并中止后续处理
func TestCORS_AllowAll_OPTIONS(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{}}
	c, w := setupTestContext("OPTIONS", "/api/v1/test", map[string]string{
		"Origin": "http://example.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("ACAO 应为 *，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Code != http.StatusNoContent {
		t.Errorf("OPTIONS 期望状态码 204，实际: %d", w.Code)
	}
	if !c.IsAborted() {
		t.Error("OPTIONS 请求应 Abort")
	}
}

// TestCORS_OriginInWhitelist 测试 Origin 在白名单中
//
// 功能描述：覆盖白盒路径 P2（allowAll=false, Origin 在白名单）+ P5（非 OPTIONS），
// 验证设置了具体的 Origin 和 Allow-Credentials 头
func TestCORS_OriginInWhitelist(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://trusted.com"}}
	c, w := setupTestContext("GET", "/api/v1/test", map[string]string{
		"Origin": "http://trusted.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "http://trusted.com" {
		t.Errorf("ACAO 应为 http://trusted.com，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("Allow-Credentials 应为 true，实际: %s", w.Header().Get("Access-Control-Allow-Credentials"))
	}
	if w.Code != http.StatusOK {
		t.Errorf("GET 期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("GET 请求不应 Abort")
	}
}

// TestCORS_OriginNotInWhitelist 测试 Origin 不在白名单中
//
// 功能描述：覆盖白盒路径 P3（allowAll=false, Origin 不在白名单），
// 验证不设置任何 CORS 头，直接调用 c.Next() 放行
func TestCORS_OriginNotInWhitelist(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://trusted.com"}}
	c, w := setupTestContext("GET", "/api/v1/test", map[string]string{
		"Origin": "http://evil.com",
	})

	CORS(cfg)(c)

	// P3 路径应不设置任何 CORS 头
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("不应设置 ACAO 头，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Methods") != "" {
		t.Error("不应设置 Allow-Methods 头")
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Error("不应设置 Allow-Credentials 头")
	}
	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("P3 路径不应 Abort 请求")
	}
}

// TestCORS_OriginInWhitelist_OPTIONS 测试白名单中的 Origin 发起的 OPTIONS 请求
//
// 功能描述：覆盖白盒路径 P2（Origin 在白名单）+ P4（OPTIONS 预检），
// 验证返回 204 且设置了正确的跨域头
func TestCORS_OriginInWhitelist_OPTIONS(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://trusted.com"}}
	c, w := setupTestContext("OPTIONS", "/api/v1/test", map[string]string{
		"Origin": "http://trusted.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "http://trusted.com" {
		t.Errorf("ACAO 应为 http://trusted.com，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("Allow-Credentials 应为 true，实际: %s", w.Header().Get("Access-Control-Allow-Credentials"))
	}
	if w.Code != http.StatusNoContent {
		t.Errorf("OPTIONS 期望状态码 204，实际: %d", w.Code)
	}
	if !c.IsAborted() {
		t.Error("OPTIONS 请求应 Abort")
	}
}

// TestCORS_EmptyOrigin_NotInWhitelist 测试空 Origin 头且白名单非空
//
// 功能描述：覆盖边界值（空 Origin 头），验证空 Origin 不在白名单中时走 P3 路径
func TestCORS_EmptyOrigin_NotInWhitelist(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://trusted.com"}}
	c, w := setupTestContext("GET", "/api/v1/test", nil)
	// 不设置 Origin 头，即空 Origin

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("空 Origin 不应设置 ACAO 头，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}

// TestCORS_SingleDomain 测试单域名白名单
//
// 功能描述：覆盖边界值（单域名白名单），验证单域名正确匹配
func TestCORS_SingleDomain(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://single.example.com"}}
	c, w := setupTestContext("GET", "/api/v1/test", map[string]string{
		"Origin": "http://single.example.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "http://single.example.com" {
		t.Errorf("ACAO 应为 http://single.example.com，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
}

// TestCORS_MultiDomain 测试多域名白名单
//
// 功能描述：覆盖边界值（多域名白名单），验证第二个域名能正确匹配
func TestCORS_MultiDomain(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://a.com", "http://b.com", "http://c.com"}}
	c, w := setupTestContext("GET", "/api/v1/test", map[string]string{
		"Origin": "http://b.com",
	})

	CORS(cfg)(c)

	if w.Header().Get("Access-Control-Allow-Origin") != "http://b.com" {
		t.Errorf("ACAO 应为 http://b.com，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
}

// TestCORS_NotInWhitelist_OPTIONS 测试不在白名单的 OPTIONS 请求
//
// 功能描述：覆盖路径 P3（Origin 不在白名单）+ OPTIONS 方法，
// 验证直接放行不设置 CORS 头
func TestCORS_NotInWhitelist_OPTIONS(t *testing.T) {
	cfg := config.CORSConfig{AllowOrigins: []string{"http://trusted.com"}}
	c, w := setupTestContext("OPTIONS", "/api/v1/test", map[string]string{
		"Origin": "http://evil.com",
	})

	CORS(cfg)(c)

	// P3 路径应不设置任何 CORS 头
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("不应设置 ACAO 头，实际: %s", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if c.IsAborted() {
		t.Error("P3 路径不应 Abort 请求")
	}
	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
}
