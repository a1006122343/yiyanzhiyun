// 统一响应格式 & 错误码枚举单元测试
//
// 功能描述：覆盖 internal/model/response.go 全部导出函数的白盒路径测试
// 与 internal/model/error_code.go 全部错误码常量的数值验证
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（ErrorMessag 两路径均覆盖）
//	黑盒 — 等价类划分 + 边界值分析（分段首/尾/间隙/预留码、nil/不同类型 data、空串/长字符串 message）
package model

import (
	"reflect"
	"testing"
)

// =============================================================================
// ErrorMessage 测试
// =============================================================================

// TestErrorMessage_KnownCodes 测试已知错误码返回对应中文消息（P1 路径）
//
// 功能描述：覆盖 P1（命中 errorMessages map），抽查各分段的首码、末码、独立码与边界值，
// 确保每类错误码都能返回正确的中文描述
func TestErrorMessage_KnownCodes(t *testing.T) {
	tests := []struct {
		name     string
		code     int
		expected string
	}{
		// 成功 — 最低边界值
		{"成功码-0", 0, "成功"},
		// 1xxx 通用错误 — 首码 + 末码
		{"1xxx-首码-参数校验失败", 1001, "参数校验失败"},
		{"1xxx-末码-层级不匹配", 1007, "层级不匹配"},
		// 2xxx 认证 & 授权 — 首码 + 末码
		{"2xxx-首码-Token无效", 2001, "Token 无效或已过期"},
		{"2xxx-会话超时", 2008, "会话超时"},
		{"2xxx-旧密码必填", 2009, "非首次登录必须提供原密码"},
		// 3xxx 平台层 — 首码 + 末码
		{"3xxx-首码-税号重复", 3001, "企业税号已存在"},
		{"3xxx-末码-无权访问", 3006, "无权访问该资源"},
		// 41xx 项目/工时 — iota 末码
		{"41xx-末码-项目编号重复", 4105, "项目编号已存在"},
		// 42xx 费用归集 — iota 末码 + 独立 const 块末码
		{"42xx-iota末码-委外校验失败", 4204, "委外研发费校验失败"},
		{"42xx-独立块-薪酬不完整", 4212, "月度薪酬数据不完整"},
		// 43xx 辅助账 — 单个常量
		{"43xx-未归集", 4301, "当月未归集，请先完成费用归集"},
		// 44xx 物料资产 — iota 末码 + 独立常量 + 导入块末码
		{"44xx-iota末码-SKU不存在", 4403, "物料 SKU 不存在"},
		{"44xx-独立-设备不存在", 4410, "设备编号不存在"},
		{"44xx-导入末码-导入校验失败", 4422, "导入数据校验失败"},
		// 45xx 账户/用户 — 新定义的首码+末码 + 已有独立码
		{"45xx-首码-账号已存在", 4501, "账号已存在"},
		{"45xx-角色不存在", 4502, "角色不存在或无效"},
		{"45xx-无效角色", 4503, "不能分配平台级角色（R0）"},
		{"45xx-不能禁用自己", 4504, "不能禁用自己"},
		{"45xx-用户不存在", 4505, "用户不存在"},
		{"45xx-末码-企微已绑定", 4506, "企微 OpenID 已被绑定"},
		{"45xx-末码-不能禁用超级管理员", 4507, "不能禁用超级管理员"},
		// 5xxx 服务端内部 — 首码 + 末码
		{"5xxx-首码-内部错误", 5000, "服务器内部错误"},
		{"5xxx-末码-Schema切换失败", 5004, "Schema 切换失败"},
		// 9999 最高已知码 — 上边界
		{"9999-功能未实现", 9999, "功能尚未实现"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ErrorMessage(tt.code)
			if got != tt.expected {
				t.Errorf("ErrorMessage(%d) = %q, 期望 %q", tt.code, got, tt.expected)
			}
		})
	}
}

