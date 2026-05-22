// 全局业务错误码定义
//
// 功能描述：定义系统所有业务错误码常量，统一管理，避免硬编码
// 使用场景：middleware / handler / service 层返回业务错误时引用
package model

// 错误码分段：
//   0xxx — 成功
//   2xxx — 认证 & 授权
//   3xxx — 权限
//   5xxx — 服务端内部
//   9999 — 功能未实现

const (
	SuccessCode = 0 // 成功
)

const (
	ErrCodeMissingAuthHeader = 2001 + iota // 缺少 Authorization 头
	ErrCodeInvalidAuthFormat               // Authorization 格式无效
	ErrCodeInvalidToken                    // Token 无效或已过期
)

const (
	ErrCodeLevelMismatch = 3001 + iota // 层级不匹配
)

const (
	ErrCodeMissingEnterpriseID = 5001 + iota // 缺少企业ID
	ErrCodeInvalidEnterpriseID               // 企业ID类型无效
	ErrCodeRBACEngineError                   // 权限引擎内部错误
	ErrCodeSchemaSwitchFailed                // Schema 切换失败
)

const (
	ErrCodeNotImplemented = 9999 // 功能尚未实现
)
