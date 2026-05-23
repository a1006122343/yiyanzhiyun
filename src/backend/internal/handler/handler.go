// 脚手架辅助函数
//
// 功能描述：提供脚手架阶段的统一占位处理器，用于尚未实现业务逻辑的端点
// 作者：易研智云团队
// 使用场景：所有未实现的 Handler 函数暂用此占位
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/model"
)

// NotImplemented 返回"未实现"占位响应
//
// 功能描述：脚手架阶段统一占位处理器，表示该端点尚未实现业务逻辑
// @param c *gin.Context Gin 请求上下文
// @return 200 { message: "not implemented" }
func NotImplemented(c *gin.Context) {
	c.JSON(http.StatusOK, model.NewErrorResponse(model.ErrCodeNotImplemented, model.ErrorMessage(model.ErrCodeNotImplemented)))
}

// Success 返回成功响应
//
// @param c *gin.Context Gin 请求上下文
// @param data interface{} 响应数据
func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, model.NewSuccessResponse(data))
}

// Error 返回错误响应
//
// @param c *gin.Context Gin 请求上下文
// @param httpStatus int HTTP 状态码（如 400/403/500）
// @param code int 业务错误码
// @param message string 错误描述
func Error(c *gin.Context, httpStatus int, code int, message string) {
	c.AbortWithStatusJSON(httpStatus, model.NewErrorResponse(code, message))
}

// ErrorWithData 返回带附加数据的统一错误响应
//
// 功能描述：构造需要附带明细数据的错误响应，例如登录锁定时返回 remainingSeconds。
//
// @param c *gin.Context Gin 请求上下文
// @param httpStatus int HTTP 状态码（如 400/403/500）
// @param code int 业务错误码
// @param message string 错误描述
// @param data interface{} 附加数据（如剩余锁定时间信息）
func ErrorWithData(c *gin.Context, httpStatus int, code int, message string, data interface{}) {
	c.AbortWithStatusJSON(httpStatus, model.NewErrorResponseWithData(code, message, data))
}