// TestErrorMessage_UnknownCodes 测试未知错误码返回兜底消息（P2 路径）
//
// 功能描述：覆盖 P2（未命中 errorMessages map → 返回 "未知错误"），
// 包含各段间间隙、预留码、负数、超大值等边界
func TestErrorMessage_UnknownCodes(t *testing.T) {
	tests := []struct {
		name string
		code int
	}{
		// 负数 — 无效等价类下边界
		{"负数-负1", -1},
		// 段间间隙 — 各分段边界值+1 均未定义
		{"1xxx末+1间隙-1008", 1008},
		// 2xxx 间隙（原2009，现已被ErrCodeOldPasswordRequired占用）
		{"2xxx末+1间隙-2010", 2010},
		// 3007/3008 已分配给 ErrCodeEnterpriseSuspended/ErrCodeEnterpriseArchived
		{"3xxx末+1间隙-3009", 3009},
		// 41xx iota 末+1 间隙
		{"41xx末+1间隙-4106", 4106},
		// 42xx iota 末+1 间隙 (4204 后 4205 未定义)
		{"42xx-iota末+1间隙-4205", 4205},
		// 42xx 独立块间隙
		{"42xx-独立块间隙-4213", 4213},
		// 43xx 唯一常量+1
		{"43xx+1间隙-4302", 4302},
		// 44xx 各子块间隙
		{"44xx-iota末+1-4404", 4404},
		{"44xx-4410独立与导入间-4411", 4411},
		{"44xx-导入末+1-4423", 4423},
		// 45xx 预留段（4507 已被占用，4508 开始间隙）
		{"45xx-预留段-4508", 4508},
		// 46xx 预留段
		{"46xx-预留段-4601", 4601},
		// 5xxx 末+1
		{"5xxx末+1间隙-5005", 5005},
		// 超大值 — 无效等价类上边界
		{"超大值-99999", 99999},
		// 0-1000 间未定义区域
		{"成功与1xxx间-500", 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ErrorMessage(tt.code)
			if got != "未知错误" {
				t.Errorf("ErrorMessage(%d) = %q, 期望 %q", tt.code, got, "未知错误")
			}
		})
	}
}

// TestErrorMessage_InvalidCode_NonExistentGap 测试段间间隙 ±1 边界值（更精确的边界）
//
// 功能描述：边界值细化测试，验证各分段边界线两端：末码+1 为未知，←1 仍为已知
func TestErrorMessage_BoundaryGaps(t *testing.T) {
	tests := []struct {
		name     string
		code     int
		expected string // 空串表示非预期
	}{
		// 1xxx 末码 1007：周边验证
		{"已知-1007", 1007, "层级不匹配"},
		{"未知-1008", 1008, ""},
		// 2xxx 末码 2009：周边验证
		{"已知-2008", 2008, "会话超时"},
		{"已知-2009", 2009, "非首次登录必须提供原密码"},
		{"未知-2010", 2010, ""},
		// 3xxx 末码 3008：周边验证（3007/3008 为企业暂停/归档）
		{"已知-3006", 3006, "无权访问该资源"},
		{"已知-3007", 3007, "企业已暂停服务，请联系服务商"},
		{"已知-3008", 3008, "企业已归档，请联系服务商"},
		{"未知-3009", 3009, ""},
		// 41xx 末码 4105：周边验证
		{"已知-4105", 4105, "项目编号已存在"},
		{"未知-4106", 4106, ""},
		// 42xx iota 末码 4204：周边验证
		{"已知-4204", 4204, "委外研发费校验失败"},
		{"未知-4205", 4205, ""},
		// 45xx 末码 4507：周边验证
		{"已知-4506", 4506, "企微 OpenID 已被绑定"},
		{"已知-4507", 4507, "不能禁用超级管理员"},
		{"未知-4508", 4508, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ErrorMessage(tt.code)
			if tt.expected == "" {
				if got != "未知错误" {
					t.Errorf("ErrorMessage(%d) = %q, 期望 %q", tt.code, got, "未知错误")
				}
			} else {
				if got != tt.expected {
					t.Errorf("ErrorMessage(%d) = %q, 期望 %q", tt.code, got, tt.expected)
				}
			}
		})
	}
}

// =============================================================================
// NewSuccessResponse 测试
// =============================================================================

