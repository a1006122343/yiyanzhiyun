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
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"

	"yiyan-backend/internal/logger"
	"yiyan-backend/internal/model"
)

// validEnterpriseID Enterprise ID 字符白名单正则
// 仅允许字母、数字、下划线，防止 SQL 注入
var validEnterpriseID = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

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
			logger.FromContext(c).Warn("AuthMiddleware：缺少 Authorization 头",
				"client_ip", c.ClientIP(),
			)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":    model.ErrCodeMissingAuthHeader,
				"message": "缺少 Authorization 头",
				"data":    nil,
			})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			logger.FromContext(c).Warn("AuthMiddleware：Authorization 格式无效",
				"client_ip", c.ClientIP(),
			)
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
			logger.FromContext(c).Warn("AuthMiddleware：Token 验证失败",
				"client_ip", c.ClientIP(),
				"error", err,
			)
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
			logger.FromContext(c).Warn("LevelMiddleware：非平台用户尝试访问平台接口",
				"user_level", level,
			)
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    model.ErrCodeLevelMismatch,
				"message": "非平台用户无法访问",
				"data":    nil,
			})
			return
		}
		if !isPlatformPath && level == "platform" {
			logger.FromContext(c).Warn("LevelMiddleware：平台用户尝试访问业务接口",
				"user_level", level,
			)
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
// 功能描述：将 enterprise_id 注入 gin.Context 并通过事务包裹整个请求，
// 事务内执行 MySQL USE 语句切换 Schema，确保连接池环境下请求级租户数据隔离。
// @param db *gorm.DB 数据库实例（用于开启事务并切换 Schema）
// @return gin.HandlerFunc 中间件处理器，Schema 切换失败时返回 500
func TenantMiddleware(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		enterpriseID, exists := c.Get("enterprise_id")
		if !exists || enterpriseID == "" {
			logger.FromContext(c).Error("TenantMiddleware：缺少 enterprise_id",
				"client_ip", c.ClientIP(),
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeMissingEnterpriseID,
				"message": "缺少企业ID",
				"data":    nil,
			})
			return
		}
		eid, ok := enterpriseID.(string)
		if !ok {
			logger.FromContext(c).Error("TenantMiddleware：enterprise_id 类型无效",
				"actual_type", enterpriseID,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeInvalidEnterpriseID,
				"message": "企业ID类型无效",
				"data":    nil,
			})
			return
		}

		// 字符白名单校验，防止 enterprise_id 被用于 SQL 注入
		if !validEnterpriseID.MatchString(eid) {
			logger.FromContext(c).Error("TenantMiddleware：enterprise_id 包含非法字符",
				"enterprise_id", eid,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeInvalidEnterpriseID,
				"message": "企业ID包含非法字符",
				"data":    nil,
			})
			return
		}

		schemaName := "tenant_" + eid

		// 开启事务确保整个请求共享同一数据库连接，使 USE 语句在连接池下可靠生效
		tx := db.Begin()
		if tx.Error != nil {
			logger.FromContext(c).Error("TenantMiddleware：开启事务失败",
				"enterprise_id", eid,
				"error", tx.Error,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeSchemaSwitchFailed,
				"message": "Schema 切换失败",
				"data":    nil,
			})
			return
		}

		// 事务内执行 USE 切换 Schema，后续所有操作在同一连接上执行
		if err := tx.Exec("USE " + schemaName).Error; err != nil {
			tx.Rollback()
			logger.FromContext(c).Error("TenantMiddleware：USE Schema 失败",
				"enterprise_id", eid,
				"schema_name", schemaName,
				"error", err,
			)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
				"code":    model.ErrCodeSchemaSwitchFailed,
				"message": "Schema 切换失败",
				"data":    nil,
			})
			return
		}

		c.Set("schema_name", schemaName)
		// 将事务实例存入 context，后续 handler/service 通过 c.Get("db") 获取
		c.Set("db", tx)

		// 防止 handler 层 panic 导致事务泄漏
		defer func() {
			if r := recover(); r != nil {
				logger.FromContext(c).Error("TenantMiddleware：handler panic，回滚事务",
					"enterprise_id", eid,
					"panic", r,
				)
				tx.Rollback()
				panic(r)
			}
		}()

		c.Next()

		// 根据响应状态决定提交或回滚事务
		if c.Writer.Status() >= 400 {
			tx.Rollback()
		} else {
			tx.Commit()
		}
	}
}
