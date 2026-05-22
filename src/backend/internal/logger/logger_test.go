// 系统日志器单元测试
//
// 功能描述：覆盖 logger.go 全部导出函数的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（FromContext 3 条路径全覆盖）
//	黑盒 — 等价类划分 + 边界值分析（module 空串/特殊字符、request_id 长度/字符集/唯一性）
package logger

import (
	"bytes"
	"io"
	"log/slog"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// =============================================================================
// 测试辅助函数
// =============================================================================

// setupLoggerTestContext 创建用于 logger 包测试的 gin.Context
//
// 功能描述：初始化 Gin 测试模式并构造带基本请求的 gin.Context，
// 用于 FromContext 等需要 gin.Context 的测试用例
func setupLoggerTestContext() *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/test", nil)
	return c
}

// =============================================================================
// New 测试 — 单路径函数，重点验证边界值
// =============================================================================

// TestNew_Normal TC01：正常模块名
//
// 功能描述：覆盖路径 P1，验证 New 返回非 nil 的 *slog.Logger，
// 且其输出包含 "module" 属性及正确的模块名
func TestNew_Normal(t *testing.T) {
	// 使用自定义 handler 捕获 slog 输出，避免污染测试输出并验证属性
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(h))
	defer slog.SetDefault(origLogger)

	l := New("test-module")
	if l == nil {
		t.Fatal("New 不应返回 nil")
	}

	l.Info("test message")

	output := buf.String()
	if !strings.Contains(output, "module=test-module") {
		t.Errorf("日志输出应包含 module=test-module，实际: %s", output)
	}
	if !strings.Contains(output, "test message") {
		t.Errorf("日志输出应包含日志消息，实际: %s", output)
	}
}

// TestNew_EmptyModule TC02：空模块名边界值
//
// 功能描述：验证 module="" 时 New 不 panic，返回的 logger 可正常使用
func TestNew_EmptyModule(t *testing.T) {
	// 使用 io.Discard 避免测试输出污染
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(origLogger)

	l := New("")
	if l == nil {
		t.Fatal("New(\"\") 不应返回 nil")
	}

	// 验证空模块名的 logger 可以正常使用而不 panic
	l.Info("empty module test")
}

// TestNew_SpecialChars TC03：特殊字符模块名边界值
//
// 功能描述：验证包含 Unicode、空格、下划线等特殊字符的模块名不 panic，
// logger 正常返回且可使用
func TestNew_SpecialChars(t *testing.T) {
	origLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(origLogger)

	modules := []string{
		"中文模块",
		"module-with-dashes",
		"module_with_underscores",
		"module with spaces",
		"模块module混合123",
	}

	for _, m := range modules {
		t.Run(m, func(t *testing.T) {
			l := New(m)
			if l == nil {
				t.Fatalf("New(%q) 不应返回 nil", m)
			}
			// 验证使用不 panic
			l.Info("test with special chars")
		})
	}
}

// =============================================================================
// FromContext 测试 — 三条白盒路径全覆盖
// =============================================================================

// TestFromContext_HasLogger TC04：context 中有有效 logger
//
// 功能描述：覆盖路径 P1 (c.Get 成功 + 类型断言成功)，
// 验证 FromContext 返回注入的 *slog.Logger 实例（指针相等）
func TestFromContext_HasLogger(t *testing.T) {
	c := setupLoggerTestContext()

	customLogger := slog.Default().With("custom_key", "custom_value")
	c.Set(ContextKeyLogger, customLogger)

	result := FromContext(c)

	if result == nil {
		t.Fatal("FromContext 不应返回 nil")
	}
	// P1 验证：应返回注入的原始 logger 实例
	if result != customLogger {
		t.Error("FromContext 应返回注入的原始 *slog.Logger 实例")
	}
}

