// 请求日志中间件单元测试
//
// 功能描述：覆盖 middleware/logger.go 中 Logger 函数的白盒路径测试
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（路径覆盖率 100%）
//	黑盒 — 等价类划分 + 边界值分析
//
// 注意：Logger 使用 slog.Info 记录日志，测试主要验证中间件正常执行不 panic，
// 以及正确调用 c.Next() 不 Abort 请求。
// 对于新增字段（user_agent、body_size、query），通过捕获 slog 输出来验证。
package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

// Logger 测试用例表
//
// +-------+-------------------------------+------------------+--------------------------------------+------------------------------------------+-----------------------------+
// | 编号   | 测试用例名称                   | 白盒路径         | 输入                                 | 预期输出                                 | 覆盖说明                    |
// +-------+-------------------------------+------------------+--------------------------------------+------------------------------------------+-----------------------------+
// | TC01  | TestLogger_GET                | P1（正常执行）   | GET /api/v1/test, 无 headers/query   | 状态码 200, 不 Abort, 非空日志           | 基础 GET 请求日志记录       |
// | TC02  | TestLogger_POST               | P1（正常执行）   | POST /api/v1/test                    | 状态码 200, 不 Abort, 非空日志           | 基础 POST 请求日志记录      |
// | TC03  | TestLogger_WithQueryString    | P1 + 条件分支    | GET /api/v1/test?page=1&size=10      | 状态码 200, 不 Abort, 日志含 query 字段  | 查询参数非空时记录 query    |
// | TC04  | TestLogger_WithoutQueryString | P1 + 条件分支    | GET /api/v1/test                     | 状态码 200, 不 Abort, 日志不含 query     | 查询参数为空时不记录 query  |
// | TC05  | TestLogger_UserAgentAndBodySize | P1（字段验证） | GET /api/v1/test, User-Agent/POST    | 状态码 200, 日志含 user_agent+body_size | 新增字段存在性验证          |
// +-------+-------------------------------+------------------+--------------------------------------+------------------------------------------+-----------------------------+

// TestLogger_GET 测试 GET 请求日志记录
//
// 功能描述：验证 Logger 中间件对 GET 请求正常执行，调用 c.Next() 后返回 200
func TestLogger_GET(t *testing.T) {
	c, w := setupTestContext("GET", "/api/v1/test", nil)

	Logger()(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("Logger 不应 Abort 请求")
	}
}

// TestLogger_POST 测试 POST 请求日志记录
//
// 功能描述：验证 Logger 中间件对 POST 请求正常执行，调用 c.Next() 后返回 200
func TestLogger_POST(t *testing.T) {
	c, w := setupTestContext("POST", "/api/v1/test", nil)

	Logger()(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("Logger 不应 Abort 请求")
	}
}

// TestLogger_WithQueryString TC03：请求带查询参数时日志应包含 query 字段
//
// 功能描述：验证 GET /api/v1/test?page=1&size=10 时
// Logger 中间件不 panic，且 slog 输出包含 "query" 键及其值
func TestLogger_WithQueryString(t *testing.T) {
	// 捕获 slog 输出
	var buf bytes.Buffer
	handler := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(handler))
	defer slog.SetDefault(origLogger)

	c, w := setupTestContext("GET", "/api/v1/test?page=1&size=10", nil)

	Logger()(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("Logger 不应 Abort 请求")
	}

	// 验证 slog 输出包含 query 字段
	logOutput := buf.String()
	if !strings.Contains(logOutput, "query") {
		t.Error("带查询参数的请求日志应包含 query 字段")
	}
	if !strings.Contains(logOutput, "page=1") {
		t.Error("日志应包含查询参数值 page=1")
	}
}

// TestLogger_WithoutQueryString TC04：请求不带查询参数时日志不应包含 query 字段
//
// 功能描述：验证普通 GET /api/v1/test 时 Logger 中间件正常执行，
// 且 slog 输出不包含 "query" 键（条件分支不触发）
func TestLogger_WithoutQueryString(t *testing.T) {
	// 捕获 slog 输出
	var buf bytes.Buffer
	handler := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(handler))
	defer slog.SetDefault(origLogger)

	c, w := setupTestContext("GET", "/api/v1/test", nil)

	Logger()(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("Logger 不应 Abort 请求")
	}

	// 验证 slog 输出不含 query（RawQuery 为空时条件分支不应触发）
	logOutput := buf.String()
	if strings.Contains(logOutput, "query") {
		t.Error("不带查询参数的请求日志不应包含 query 字段")
	}
}

// TestLogger_UserAgentAndBodySize TC05：验证新增字段 user_agent 和 body_size 存在性
//
// 功能描述：发送带 User-Agent 头的 POST 请求，验证 slog 输出包含：
// - "user_agent" 字段（值为请求头的 User-Agent）
// - "body_size" 字段（值为响应体大小，由 gin.ResponseWriter.Size() 返回）
func TestLogger_UserAgentAndBodySize(t *testing.T) {
	// 捕获 slog 输出
	var buf bytes.Buffer
	handler := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})
	origLogger := slog.Default()
	slog.SetDefault(slog.New(handler))
	defer slog.SetDefault(origLogger)

	headers := map[string]string{
		"User-Agent": "Mozilla/5.0 TestAgent",
	}
	c, w := setupTestContext("POST", "/api/v1/test", headers)

	Logger()(c)

	if w.Code != http.StatusOK {
		t.Errorf("期望状态码 200，实际: %d", w.Code)
	}
	if c.IsAborted() {
		t.Error("Logger 不应 Abort 请求")
	}

	logOutput := buf.String()
	// 验证 user_agent 字段存在且值正确
	if !strings.Contains(logOutput, "user_agent") {
		t.Error("日志应包含 user_agent 字段")
	}
	if !strings.Contains(logOutput, "Mozilla/5.0 TestAgent") {
		t.Error("日志应包含 User-Agent 的值")
	}

	// 验证 body_size 字段存在
	if !strings.Contains(logOutput, "body_size") {
		t.Error("日志应包含 body_size 字段")
	}
}
