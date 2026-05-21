// JWT 鉴权与授权中间件
//
// 功能描述：提供 JWT 签发、JWT 鉴权、层级检查、租户隔离、RBAC 权限校验中间件
// 作者：易研智云团队
// 使用场景：平台路由和租户路由需要鉴权的端点
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"yiyan-backend/internal/model"
)

// JWTClaims JWT 载荷结构
//
// 功能描述：定义 JWT Token 中携带的用户认证信息
type JWTClaims struct {
	UserID       string `json:"user_id"`
	EnterpriseID string `json:"enterprise_id"`
	Role         string `json:"role"`
	Level        string `json:"level"`
	jwt.RegisteredClaims
}

// GenerateToken 签发 JWT Token
//
// 功能描述：根据用户认证信息生成 JWT 签名 Token，用于后续请求鉴权。
// 函数内部会创建 claims 的副本以避免污染调用方，并自动生成 JWT ID (jti)。
// @param jwtSecret string JWT 签名密钥
// @param claims *JWTClaims 用户认证载荷（UserID、EnterpriseID、Role、Level），不会被修改
// @param expireHours int Token 过期时间（小时）
// @return string 签发的 JWT Token 字符串
// @return error 签发失败时返回错误
func GenerateToken(jwtSecret string, claims *JWTClaims, expireHours int) (string, error) {
	now := time.Now()

	// 生成 JWT ID，用于支持后续 Token 撤销/黑名单
	jti, err := generateJWTID()
	if err != nil {
		return "", err
	}

	// 创建 claims 副本，避免修改调用方传入的原始结构体
	c := *claims
	c.IssuedAt = jwt.NewNumericDate(now)
	c.ExpiresAt = jwt.NewNumericDate(now.Add(time.Duration(expireHours) * time.Hour))
	c.ID = jti

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &c)
	signedToken, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		return "", err
	}
	return signedToken, nil
}

// generateJWTID 生成 JWT 唯一标识符
//
// 功能描述：使用加密级随机数生成 16 字节的 JWT ID (jti)，用于 Token 唯一标识和撤销管理
// @return string 32 字符的十六进制 JWT ID
// @return error 随机数生成失败时返回错误
func generateJWTID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// AuthMiddleware 返回 JWT 鉴权中间件
//
// 功能描述：校验请求头中的 Bearer Token，提取用户认证信息注入 gin.Context。
// 公开端点（如登录、健康检查）应通过路由分组方式在注册时不挂载此中间件来实现鉴权豁免。
// @param jwtSecret string JWT 签名密钥
// @return gin.HandlerFunc 中间件处理器
func AuthMiddleware(jwtSecret string) gin.HandlerFunc {
	return func(c *gin.Context) {

		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    model.ErrCodeMissingAuthHeader,
				"message": "缺少 Authorization 头",
				"data":    nil,
			})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    model.ErrCodeInvalidAuthFormat,
				"message": "Authorization 格式无效",
				"data":    nil,
			})
			return
		}

		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(jwtSecret), nil
		})
		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    model.ErrCodeInvalidToken,
				"message": "Token 无效或已过期",
				"data":    nil,
			})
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
// 功能描述：校验 JWT.level 与请求路径是否匹配
// （platform 路由仅限 level=platform，tenant 路由仅限 level=tenant）
// @return gin.HandlerFunc 中间件处理器，层级不匹配时返回 403
func LevelMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		level, _ := c.Get("level")
		path := c.Request.URL.Path

		isPlatformPath := strings.HasPrefix(path, "/api/v1/platform/")
		if isPlatformPath && level != "platform" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "非平台用户无法访问",
				"data":    nil,
			})
			return
		}
		if !isPlatformPath && level == "platform" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "平台用户无法访问业务接口",
				"data":    nil,
			})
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
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeMissingEnterpriseID,
				"message": "缺少企业ID",
				"data":    nil,
			})
			return
		}
		eid, ok := enterpriseID.(string)
		if !ok {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeInvalidEnterpriseID,
				"message": "企业ID类型无效",
				"data":    nil,
			})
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
		// TODO: 集成 Casbin
		c.Next()
	}
}