// TestFromContext_NoKey TC05：context 中无 logger key
//
// 功能描述：覆盖路径 P2 (c.Get 返回 false)，
// 验证未设置 logger key 时 FromContext 回退到 slog.Default()
func TestFromContext_NoKey(t *testing.T) {
	c := setupLoggerTestContext()
	// 不设置任何 ContextKeyLogger

	result := FromContext(c)

	if result == nil {
		t.Fatal("FromContext 不应返回 nil")
	}
	// P2 验证：应回退到全局默认 logger
	if result != slog.Default() {
		t.Error("context 无 logger 时 FromContext 应返回 slog.Default()")
	}
}

// TestFromContext_WrongType TC06：context 中有 key 但值类型错误
//
// 功能描述：覆盖路径 P3 (c.Get 成功但类型断言失败)，
// 验证 context 中存在非 *slog.Logger 类型的值时回退到 slog.Default()
func TestFromContext_WrongType(t *testing.T) {
	c := setupLoggerTestContext()
	// 设置一个 string 类型值（非 *slog.Logger）
	c.Set(ContextKeyLogger, "this is a string, not a logger")

	result := FromContext(c)

	if result == nil {
		t.Fatal("FromContext 不应返回 nil")
	}
	// P3 验证：类型不匹配时应回退到全局默认 logger
	if result != slog.Default() {
		t.Error("context 中 logger 类型错误时 FromContext 应返回 slog.Default()")
	}
}

// TestFromContext_NilValueInContext context 中 key 对应的值为 nil
//
// 功能描述：边界值测试，验证 c.Set(ContextKeyLogger, nil) 后，
// FromContext 正确处理：类型断言 *slog.Logger 对未类型化 nil 失败，回退到 slog.Default()
func TestFromContext_NilValueInContext(t *testing.T) {
	c := setupLoggerTestContext()
	c.Set(ContextKeyLogger, nil)

	result := FromContext(c)

	if result == nil {
		t.Fatal("FromContext 不应返回 nil")
	}
	// nil 值类型断言为 *slog.Logger 会失败 → 应回退
	if result != slog.Default() {
		t.Error("context 中 logger 值为 nil 时 FromContext 应返回 slog.Default()")
	}
}

// =============================================================================
// NewRequestID 测试 — 单路径函数，重点验证边界值
// =============================================================================

// TestNewRequestID_Length TC07：验证 request_id 长度
//
// 功能描述：15 字节经 base64.RawURLEncoding 编码后固定为 20 字符，
// 验证多次调用长度一致
func TestNewRequestID_Length(t *testing.T) {
	const expectedLen = 20
	const iterations = 10

	for i := 0; i < iterations; i++ {
		id := NewRequestID()
		if len(id) != expectedLen {
			t.Errorf("NewRequestID 长度应为 %d，第 %d 次调用实际: %d, id: %s",
				expectedLen, i+1, len(id), id)
		}
	}
}

// TestNewRequestID_ValidChars TC08：验证 request_id 仅含 base64url 字符集
//
// 功能描述：base64.RawURLEncoding 使用 A-Za-z0-9-_ 共 64 个字符，
// 验证生成的所有字符都在合法范围内
func TestNewRequestID_ValidChars(t *testing.T) {
	// base64url 字符集：A-Za-z0-9-_
	validPattern := regexp.MustCompile(`^[A-Za-z0-9\-_]+$`)
	const iterations = 50

	for i := 0; i < iterations; i++ {
		id := NewRequestID()
		if !validPattern.MatchString(id) {
			t.Errorf("第 %d 次调用生成的 request_id 包含非法字符: %s", i+1, id)
		}
	}
}

// TestNewRequestID_Uniqueness TC09：验证多次调用不重复
//
// 功能描述：15 字节随机数的碰撞概率极低（2^-120），
// 100 次调用应全部唯一
func TestNewRequestID_Uniqueness(t *testing.T) {
	const count = 100
	seen := make(map[string]bool, count)

	for i := 0; i < count; i++ {
		id := NewRequestID()
		if seen[id] {
			t.Errorf("第 %d 次调用产生了重复 request_id: %s", i+1, id)
		}
		seen[id] = true
	}
}
