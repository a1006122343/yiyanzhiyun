// JWT 鉴权与授权中间件
//
// 功能描述：提供 JWT 鉴权、层级检查、租户隔离、RBAC 权限校验中间件
// 作者：易研智云团队
// 使用场景：平台路由和租户路由需要鉴权的端点
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"yiyan-backend/internal/model"
)

// JWTClaims JWT 载荷结构
type JWTClaims struct {
	UserID       string `json:"user_id"`
	EnterpriseID string `json:"enterprise_id"`
	Role         string `json:"role"`
	Level        string `json:"level"`
	jwt.RegisteredClaims
}

// AuthMiddleware 返回 JWT 鉴权中间件
//
// @param jwtSecret string JWT 签名密钥
// @return gin.HandlerFunc 中间件处理器，Token 无效时返回 401
func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": model.ErrCodeMissingAuthHeader, "message": "缺少 Authorization 头"})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": model.ErrCodeInvalidAuthFormat, "message": "Authorization 格式无效"})
			return
		}

		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (interface{}, error) {
			// 明确指定 HMAC 签名算法，防止算法混淆攻击
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": model.ErrCodeInvalidToken, "message": "Token 无效或已过期"})
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("role", claims.Role)
		c.Set("level", claims.Level)
		c.Set("enterprise_id", claims.EnterpriseID)
		c.Next()
	}
}

// LevelMiddleware 返回层级检查中间件
//
// 功能描述：校验 JWT.level 与请求路径是否匹配（platform 路由仅限 level=platform，tenant 路由仅限 level=tenant）
// @return gin.HandlerFunc 中间件处理器，层级不匹配时返回 403
func LevelMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		level, _ := c.Get("level")
		path := c.Request.URL.Path

		// 精确匹配 /api/v1/platform/ 前缀，避免误匹配 /api/v1/platform_extra 等路径
		isPlatformPath := strings.HasPrefix(path, "/api/v1/platform/")
		if isPlatformPath && level != "platform" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": model.ErrCodeLevelMismatch, "message": "非平台用户无法访问"})
			return
		}
		if !isPlatformPath && level == "platform" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": model.ErrCodeLevelMismatch, "message": "平台用户无法访问业务接口"})
			return
		}
		c.Next()
	}
}

// TenantMiddleware 返回租户隔离中间件
//
// 功能描述：将 enterprise_id 注入 gin.Context 供 Repository 层使用
// @return gin.HandlerFunc 中间件处理器
func TenantMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		enterpriseID, exists := c.Get("enterprise_id")
		if !exists || enterpriseID == "" {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": model.ErrCodeMissingEnterpriseID, "message": "缺少企业ID"})
			return
		}
		eid, ok := enterpriseID.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": model.ErrCodeInvalidEnterpriseID, "message": "企业ID类型无效"})
			return
		}
		c.Set("schema_name", "tenant_"+eid)
		c.Next()
	}
}

// RBACMiddleware 返回 Casbin 权限中间件
//
// @return gin.HandlerFunc 中间件处理器
func RBACMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// TODO: 集成 Casbin，校验当前角色是否有权限
		// role, _ := c.Get("role")
		// path := c.Request.URL.Path
		// method := c.Request.Method
		// if !casbin.Enforce(role, path, method) { 403 }
		c.Next()
	}
}
