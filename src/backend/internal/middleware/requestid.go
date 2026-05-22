// 请求追踪中间件
//
// 功能描述：为每个 HTTP 请求生成唯一 request_id，
// 设置 X-Request-ID 响应头，并将请求级 Logger 注入 Gin Context，
// 供后续中间件和业务代码使用。
// 作者：易研智云团队
// 使用场景：在 Logger 中间件之前注册，实现全链路请求追踪
package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/logger"
)

// RequestID 返回请求追踪中间件
//
// 每次请求生成唯一 request_id，设置响应头 X-Request-ID，
// 并将 request_id 和请求级 Logger 注入 context。
//
// @return gin.HandlerFunc 中间件处理器
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := logger.NewRequestID()

		// 设置响应头，便于客户端追踪请求
		c.Header("X-Request-ID", requestID)

		// 创建请求级 Logger，包含 request_id + 请求方法 + 路径
		reqLogger := slog.Default().With(
			"request_id", requestID,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
		)

		// 注入 context：request_id 供 Logger 等中间件取用
		c.Set(logger.ContextKeyRequestID, requestID)
		// 注入 context：logger 供业务代码通过 logger.FromContext(c) 获取
		c.Set(logger.ContextKeyLogger, reqLogger)

		c.Next()
	}
}
