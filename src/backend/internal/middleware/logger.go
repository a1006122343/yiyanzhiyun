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

		// 构建日志字段切片，query 仅当非空时记录
		args := []any{
			"method", method,
			"path", path,
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"client_ip", c.ClientIP(),
			"user_agent", c.Request.UserAgent(),
			"body_size", c.Writer.Size(),
		}
		if c.Request.URL.RawQuery != "" {
			args = append(args, "query", c.Request.URL.RawQuery)
		}
		slog.Info("请求完成", args...)
	}
}
