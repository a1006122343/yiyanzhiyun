// 消息通知处理器
//
// 功能描述：处理消息列表、已读标记等 HTTP 请求
// 作者：易研智云团队
// 使用场景：全部用户查看消息通知
package handler

import "github.com/gin-gonic/gin"

// ListNotifications 消息列表
func ListNotifications(c *gin.Context) { c.JSON(200, gin.H{"message": "not implemented"}) }

// MarkNotificationRead 标记已读
func MarkNotificationRead(c *gin.Context) { c.JSON(200, gin.H{"message": "not implemented"}) }
