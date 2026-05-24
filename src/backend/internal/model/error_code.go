// 全局业务错误码定义
//
// 功能描述：定义系统所有业务错误码常量，统一管理，避免硬编码
// 使用场景：middleware / handler / service 层返回业务错误时引用
package model

// 错误码分段：
//   0    — 成功
//   1xxx — 通用错误
//   2xxx — 认证 & 授权
//   3xxx — 平台层
//   41xx — 项目 / 工时
//   42xx — 费用归集
//   43xx — 辅助账
//   44xx — 物料资产
//   45xx — 账户 / 用户
//   46xx — 消息通知（预留）
//   47xx — 托管模式（预留）
//   48xx — 驾驶舱（预留）
//   5xxx — 服务端内部
//   9999 — 功能未实现

// 成功
const SuccessCode = 0

// 1xxx — 通用错误
const (
	ErrCodeParamValidation   = 1001 + iota // 参数校验失败
	ErrCodeNotFound                        // 资源不存在
	ErrCodeNoPermission                    // 无权限操作
	ErrCodeWrongState                      // 操作不允许
	ErrCodeMissingAuthHeader               // 缺少 Authorization 头
	ErrCodeInvalidAuthFormat               // Authorization 格式无效
	ErrCodeLevelMismatch                   // 层级不匹配
)

// 2xxx — 认证 & 授权
const (
	ErrCodeInvalidToken        = 2001 + iota // Token 无效或已过期
	ErrCodeAccountLocked                     // 账号已锁定
	ErrCodeAccountDisabled                   // 账号已禁用
	ErrCodeWrongPassword                     // 账号或密码错误
	ErrCodeWeComUnbound                      // 企微 OpenID 未绑定系统账户
	ErrCodeWeakPassword                      // 密码强度不符合要求
	ErrCodeWrongOldPassword                  // 原密码错误
	ErrCodeSessionTimeout                    // 会话超时
	ErrCodeOldPasswordRequired               // 非首次登录必须提供原密码
)

// 3xxx — 平台层
const (
	ErrCodeTaxIDDuplicate          = 3001 + iota // 企业税号已存在
	ErrCodeSchemaCreationFailed                  // Schema 创建失败
	ErrCodeEnterpriseStatusInvalid               // 企业状态不允许该操作
	ErrCodeRBACMissingRole                       // 缺少角色信息
	ErrCodeRBACRoleInvalid                       // 角色信息无效
	ErrCodeRBACDenied                            // 无权访问该资源
	ErrCodeEnterpriseSuspended                   // 企业已暂停服务
	ErrCodeEnterpriseArchived                    // 企业已归档
)

// 41xx — 项目 / 工时
const (
	ErrCodeTimesheetOver24h     = 4101 + iota // 单日工时超过24小时
	ErrCodeTimesheetOver60h                   // 单周工时超过60小时
	ErrCodeTimesheetApproved                  // 工时单已审批，不可修改
	ErrCodeProjectInvalidState                // 项目已结项/暂停，不可操作
	ErrCodeProjectCodeDuplicate               // 项目编号已存在
)

// 42xx — 费用归集
const (
	ErrCodeExpenseBooked            = 4201 + iota // 该月已入账，不可操作
	ErrCodeExpenseDraftExists                     // 该月已有归集草稿
	ErrCodeExpensePendingApproval                 // 归集前请先完成当月所有审批
	ErrCodeExpenseOutsourcedInvalid               // 委外研发费校验失败
)

// 42xx 续 — 因 iota 需连续，4210-4212 用独立 const 块
const (
	ErrCodeExpenseOtherOver20Pct = 4210 // 其他相关费用占比>=20%，阻止入账
	ErrCodeSalaryDuplicate       = 4211 // 该员工当月薪酬已录入，不可重复
	ErrCodeSalaryIncomplete      = 4212 // 月度薪酬数据不完整
)

// 43xx — 辅助账
const ErrCodeLedgerNotCollected = 4301 // 当月未归集，请先完成费用归集

// 44xx — 物料资产
const (
	ErrCodeMaterialAmountExceed      = 4401 + iota // 领料金额超出库存
	ErrCodeMaterialStockInsufficient               // 库存不足
	ErrCodeMaterialSKUNotFound                     // 物料 SKU 不存在
)

const ErrCodeEquipmentNotFound = 4410 // 设备编号不存在

const (
	ErrCodeImportFormatError      = 4420 // 导入文件格式错误
	ErrCodeImportColumnMismatch   = 4421 // 导入模板列不匹配
	ErrCodeImportValidationFailed = 4422 // 导入数据校验失败
)

// 45xx — 账户 / 用户
const (
	ErrCodeAccountExists     = 4501 // 账号已存在
	ErrCodeRoleNotFound      = 4502 // 角色不存在或无效
	ErrCodeInvalidRole       = 4503 // 不能分配平台级角色（R0）
	ErrCodeCannotDisableSelf = 4504 // 不能禁用自己
	ErrCodeUserNotFound      = 4505 // 用户不存在
)
const (
	ErrCodeWeComAlreadyBound    = 4506 // 企微 OpenID 已被绑定
	ErrCodeCannotDisableR5Admin = 4507 // 不能禁用超级管理员
)

// 46xx — 消息通知（预留）
// 47xx — 托管模式（预留）
// 48xx — 驾驶舱（预留）

// 5xxx — 服务端内部
const (
	ErrCodeInternalServer      = 5000 // 服务器内部错误
	ErrCodeMissingEnterpriseID = 5001 // 缺少企业ID
	ErrCodeInvalidEnterpriseID = 5002 // 企业ID类型无效
	ErrCodeRBACEngineError     = 5003 // 权限引擎内部错误
	ErrCodeSchemaSwitchFailed  = 5004 // Schema 切换失败
)

// 9999 — 功能未实现
const ErrCodeNotImplemented = 9999