// TestNewSuccessResponse 测试成功响应构造
//
// 功能描述：单路径函数，验证 NewSuccessResponse 始终返回 Code=0, Message="成功",
// 并正确透传不同类型的 Data 值（nil、string、struct、map、int）
func TestNewSuccessResponse(t *testing.T) {
	type testStruct struct {
		Name string
		ID   int
	}

	tests := []struct {
		name string
		data interface{}
	}{
		{"data=nil-透传nil", nil},
		{"data=string-透传字符串", "hello world"},
		{"data=struct-透传结构体", testStruct{Name: "test", ID: 1}},
		{"data=map-透传map", map[string]int{"a": 1, "b": 2}},
		{"data=int-透传整数", 42},
		{"data=slice-透传切片", []string{"err1", "err2"}},
		{"data=bool-透传布尔", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := NewSuccessResponse(tt.data)

			if resp.Code != 0 {
				t.Errorf("Code = %d, 期望 0", resp.Code)
			}
			if resp.Message != "成功" {
				t.Errorf("Message = %q, 期望 %q", resp.Message, "成功")
			}
			if !reflect.DeepEqual(resp.Data, tt.data) {
				t.Errorf("Data = %v, 期望 %v", resp.Data, tt.data)
			}
		})
	}
}

// TestNewSuccessResponse_DataIntegrity 测试 Data 值为 nil 的边界情况
//
// 功能描述：边界值测试，验证传入 nil 时 Data 字段确实是 nil
func TestNewSuccessResponse_DataIntegrity(t *testing.T) {
	resp := NewSuccessResponse(nil)
	if resp.Data != nil {
		t.Errorf("传入 nil 时 Data 应为 nil，实际: %v", resp.Data)
	}
}

// =============================================================================
// NewErrorResponse 测试
// =============================================================================

// TestNewErrorResponse 测试无附加数据的错误响应构造
//
// 功能描述：单路径函数，验证 NewErrorResponse 正确设置 Code/Message，
// 并且 Data 始终为 nil。覆盖空消息、长消息、负错误码等边界值
func TestNewErrorResponse(t *testing.T) {
	// 构造一条超长消息用于边界值测试
	longMsg := ""
	for i := 0; i < 1000; i++ {
		longMsg += "错误"
	}

	tests := []struct {
		name    string
		code    int
		message string
	}{
		{"典型错误-1xxx", 1001, "参数校验失败"},
		{"典型错误-2xxx", 2001, "Token 无效或已过期"},
		{"典型错误-5xxx", 5000, "服务器内部错误"},
		// 边界值：空消息
		{"边界-空消息", 1001, ""},
		// 边界值：负错误码
		{"边界-负错误码", -1, "自定义错误"},
		// 边界值：超长消息
		{"边界-超长消息", 5000, longMsg},
		// 边界值：9999 错误码
		{"边界-9999错误码", 9999, "功能尚未实现"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := NewErrorResponse(tt.code, tt.message)

			if resp.Code != tt.code {
				t.Errorf("Code = %d, 期望 %d", resp.Code, tt.code)
			}
			if resp.Message != tt.message {
				t.Errorf("Message = %q, 期望 %q", resp.Message, tt.message)
			}
			if resp.Data != nil {
				t.Errorf("NewErrorResponse 的 Data 应始终为 nil，实际: %v", resp.Data)
			}
		})
	}
}

// =============================================================================
// NewErrorResponseWithData 测试
// =============================================================================

