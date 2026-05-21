// CORS 跨域中间件
//
// 功能描述：允许前端开发服务器跨域访问后端 API
// 作者：易研智云团队
// 使用场景：开发环境 localhost:5173 → localhost:8080
package middleware

import (
	"github.com/gin-gonic/gin"
)

// CORS 返回跨域配置中间件
//
// @return gin.HandlerFunc 中间件处理器，允许所有来源的跨域请求
func CORS() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
