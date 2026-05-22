// 系统日志器
//
// 功能描述：提供带模块标识和请求追踪的结构化日志工具，
// 封装 slog 标准库，支持从 Gin Context 提取请求级 Logger。
// 作者：易研智云团队
// 使用场景：业务代码中获取日志器记录结构化日志
package logger

import (
	"crypto/rand"
	"encoding/base64"
	"log/slog"

	"github.com/gin-gonic/gin"
)

// Gin Context 键常量 — 供 middleware 包使用，避免魔法字符串
const (
	ContextKeyLogger    = "logger"     // 请求级 Logger 的 context key
	ContextKeyRequestID = "request_id" // 请求 ID 的 context key
)

// New 创建带模块标识的 Logger
//
// 基于全局默认 slog.Logger 添加 "module" 属性，
// 便于在日志中区分不同模块的输出。
//
// @param module string 模块名称（如 "auth"、"handler"、"service"）
// @return *slog.Logger 带模块标识的日志器
func New(module string) *slog.Logger {
	return slog.Default().With("module", module)
}

// FromContext 从 Gin Context 获取请求级 Logger
//
// 从 context 中提取 RequestID 中间件注入的请求级 Logger，
// 该 Logger 已包含 request_id、method、path 等请求上下文信息。
// 若 context 中不存在 logger 则回退到全局默认 slog.Logger。
//
// @param c *gin.Context Gin 上下文
// @return *slog.Logger 请求级或默认日志器
func FromContext(c *gin.Context) *slog.Logger {
	if logger, ok := c.Get(ContextKeyLogger); ok {
		if l, ok := logger.(*slog.Logger); ok {
			return l
		}
	}
	return slog.Default()
}

// NewRequestID 生成 20 字符唯一请求 ID
//
// 使用 crypto/rand 生成 15 字节随机数据，
// 经 base64.RawURLEncoding 编码得到 20 字符的 URL 安全字符串。
// 每次调用生成全局唯一的请求标识符。
//
// @return string 20 字符的唯一请求 ID
func NewRequestID() string {
	b := make([]byte, 15)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
