// 统一响应结构体
//
// 功能描述：定义所有 API 的统一 JSON 响应格式
// 作者：易研智云团队
// 使用场景：handler 层封装响应
package model

// Response 统一响应结构
type Response struct {
	Code    int         `json:"code"`    // 业务错误码，0=成功
	Message string      `json:"message"` // 提示信息
	Data    interface{} `json:"data"`    // 响应数据
}

// PageResponse 分页响应结构
type PageResponse struct {
	List     interface{} `json:"list"`     // 数据列表
	Total    int64       `json:"total"`    // 总数
	Page     int         `json:"page"`     // 当前页码
	PageSize int         `json:"pageSize"` // 每页数量
}