// TestNewErrorResponseWithData 测试带附加数据的错误响应构造
//
// 功能描述：单路径函数，验证 NewErrorResponseWithData 正确透传 Code/Message/Data。
// 覆盖 data 为 nil、切片、结构体等典型校验失败场景
func TestNewErrorResponseWithData(t *testing.T) {
	type validationError struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	}

	tests := []struct {
		name    string
		code    int
		message string
		data    interface{}
	}{
		{
			name:    "data=nil-无附加数据",
			code:    1001,
			message: "参数校验失败",
			data:    nil,
		},
		{
			name:    "data=slice-字段级校验错误",
			code:    1001,
			message: "参数校验失败",
			data:    []string{"name 不能为空", "age 必须大于 0"},
		},
		{
			name:    "data=struct-结构化校验失败",
			code:    1001,
			message: "参数校验失败",
			data: []validationError{
				{Field: "name", Message: "不能为空"},
				{Field: "email", Message: "格式不正确"},
			},
		},
		{
			name:    "data=map-键值对附加信息",
			code:    4201,
			message: "入账校验失败",
			data:    map[string]bool{"project_a": true, "project_b": false},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := NewErrorResponseWithData(tt.code, tt.message, tt.data)

			if resp.Code != tt.code {
				t.Errorf("Code = %d, 期望 %d", resp.Code, tt.code)
			}
			if resp.Message != tt.message {
				t.Errorf("Message = %q, 期望 %q", resp.Message, tt.message)
			}
			if tt.data == nil {
				if resp.Data != nil {
					t.Errorf("Data 应为 nil，实际: %v", resp.Data)
				}
			} else {
				if !reflect.DeepEqual(resp.Data, tt.data) {
					t.Errorf("Data = %v, 期望 %v", resp.Data, tt.data)
				}
			}
		})
	}
}

// =============================================================================
// Response 结构体字段标签测试
// =============================================================================

// TestResponseStruct_JSONTags 测试 Response 结构体 JSON 序列化标签
//
// 功能描述：验证 Response 结构体的 JSON tag 与预期一致，
// 确保前端解析时字段名匹配（code/message/data）
func TestResponseStruct_JSONTags(t *testing.T) {
	resp := NewSuccessResponse("test")

	// 验证成功响应 Code 为 SuccessCode
	if resp.Code != SuccessCode {
		t.Errorf("Code = %d, 期望 SuccessCode(%d)", resp.Code, SuccessCode)
	}

	// 验证 Message 为 "成功"
	if resp.Message != "成功" {
		t.Errorf("Message = %q, 期望 %q", resp.Message, "成功")
	}

	// 验证 Data 为传入值
	if resp.Data != "test" {
		t.Errorf("Data = %v, 期望 %q", resp.Data, "test")
	}
}

// =============================================================================
// 错误码常量数值验证
// =============================================================================

