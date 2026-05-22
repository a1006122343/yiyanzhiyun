// 请求追踪中间件单元测试
//
// 功能描述：覆盖 middleware/requestid.go 中 RequestID 函数的白盒路径测试 + 黑盒等价类/边界值测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（单路径 + 全量子验证分支）
//	黑盒 — 等价类划分 + 边界值分析（header 覆盖、HTTP 方法、不同路径）
package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"yiyan-backend/internal/logger"
)

// =============================================================================
// RequestID 中间件测试
// =============================================================================

// TestRequestID_HeaderSet TC01：正常执行设置 X-Request-ID 响应头
//
// 功能描述：覆盖路径 P1，验证中间件正常执行不 panic 不 Abort，
// 且 X-Request-ID 响应头被正确设置
func TestRequestID_HeaderSet(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)

	RequestID()(c)

	// 验证中间件未 Abort 请求
	if c.IsAborted() {
		t.Error("RequestID 中间件不应 Abort 请求")
	}

	// 验证响应头 X-Request-ID 已设置
	requestID := w.Header().Get("X-Request-ID")
	if requestID == "" {
		t.Error("X-Request-ID 响应头不应为空")
	}
}

// TestRequestID_HeaderLength TC02：X-Request-ID 长度 = 20
//
// 功能描述：覆盖路径 P1，验证生成的 request_id 始终为 20 字符
// （15 字节经 base64.RawURLEncoding 编码）
func TestRequestID_HeaderLength(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)

	RequestID()(c)

	requestID := w.Header().Get("X-Request-ID")
	const expectedLen = 20
	if len(requestID) != expectedLen {
		t.Errorf("X-Request-ID 长度应为 %d，实际: %d, 值: %s",
			expectedLen, len(requestID), requestID)
	}
}

// TestRequestID_ContextValues TC03：context 中注入 logger 和 request_id
//
// 功能描述：覆盖路径 P1，验证中间件正确向 context 注入：
// - request_id（string 类型，与响应头一致）
// - logger（*slog.Logger 类型，非 nil）
func TestRequestID_ContextValues(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/projects", nil)

	RequestID()(c)

	// 验证 request_id 已注入 context 且与响应头一致
	ctxRequestID, exists := c.Get(logger.ContextKeyRequestID)
	if !exists {
		t.Fatal("context 中应存在 request_id")
	}
	requestIDStr, ok := ctxRequestID.(string)
	if !ok {
		t.Fatalf("request_id 类型应为 string，实际: %T", ctxRequestID)
	}
	headerRequestID := w.Header().Get("X-Request-ID")
	if requestIDStr != headerRequestID {
		t.Errorf("context 中 request_id = %q，与响应头 %q 不一致", requestIDStr, headerRequestID)
	}

	// 验证 logger 已注入 context 且为非 nil 的 *slog.Logger
	ctxLogger, exists := c.Get(logger.ContextKeyLogger)
	if !exists {
		t.Fatal("context 中应存在 logger")
	}
	reqLogger, ok := ctxLogger.(*slog.Logger)
	if !ok {
		t.Fatalf("logger 类型应为 *slog.Logger，实际: %T", ctxLogger)
	}
	if reqLogger == nil {
		t.Fatal("context 中的 logger 不应为 nil")
	}
}

// TestRequestID_LoggerAttributes TC04：logger 包含 request_id/method/path 属性
//
// 功能描述：覆盖路径 P1，验证中间件创建的 logger 通过 With 方法正确设置了
// request_id、method、path 三个属性。通过捕获 slog 输出来验证。
func TestRequestID_LoggerAttributes(t *testing.T) {
	// 替换 slog.Default() 以捕获日志输出
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(h))
	defer slog.SetDefault(origLogger)

	c, _ := setupTestContext("GET", "/api/v1/projects", nil)
	RequestID()(c)

	// 从 context 取出 logger 并输出一条日志，验证属性被正确携带
	l, exists := c.Get(logger.ContextKeyLogger)
	if !exists {
		t.Fatal("context 中应存在 logger")
	}
	reqLogger := l.(*slog.Logger)
	reqLogger.Info("test log message")

	output := buf.String()

	// 验证 request_id 属性
	if !strings.Contains(output, "request_id=") {
		t.Error("logger 输出应包含 request_id 属性")
	}

	// 验证 method 属性
	if !strings.Contains(output, "method=GET") {
		t.Error("logger 输出应包含 method=GET")
	}

	// 验证 path 属性
	if !strings.Contains(output, "path=/api/v1/projects") {
		t.Errorf("logger 输出应包含 path=/api/v1/projects，实际: %s", output)
	}

	// 验证日志消息正确输出
	if !strings.Contains(output, "test log message") {
		t.Error("logger 输出应包含日志消息 'test log message'")
	}
}

