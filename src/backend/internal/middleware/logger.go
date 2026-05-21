// 请求日志中间件
//
// 功能描述：记录每个 HTTP 请求的方法、路径、状态码、耗时
// 作者：易研智云团队
// 使用场景：全局注册，记录所有 API 请求
package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Logger 返回请求日志中间件
//
// @param db *gorm.DB 数据库实例（预留，后续可将日志写入文件或数据库）
// @return gin.HandlerFunc 中间件处理器
func Logger(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		method := c.Request.Method

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		slog.Info("请求完成",
			"method", method,
			"path", path,
			"status", status,
			"latency_ms", latency.Milliseconds(),
			"client_ip", c.ClientIP(),
		)
	}
}