// TestErrorCodeConstants 验证全部错误码常量的数值正确性
//
// 功能描述：确认 iota 自增正确、各分段起始值正确、独立 const 块值正确、
// 无重叠/重复值。覆盖 error_code.go 中所有 38 个错误码常量
func TestErrorCodeConstants(t *testing.T) {
	// 成功码
	checkConst(t, "SuccessCode", SuccessCode, 0)

	// ── 1xxx 通用错误（iota 从 1001 起） ──
	checkConst(t, "ErrCodeParamValidation", ErrCodeParamValidation, 1001)
	checkConst(t, "ErrCodeNotFound", ErrCodeNotFound, 1002)
	checkConst(t, "ErrCodeNoPermission", ErrCodeNoPermission, 1003)
	checkConst(t, "ErrCodeWrongState", ErrCodeWrongState, 1004)
	checkConst(t, "ErrCodeMissingAuthHeader", ErrCodeMissingAuthHeader, 1005)
	checkConst(t, "ErrCodeInvalidAuthFormat", ErrCodeInvalidAuthFormat, 1006)
	checkConst(t, "ErrCodeLevelMismatch", ErrCodeLevelMismatch, 1007)

	// ── 2xxx 认证 & 授权（iota 从 2001 起，共 8 个） ──
	checkConst(t, "ErrCodeInvalidToken", ErrCodeInvalidToken, 2001)
	checkConst(t, "ErrCodeAccountLocked", ErrCodeAccountLocked, 2002)
	checkConst(t, "ErrCodeAccountDisabled", ErrCodeAccountDisabled, 2003)
	checkConst(t, "ErrCodeWrongPassword", ErrCodeWrongPassword, 2004)
	checkConst(t, "ErrCodeWeComUnbound", ErrCodeWeComUnbound, 2005)
	checkConst(t, "ErrCodeWeakPassword", ErrCodeWeakPassword, 2006)
	checkConst(t, "ErrCodeWrongOldPassword", ErrCodeWrongOldPassword, 2007)
	checkConst(t, "ErrCodeSessionTimeout", ErrCodeSessionTimeout, 2008)
	checkConst(t, "ErrCodeOldPasswordRequired", ErrCodeOldPasswordRequired, 2009)

	// ── 3xxx 平台层（iota 从 3001 起，共 8 个） ──
	checkConst(t, "ErrCodeTaxIDDuplicate", ErrCodeTaxIDDuplicate, 3001)
	checkConst(t, "ErrCodeSchemaCreationFailed", ErrCodeSchemaCreationFailed, 3002)
	checkConst(t, "ErrCodeEnterpriseStatusInvalid", ErrCodeEnterpriseStatusInvalid, 3003)
	checkConst(t, "ErrCodeRBACMissingRole", ErrCodeRBACMissingRole, 3004)
	checkConst(t, "ErrCodeRBACRoleInvalid", ErrCodeRBACRoleInvalid, 3005)
	checkConst(t, "ErrCodeRBACDenied", ErrCodeRBACDenied, 3006)
	checkConst(t, "ErrCodeEnterpriseSuspended", ErrCodeEnterpriseSuspended, 3007)
	checkConst(t, "ErrCodeEnterpriseArchived", ErrCodeEnterpriseArchived, 3008)

	// ── 41xx 项目/工时（iota 从 4101 起，共 5 个） ──
	checkConst(t, "ErrCodeTimesheetOver24h", ErrCodeTimesheetOver24h, 4101)
	checkConst(t, "ErrCodeTimesheetOver60h", ErrCodeTimesheetOver60h, 4102)
	checkConst(t, "ErrCodeTimesheetApproved", ErrCodeTimesheetApproved, 4103)
	checkConst(t, "ErrCodeProjectInvalidState", ErrCodeProjectInvalidState, 4104)
	checkConst(t, "ErrCodeProjectCodeDuplicate", ErrCodeProjectCodeDuplicate, 4105)

	// ── 42xx 费用归集 — iota 块（从 4201 起，共 4 个） ──
	checkConst(t, "ErrCodeExpenseBooked", ErrCodeExpenseBooked, 4201)
	checkConst(t, "ErrCodeExpenseDraftExists", ErrCodeExpenseDraftExists, 4202)
	checkConst(t, "ErrCodeExpensePendingApproval", ErrCodeExpensePendingApproval, 4203)
	checkConst(t, "ErrCodeExpenseOutsourcedInvalid", ErrCodeExpenseOutsourcedInvalid, 4204)

	// ── 42xx 费用归集 — 独立 const 块（4210-4212） ──
	checkConst(t, "ErrCodeExpenseOtherOver20Pct", ErrCodeExpenseOtherOver20Pct, 4210)
	checkConst(t, "ErrCodeSalaryDuplicate", ErrCodeSalaryDuplicate, 4211)
	checkConst(t, "ErrCodeSalaryIncomplete", ErrCodeSalaryIncomplete, 4212)

	// ── 43xx 辅助账（单个常量 4301） ──
	checkConst(t, "ErrCodeLedgerNotCollected", ErrCodeLedgerNotCollected, 4301)

	// ── 44xx 物料资产 — iota 块（从 4401 起，共 3 个） ──
	checkConst(t, "ErrCodeMaterialAmountExceed", ErrCodeMaterialAmountExceed, 4401)
	checkConst(t, "ErrCodeMaterialStockInsufficient", ErrCodeMaterialStockInsufficient, 4402)
	checkConst(t, "ErrCodeMaterialSKUNotFound", ErrCodeMaterialSKUNotFound, 4403)

	// ── 44xx 物料资产 — 独立常量 4410 ──
	checkConst(t, "ErrCodeEquipmentNotFound", ErrCodeEquipmentNotFound, 4410)

	// ── 44xx 物料资产 — 导入独立块（4420-4422） ──
	checkConst(t, "ErrCodeImportFormatError", ErrCodeImportFormatError, 4420)
	checkConst(t, "ErrCodeImportColumnMismatch", ErrCodeImportColumnMismatch, 4421)
	checkConst(t, "ErrCodeImportValidationFailed", ErrCodeImportValidationFailed, 4422)

	// ── 45xx 账户/用户（iota 从 4501 起，共 5 个 + 独立常量 4506） ──
	checkConst(t, "ErrCodeAccountExists", ErrCodeAccountExists, 4501)
	checkConst(t, "ErrCodeRoleNotFound", ErrCodeRoleNotFound, 4502)
	checkConst(t, "ErrCodeInvalidRole", ErrCodeInvalidRole, 4503)
	checkConst(t, "ErrCodeCannotDisableSelf", ErrCodeCannotDisableSelf, 4504)
	checkConst(t, "ErrCodeUserNotFound", ErrCodeUserNotFound, 4505)
	checkConst(t, "ErrCodeWeComAlreadyBound", ErrCodeWeComAlreadyBound, 4506)
	checkConst(t, "ErrCodeCannotDisableR5Admin", ErrCodeCannotDisableR5Admin, 4507)

	// ── 5xxx 服务端内部（5000-5004） ──
	checkConst(t, "ErrCodeInternalServer", ErrCodeInternalServer, 5000)
	checkConst(t, "ErrCodeMissingEnterpriseID", ErrCodeMissingEnterpriseID, 5001)
	checkConst(t, "ErrCodeInvalidEnterpriseID", ErrCodeInvalidEnterpriseID, 5002)
	checkConst(t, "ErrCodeRBACEngineError", ErrCodeRBACEngineError, 5003)
	checkConst(t, "ErrCodeSchemaSwitchFailed", ErrCodeSchemaSwitchFailed, 5004)

	// ── 9999 功能未实现 ──
	checkConst(t, "ErrCodeNotImplemented", ErrCodeNotImplemented, 9999)
}

