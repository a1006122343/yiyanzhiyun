// CORS 跨域中间件
//
// 功能描述：允许前端开发服务器跨域访问后端 API，支持通过配置限制来源
// 作者：易研智云团队
// 使用场景：全局注册，所有 API 请求
package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"yiyan-backend/config"
	"yiyan-backend/internal/logger"
)

// CORS 返回跨域配置中间件
//
// @param cfg config.CORSConfig 跨域配置（允许的来源列表）
// @return gin.HandlerFunc 中间件处理器
//
// 功能描述：根据请求 Origin 动态校验，支持多域名白名单和通配符模式
func CORS(cfg config.CORSConfig) gin.HandlerFunc {
	// 预编译允许来源的集合
	allowed := make(map[string]bool, len(cfg.AllowOrigins))
	for _, o := range cfg.AllowOrigins {
		allowed[o] = true
	}
	allowAll := len(cfg.AllowOrigins) == 0

	return func(c *gin.Context) {
		origin := c.Request.Header.Get("Origin")

		// 根据 Origin 动态设置允许的来源
		if allowAll {
			c.Header("Access-Control-Allow-Origin", "*")
		} else if allowed[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
		} else {
			// 不在白名单内，不设置跨域头，由浏览器自行拦截
			logger.FromContext(c).Warn("CORS：来源不在白名单",
				"origin", origin,
				"client_ip", c.ClientIP(),
			)
			c.Next()
			return
		}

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
