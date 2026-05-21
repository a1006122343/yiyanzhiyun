// 脚手架辅助函数
//
// 功能描述：提供脚手架阶段的统一占位处理器，用于尚未实现业务逻辑的端点
// 作者：易研智云团队
// 使用场景：所有未实现的 Handler 函数暂用此占位
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// NotImplemented 返回"未实现"占位响应
//
// 功能描述：脚手架阶段统一占位处理器，表示该端点尚未实现业务逻辑
// @param c *gin.Context Gin 请求上下文
// @return 200 { message: "not implemented" }
func NotImplemented(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "not implemented"})
}