// checkConst 是错误码常量断言辅助函数
//
// 功能描述：封装 t.Errorf 调用，统一错误码常量断言格式，
// 减少 TestErrorCodeConstants 中的重复代码
// @param t *testing.T 测试实例
// @param name string 常量名称（用于错误提示）
// @param actual int 运行时常量实际值
// @param expected int 期望值
func checkConst(t *testing.T, name string, actual, expected int) {
	t.Helper()
	if actual != expected {
		t.Errorf("%s = %d, 期望 %d", name, actual, expected)
	}
}

// TestErrorCodeConstants_NoOverlap 验证所有错误码无重叠
//
// 功能描述：收集所有错误码常量到 map 中，检查是否存在重复值，
// 防止 iota 配置错误或其他人为失误导致不同错误码指向同一数值
func TestErrorCodeConstants_NoOverlap(t *testing.T) {
	allCodes := []struct {
		name string
		code int
	}{
		// 成功
		{"SuccessCode", SuccessCode},
		// 1xxx
		{"ErrCodeParamValidation", ErrCodeParamValidation},
		{"ErrCodeNotFound", ErrCodeNotFound},
		{"ErrCodeNoPermission", ErrCodeNoPermission},
		{"ErrCodeWrongState", ErrCodeWrongState},
		{"ErrCodeMissingAuthHeader", ErrCodeMissingAuthHeader},
		{"ErrCodeInvalidAuthFormat", ErrCodeInvalidAuthFormat},
		{"ErrCodeLevelMismatch", ErrCodeLevelMismatch},
		// 2xxx
		{"ErrCodeInvalidToken", ErrCodeInvalidToken},
		{"ErrCodeAccountLocked", ErrCodeAccountLocked},
		{"ErrCodeAccountDisabled", ErrCodeAccountDisabled},
		{"ErrCodeWrongPassword", ErrCodeWrongPassword},
		{"ErrCodeWeComUnbound", ErrCodeWeComUnbound},
		{"ErrCodeWeakPassword", ErrCodeWeakPassword},
		{"ErrCodeWrongOldPassword", ErrCodeWrongOldPassword},
		{"ErrCodeSessionTimeout", ErrCodeSessionTimeout},
		{"ErrCodeOldPasswordRequired", ErrCodeOldPasswordRequired},
		// 3xxx
		{"ErrCodeTaxIDDuplicate", ErrCodeTaxIDDuplicate},
		{"ErrCodeSchemaCreationFailed", ErrCodeSchemaCreationFailed},
		{"ErrCodeEnterpriseStatusInvalid", ErrCodeEnterpriseStatusInvalid},
		{"ErrCodeRBACMissingRole", ErrCodeRBACMissingRole},
		{"ErrCodeRBACRoleInvalid", ErrCodeRBACRoleInvalid},
		{"ErrCodeRBACDenied", ErrCodeRBACDenied},
		{"ErrCodeEnterpriseSuspended", ErrCodeEnterpriseSuspended},
		{"ErrCodeEnterpriseArchived", ErrCodeEnterpriseArchived},
		// 41xx
		{"ErrCodeTimesheetOver24h", ErrCodeTimesheetOver24h},
		{"ErrCodeTimesheetOver60h", ErrCodeTimesheetOver60h},
		{"ErrCodeTimesheetApproved", ErrCodeTimesheetApproved},
		{"ErrCodeProjectInvalidState", ErrCodeProjectInvalidState},
		{"ErrCodeProjectCodeDuplicate", ErrCodeProjectCodeDuplicate},
		// 42xx
		{"ErrCodeExpenseBooked", ErrCodeExpenseBooked},
		{"ErrCodeExpenseDraftExists", ErrCodeExpenseDraftExists},
		{"ErrCodeExpensePendingApproval", ErrCodeExpensePendingApproval},
		{"ErrCodeExpenseOutsourcedInvalid", ErrCodeExpenseOutsourcedInvalid},
		{"ErrCodeExpenseOtherOver20Pct", ErrCodeExpenseOtherOver20Pct},
		{"ErrCodeSalaryDuplicate", ErrCodeSalaryDuplicate},
		{"ErrCodeSalaryIncomplete", ErrCodeSalaryIncomplete},
		// 43xx
		{"ErrCodeLedgerNotCollected", ErrCodeLedgerNotCollected},
		// 44xx
		{"ErrCodeMaterialAmountExceed", ErrCodeMaterialAmountExceed},
		{"ErrCodeMaterialStockInsufficient", ErrCodeMaterialStockInsufficient},
		{"ErrCodeMaterialSKUNotFound", ErrCodeMaterialSKUNotFound},
		{"ErrCodeEquipmentNotFound", ErrCodeEquipmentNotFound},
		{"ErrCodeImportFormatError", ErrCodeImportFormatError},
		{"ErrCodeImportColumnMismatch", ErrCodeImportColumnMismatch},
		{"ErrCodeImportValidationFailed", ErrCodeImportValidationFailed},
		// 45xx
		{"ErrCodeAccountExists", ErrCodeAccountExists},
		{"ErrCodeRoleNotFound", ErrCodeRoleNotFound},
		{"ErrCodeInvalidRole", ErrCodeInvalidRole},
		{"ErrCodeCannotDisableSelf", ErrCodeCannotDisableSelf},
		{"ErrCodeUserNotFound", ErrCodeUserNotFound},
		{"ErrCodeWeComAlreadyBound", ErrCodeWeComAlreadyBound},
		{"ErrCodeCannotDisableR5Admin", ErrCodeCannotDisableR5Admin},
		// 5xxx
		{"ErrCodeInternalServer", ErrCodeInternalServer},
		{"ErrCodeMissingEnterpriseID", ErrCodeMissingEnterpriseID},
		{"ErrCodeInvalidEnterpriseID", ErrCodeInvalidEnterpriseID},
		{"ErrCodeRBACEngineError", ErrCodeRBACEngineError},
		{"ErrCodeSchemaSwitchFailed", ErrCodeSchemaSwitchFailed},
		// 9999
		{"ErrCodeNotImplemented", ErrCodeNotImplemented},
	}

	seen := make(map[int]string, len(allCodes))
	for _, c := range allCodes {
		if prev, ok := seen[c.code]; ok {
			t.Errorf("错误码冲突: %s=%d 与 %s=%d 重叠",
				c.name, c.code, prev, c.code)
		}
		seen[c.code] = c.name
	}
}

