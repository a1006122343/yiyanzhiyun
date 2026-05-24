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

// NewSuccessResponse 创建成功响应
//
// 功能描述：构造业务成功时的统一 JSON 响应结构体，code 固定为 0
// @param data interface{} 响应数据
// @return Response 统一响应结构（code=0, message="成功"）
func NewSuccessResponse(data interface{}) Response {
	return Response{Code: SuccessCode, Message: "成功", Data: data}
}

// NewErrorResponse 创建错误响应（无附加数据）
//
// 功能描述：构造业务错误时的统一 JSON 响应结构体，Data 固定为 nil
// @param code int 业务错误码
// @param message string 错误提示信息
// @return Response 统一响应结构（code=业务错误码, message=提示信息, data=nil）
func NewErrorResponse(code int, message string) Response {
	return Response{Code: code, Message: message, Data: nil}
}

// NewErrorResponseWithData 创建带数据的错误响应（如校验失败详情）
//
// 功能描述：构造需要附带明细数据的错误响应，例如参数校验失败时返回字段级错误列表
// @param code int 业务错误码
// @param message string 错误提示信息
// @param data interface{} 附加数据（如错误详情列表）
// @return Response 统一响应结构（code=业务错误码, message=提示信息, data=附加数据）
func NewErrorResponseWithData(code int, message string, data interface{}) Response {
	return Response{Code: code, Message: message, Data: data}
}

// ErrorMessage 根据错误码返回默认中文提示
//
// 功能描述：从预定义映射表中查找对应错误码的中文描述。
// 若错误码不在映射表中，返回 "未知错误" 作为兜底。
// @param code int 业务错误码
// @return string 中文错误描述
func ErrorMessage(code int) string {
	if msg, ok := errorMessages[code]; ok {
		return msg
	}
	return "未知错误"
}

// errorMessages 错误码 → 中文消息映射表
//
// 功能描述：维护所有已定义错误码对应的默认中文提示文案，
// 供 ErrorMessage() 函数查询使用
var errorMessages = map[int]string{
	SuccessCode: "成功",

	// 1xxx — 通用错误
	ErrCodeParamValidation:   "参数校验失败",
	ErrCodeNotFound:          "资源不存在",
	ErrCodeNoPermission:      "无权限操作",
	ErrCodeWrongState:        "操作不允许",
	ErrCodeMissingAuthHeader: "缺少 Authorization 头",
	ErrCodeInvalidAuthFormat: "Authorization 格式无效",
	ErrCodeLevelMismatch:     "层级不匹配",

	// 2xxx — 认证 & 授权
	ErrCodeInvalidToken:        "Token 无效或已过期",
	ErrCodeAccountLocked:       "账号已锁定",
	ErrCodeAccountDisabled:     "账号已禁用",
	ErrCodeWrongPassword:       "账号或密码错误",
	ErrCodeWeComUnbound:        "企微 OpenID 未绑定系统账户",
	ErrCodeWeakPassword:        "密码强度不符合要求",
	ErrCodeWrongOldPassword:    "原密码错误",
	ErrCodeSessionTimeout:      "会话超时",
	ErrCodeOldPasswordRequired: "非首次登录必须提供原密码",

	// 3xxx — 平台层
	ErrCodeTaxIDDuplicate:          "企业税号已存在",
	ErrCodeSchemaCreationFailed:    "Schema 创建失败",
	ErrCodeEnterpriseStatusInvalid: "企业状态不允许该操作",
	ErrCodeRBACMissingRole:         "缺少角色信息",
	ErrCodeRBACRoleInvalid:         "角色信息无效",
	ErrCodeRBACDenied:              "无权访问该资源",
	ErrCodeEnterpriseSuspended:     "企业已暂停服务，请联系服务商",
	ErrCodeEnterpriseArchived:      "企业已归档，请联系服务商",

	// 41xx — 项目 / 工时
	ErrCodeTimesheetOver24h:     "单日工时超过24小时",
	ErrCodeTimesheetOver60h:     "单周工时超过60小时",
	ErrCodeTimesheetApproved:    "工时单已审批，不可修改",
	ErrCodeProjectInvalidState:  "项目已结项/暂停，不可操作",
	ErrCodeProjectCodeDuplicate: "项目编号已存在",

	// 42xx — 费用归集
	ErrCodeExpenseBooked:            "该月已入账，不可操作",
	ErrCodeExpenseDraftExists:       "该月已有归集草稿",
	ErrCodeExpensePendingApproval:   "归集前请先完成当月所有审批",
	ErrCodeExpenseOutsourcedInvalid: "委外研发费校验失败",
	ErrCodeExpenseOtherOver20Pct:    "其他相关费用占比>=20%，阻止入账",
	ErrCodeSalaryDuplicate:          "该员工当月薪酬已录入，不可重复",
	ErrCodeSalaryIncomplete:         "月度薪酬数据不完整",

	// 43xx — 辅助账
	ErrCodeLedgerNotCollected: "当月未归集，请先完成费用归集",

	// 44xx — 物料资产
	ErrCodeMaterialAmountExceed:      "领料金额超出库存",
	ErrCodeMaterialStockInsufficient: "库存不足",
	ErrCodeMaterialSKUNotFound:       "物料 SKU 不存在",
	ErrCodeEquipmentNotFound:         "设备编号不存在",
	ErrCodeImportFormatError:         "导入文件格式错误",
	ErrCodeImportColumnMismatch:      "导入模板列不匹配",
	ErrCodeImportValidationFailed:    "导入数据校验失败",

	// 45xx — 账户 / 用户
	ErrCodeAccountExists:        "账号已存在",
	ErrCodeRoleNotFound:         "角色不存在或无效",
	ErrCodeInvalidRole:          "不能分配平台级角色（R0）",
	ErrCodeCannotDisableSelf:    "不能禁用自己",
	ErrCodeUserNotFound:         "用户不存在",
	ErrCodeWeComAlreadyBound:    "企微 OpenID 已被绑定",
	ErrCodeCannotDisableR5Admin: "不能禁用超级管理员",

	// 5xxx — 服务端内部
	ErrCodeInternalServer:      "服务器内部错误",
	ErrCodeMissingEnterpriseID: "缺少企业ID",
	ErrCodeInvalidEnterpriseID: "企业ID无效",
	ErrCodeRBACEngineError:     "权限引擎错误",
	ErrCodeSchemaSwitchFailed:  "Schema 切换失败",

	// 9999 — 功能未实现
	ErrCodeNotImplemented: "功能尚未实现",
}
