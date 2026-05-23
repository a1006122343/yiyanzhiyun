// 健康检查处理器
//
// 功能描述：返回服务器运行状态，供 Docker 健康检查和前端联调使用
// 作者：易研智云团队
// 使用场景：Docker healthcheck / 前端联调验证
package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/model"
)

// HealthCheck 健康检查
//
// @return 200 { status: "ok", service: "yiyan-backend" }
func HealthCheck(c *gin.Context) {
	c.JSON(http.StatusOK, model.NewSuccessResponse(gin.H{
		"status":  "ok",
		"service": "yiyan-backend",
	}))
}
