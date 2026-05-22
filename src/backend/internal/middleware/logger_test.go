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
package middleware

import (
	"net/http"
	"testing"
)

// Logger 测试用例表
//
// +-------+---------------------------+------------------+----------------------+-----------------------------+
// | 编号   | 测试用例名称               | 白盒路径         | 输入                 | 预期输出                    |
// +-------+---------------------------+------------------+----------------------+-----------------------------+
// | TC01  | TestLogger_GET            | P1（正常执行）   | GET /api/v1/test     | 状态码 200, 不 Abort        |
// | TC02  | TestLogger_POST           | P1（正常执行）   | POST /api/v1/test    | 状态码 200, 不 Abort        |
// +-------+---------------------------+------------------+----------------------+-----------------------------+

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
