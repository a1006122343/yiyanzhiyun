// F0 用户认证处理器
//
// 功能描述：处理登录、企微 OAuth、修改密码等认证相关 HTTP 请求
// 作者：易研智云团队
// 使用场景：公开路由和租户路由的认证端点
package handler

import (
	"github.com/gin-gonic/gin"
)

// Login 账号密码登录
func Login(c *gin.Context) {
	// TODO: 实现账号密码登录逻辑
	c.JSON(200, gin.H{"message": "not implemented"})
}

// LoginWeCom 企业微信扫码登录
func LoginWeCom(c *gin.Context) {
	// TODO: 实现企微 OAuth 登录逻辑
	c.JSON(200, gin.H{"message": "not implemented"})
}

// WeComCallback 企业微信 OAuth 回调
func WeComCallback(c *gin.Context) {
	// TODO: 实现企微回调处理逻辑
	c.JSON(200, gin.H{"message": "not implemented"})
}

// ChangePassword 修改密码
func ChangePassword(c *gin.Context) {
	// TODO: 实现修改密码逻辑（首次强制改密 + 自行修改）
	c.JSON(200, gin.H{"message": "not implemented"})
}