// TestRequestID_PostMethod TC05：POST 方法的 method 属性正确
//
// 功能描述：黑盒测试，验证 POST 请求时 logger 的 method 属性为 POST
func TestRequestID_PostMethod(t *testing.T) {
	var buf bytes.Buffer
	h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(h))
	defer slog.SetDefault(origLogger)

	c, _ := setupTestContext("POST", "/api/v1/upload", nil)
	RequestID()(c)

	l, _ := c.Get(logger.ContextKeyLogger)
	reqLogger := l.(*slog.Logger)
	reqLogger.Info("post test")

	output := buf.String()
	if !strings.Contains(output, "method=POST") {
		t.Errorf("POST 请求的 logger 应包含 method=POST，实际: %s", output)
	}
	if !strings.Contains(output, "path=/api/v1/upload") {
		t.Errorf("POST 请求的 logger 应包含 path=/api/v1/upload，实际: %s", output)
	}
}

// TestRequestID_DifferentPath TC06：不同路径的 path 属性正确
//
// 功能描述：黑盒测试，验证不同 HTTP 路径在 logger 中正确反映
func TestRequestID_DifferentPath(t *testing.T) {
	type testCase struct {
		method string
		path   string
	}

	cases := []testCase{
		{"GET", "/api/v1/projects"},
		{"PUT", "/api/v1/projects/123"},
		{"DELETE", "/api/v1/timesheet/456"},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			var buf bytes.Buffer
			h := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
			origLogger := slog.Default()
			slog.SetDefault(slog.New(h))
			defer slog.SetDefault(origLogger)

			c, _ := setupTestContext(tc.method, tc.path, nil)
			RequestID()(c)

			l, _ := c.Get(logger.ContextKeyLogger)
			reqLogger := l.(*slog.Logger)
			reqLogger.Info("multi path test")

			output := buf.String()
			if !strings.Contains(output, "method="+tc.method) {
				t.Errorf("logger 输出应包含 method=%s", tc.method)
			}
			if !strings.Contains(output, "path="+tc.path) {
				t.Errorf("logger 输出应包含 path=%s", tc.path)
			}
		})
	}
}

// TestRequestID_OverwritesExisting TC07：覆盖客户端提供的 X-Request-ID
//
// 功能描述：边界值测试，验证请求头中已有客户端提供的 X-Request-ID 时，
// 中间件生成的 ID 会覆盖客户端值（服务器 ID 优先），防止客户端伪造
func TestRequestID_OverwritesExisting(t *testing.T) {
	clientSuppliedID := "client-custom-id-001"
	c, w := setupTestContext("GET", "/api/v1/projects", map[string]string{
		"X-Request-ID": clientSuppliedID,
	})

	RequestID()(c)

	responseID := w.Header().Get("X-Request-ID")

	// 验证响应头中的 ID 不是客户端提供的值
	if responseID == clientSuppliedID {
		t.Error("服务器应使用自己生成的 request_id，不应保留客户端提供的值")
	}

	// 验证响应头中的 ID 非空且长度正确
	if responseID == "" {
		t.Error("X-Request-ID 响应头不应为空")
	}
	if len(responseID) != 20 {
		t.Errorf("服务器生成的 request_id 长度应为 20，实际: %d", len(responseID))
	}

	// 验证 context 中的 request_id 与响应头一致（都是服务器生成的）
	ctxID, _ := c.Get(logger.ContextKeyRequestID)
	if ctxID != responseID {
		t.Errorf("context 中 request_id = %q，与响应头 %q 不一致", ctxID, responseID)
	}
}

// TestRequestID_StatusCodeOK TC08：中间件不修改响应状态码
//
// 功能描述：黑盒验证，确认 RequestID 中间件调用 c.Next() 后不修改默认 200 状态码
func TestRequestID_StatusCodeOK(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/health", nil)

	RequestID()(c)

	if w.Code != http.StatusOK {
		t.Errorf("RequestID 不应修改状态码，期望 200，实际: %d", w.Code)
	}
}
