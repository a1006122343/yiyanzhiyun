// 平台服务工具函数单元测试
//
// 功能描述：覆盖 DateTime 的 MarshalJSON/UnmarshalJSON 和 generatePassword 等工具函数。
// 这些函数不依赖数据库，可直接测试。
//
// 作者：易研智云团队
// 测试方法：
//
//	黑盒 — 等价类划分 + 边界值分析（有效/无效等价类、空值、边界值）
package service

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// =============================================================================
// TestDateTimeMarshalJSON — DateTime MarshalJSON
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                  | 输入                          | 预期输出              |
// |----------|----------------------|------------------------------|----------------------|
// | TC-DM01  | 零值时间输出null       | DateTime{Time: time.Time{}}  | "null"              |
// | TC-DM02  | 正常时间格式化输出      | 2025-06-15 10:30:00          | "2025-06-15 10:30:00" |
// | TC-DM03  | 午夜时间                | 2025-01-01 00:00:00          | "2025-01-01 00:00:00" |

func TestDateTimeMarshalJSON(t *testing.T) {
	t.Run("TC-DM01-零值时间输出null", func(t *testing.T) {
		dt := DateTime{Time: time.Time{}}
		data, err := dt.MarshalJSON()
		require.NoError(t, err)
		assert.Equal(t, "null", string(data))
	})

	t.Run("TC-DM02-正常时间格式化输出", func(t *testing.T) {
		tm := time.Date(2025, 6, 15, 10, 30, 0, 0, time.Local)
		dt := DateTime{Time: tm}
		data, err := dt.MarshalJSON()
		require.NoError(t, err)
		assert.Equal(t, `"2025-06-15 10:30:00"`, string(data))
	})

	t.Run("TC-DM03-午夜时间", func(t *testing.T) {
		tm := time.Date(2025, 1, 1, 0, 0, 0, 0, time.Local)
		dt := DateTime{Time: tm}
		data, err := dt.MarshalJSON()
		require.NoError(t, err)
		assert.Equal(t, `"2025-01-01 00:00:00"`, string(data))
	})
}

// =============================================================================
// TestDateTimeUnmarshalJSON — DateTime UnmarshalJSON
// =============================================================================
//
// 测试用例表：
//
// | 编号     | 名称                       | 输入                            | 预期结果         |
// |----------|---------------------------|--------------------------------|-----------------|
// | TC-DU01  | 正常解析日期时间格式         | "2025-06-15 10:30:00"           | 解析成功         |
// | TC-DU02  | 解析RFC3339格式             | "2025-06-15T10:30:00Z"          | 解析成功         |
// | TC-DU03  | 空字符串解析为默认值          | ""                              | 零值、无错误     |
// | TC-DU04  | null字符串解析为默认值        | "null"                          | 零值、无错误     |
// | TC-DU05  | 无效格式返回错误              | "2025/06/15"                    | 返回错误         |

func TestDateTimeUnmarshalJSON(t *testing.T) {
	t.Run("TC-DU01-正常解析日期时间格式", func(t *testing.T) {
		var dt DateTime
		err := dt.UnmarshalJSON([]byte(`"2025-06-15 10:30:00"`))
		require.NoError(t, err)
		expected := time.Date(2025, 6, 15, 10, 30, 0, 0, time.Local)
		assert.True(t, dt.Time.Equal(expected), "expected %v, got %v", expected, dt.Time)
	})

	t.Run("TC-DU02-解析RFC3339格式", func(t *testing.T) {
		var dt DateTime
		err := dt.UnmarshalJSON([]byte(`"2025-06-15T10:30:00Z"`))
		require.NoError(t, err)
		assert.False(t, dt.IsZero(), "解析后不应为零值")
	})

	t.Run("TC-DU03-空字符串解析为默认值", func(t *testing.T) {
		var dt DateTime
		err := dt.UnmarshalJSON([]byte(`""`))
		require.NoError(t, err)
		assert.True(t, dt.IsZero(), "空字符串应解析为零值")
	})

	t.Run("TC-DU04-null字符串解析为默认值", func(t *testing.T) {
		var dt DateTime
		err := dt.UnmarshalJSON([]byte(`"null"`))
		require.NoError(t, err)
		assert.True(t, dt.IsZero(), "null应解析为零值")
	})

	t.Run("TC-DU05-无效格式返回错误", func(t *testing.T) {
		var dt DateTime
		err := dt.UnmarshalJSON([]byte(`"2025/06/15"`))
		assert.Error(t, err)
		assert.True(t, dt.IsZero(), "无效格式应保持零值")
	})

	// TC-DU06: DateTime 在 JSON 结构体中的应用（端到端验证）
	t.Run("TC-DU06-JSON结构体编解码往返", func(t *testing.T) {
		type testStruct struct {
			Name      string    `json:"name"`
			ExpiredAt *DateTime `json:"expiredAt,omitempty"`
		}

		original := testStruct{
			Name: "测试企业",
			ExpiredAt: &DateTime{
				Time: time.Date(2026, 12, 31, 23, 59, 59, 0, time.Local),
			},
		}

		data, err := json.Marshal(original)
		require.NoError(t, err)

		var decoded testStruct
		err = json.Unmarshal(data, &decoded)
		require.NoError(t, err)

		assert.Equal(t, "测试企业", decoded.Name)
		require.NotNil(t, decoded.ExpiredAt)
		assert.True(t, decoded.ExpiredAt.Time.Equal(original.ExpiredAt.Time),
			"expected %v, got %v", original.ExpiredAt.Time, decoded.ExpiredAt.Time)
	})

	// TC-DU07: ExpiredAt 为 nil 时的编解码
	t.Run("TC-DU07-ExpiredAt为nil编解码", func(t *testing.T) {
		type testStruct struct {
			Name      string    `json:"name"`
			ExpiredAt *DateTime `json:"expiredAt,omitempty"`
		}

		original := testStruct{
			Name:      "测试企业",
			ExpiredAt: nil,
		}

		data, err := json.Marshal(original)
		require.NoError(t, err)

		var decoded testStruct
		err = json.Unmarshal(data, &decoded)
		require.NoError(t, err)

		assert.Equal(t, "测试企业", decoded.Name)
		assert.Nil(t, decoded.ExpiredAt)
	})
}
