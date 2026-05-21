// CORS 跨域中间件
//
// 功能描述：允许前端开发服务器跨域访问后端 API，支持通过配置限制来源
// 作者：易研智云团队
// 使用场景：全局注册，所有 API 请求
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"yiyan-backend/config"
)

// CORS 返回跨域配置中间件
//
// @param cfg config.CORSConfig 跨域配置（允许的来源列表）
// @return gin.HandlerFunc 中间件处理器
func CORS(cfg config.CORSConfig) gin.HandlerFunc {
	allowOrigin := "*"
	if len(cfg.AllowOrigins) > 0 {
		allowOrigin = strings.Join(cfg.AllowOrigins, ", ")
	}

	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", allowOrigin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}
