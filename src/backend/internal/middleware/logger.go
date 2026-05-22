// 请求日志中间件
//
// 功能描述：记录每个 HTTP 请求的方法、路径、状态码、耗时、客户端IP、UserAgent、响应体大小、查询参数
// 作者：易研智云团队
// 使用场景：全局注册，记录所有 API 请求
package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/logger"
)

// Logger 返回请求日志中间件
//
// @return gin.HandlerFunc 中间件处理器
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		// 预分配足够容量：7 基础字段 + request_id + query = 最多 9 对 = 18 元素
		args := make([]any, 0, 18)
		args = append(args,
			"method", method,
			"path", path,
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"client_ip", c.ClientIP(),
			"user_agent", c.Request.UserAgent(),
			"body_size", c.Writer.Size(),
		)
		// 从 context 获取 RequestID 中间件注入的 request_id
		if rid, exists := c.Get(logger.ContextKeyRequestID); exists {
			args = append(args, "request_id", rid)
		}
		if c.Request.URL.RawQuery != "" {
			args = append(args, "query", c.Request.URL.RawQuery)
		}
		slog.Info("请求完成", args...)
	}
}