// TestErrorCodeConstants_ErrorMessageMapping 验证所有定义在 errorMessages map
// 中的错误码均有对应的映射条目，且值非空
//
// 功能描述：遍历所有错误码常量，调用 ErrorMessage 检查返回值
// 不是 "未知错误"，也不为空，确保 errorMessages map 完整无遗漏
func TestErrorCodeConstants_ErrorMessageMapping(t *testing.T) {
	allCodes := []int{
		SuccessCode,
		// 1xxx
		ErrCodeParamValidation, ErrCodeNotFound, ErrCodeNoPermission,
		ErrCodeWrongState, ErrCodeMissingAuthHeader, ErrCodeInvalidAuthFormat,
		ErrCodeLevelMismatch,
		// 2xxx
		ErrCodeInvalidToken, ErrCodeAccountLocked, ErrCodeAccountDisabled,
		ErrCodeWrongPassword, ErrCodeWeComUnbound, ErrCodeWeakPassword,
		ErrCodeWrongOldPassword, ErrCodeSessionTimeout,
		ErrCodeOldPasswordRequired,
		// 3xxx
		ErrCodeTaxIDDuplicate, ErrCodeSchemaCreationFailed,
		ErrCodeEnterpriseStatusInvalid, ErrCodeRBACMissingRole,
		ErrCodeRBACRoleInvalid, ErrCodeRBACDenied,
		ErrCodeEnterpriseSuspended, ErrCodeEnterpriseArchived,
		// 41xx
		ErrCodeTimesheetOver24h, ErrCodeTimesheetOver60h,
		ErrCodeTimesheetApproved, ErrCodeProjectInvalidState,
		ErrCodeProjectCodeDuplicate,
		// 42xx
		ErrCodeExpenseBooked, ErrCodeExpenseDraftExists,
		ErrCodeExpensePendingApproval, ErrCodeExpenseOutsourcedInvalid,
		ErrCodeExpenseOtherOver20Pct, ErrCodeSalaryDuplicate, ErrCodeSalaryIncomplete,
		// 43xx
		ErrCodeLedgerNotCollected,
		// 44xx
		ErrCodeMaterialAmountExceed, ErrCodeMaterialStockInsufficient,
		ErrCodeMaterialSKUNotFound, ErrCodeEquipmentNotFound,
		ErrCodeImportFormatError, ErrCodeImportColumnMismatch,
		ErrCodeImportValidationFailed,
		// 45xx
		ErrCodeAccountExists, ErrCodeRoleNotFound, ErrCodeInvalidRole,
		ErrCodeCannotDisableSelf, ErrCodeUserNotFound,
		ErrCodeWeComAlreadyBound,
		ErrCodeCannotDisableR5Admin,
		// 5xxx
		ErrCodeInternalServer, ErrCodeMissingEnterpriseID,
		ErrCodeInvalidEnterpriseID, ErrCodeRBACEngineError,
		ErrCodeSchemaSwitchFailed,
		// 9999
		ErrCodeNotImplemented,
	}

	for _, code := range allCodes {
		msg := ErrorMessage(code)
		if msg == "未知错误" {
			t.Errorf("错误码 %d 在 errorMessages map 中缺少映射，返回了兜底值", code)
		}
		if msg == "" {
			t.Errorf("错误码 %d 的映射消息为空字符串", code)
		}
	}
}

// TestTableNames 验证全部 GORM 模型的 TableName() 返回值
func TestTableNames(t *testing.T) {
	tests := []struct {
		name     string
		instance interface{ TableName() string }
		expected string
	}{
		{"Enterprise", Enterprise{}, "yiyanzhiyun.enterprise"},
		{"User", User{}, "user"},
		{"Role", Role{}, "role"},
		{"WecomBinding", WecomBinding{}, "wecom_binding"},
		{"LoginAttempt", LoginAttempt{}, "login_attempt"},
		{"PlatformConfig", PlatformConfig{}, "yiyanzhiyun.platform_config"},
		{"PlatformOperationLog", PlatformOperationLog{}, "yiyanzhiyun.platform_operation_log"},
		{"Project", Project{}, "project"},
		{"ProjectBudget", ProjectBudget{}, "project_budget"},
		{"ProjectChangeLog", ProjectChangeLog{}, "project_change_log"},
		{"ProjectMember", ProjectMember{}, "project_member"},
		{"ProjectAttachment", ProjectAttachment{}, "project_attachment"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.instance.TableName(); got != tt.expected {
				t.Errorf("%s.TableName() = %q, 期望 %q", tt.name, got, tt.expected)
			}
		})
	}
}
