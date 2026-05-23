// Handler 辅助函数 & HealthCheck 单元测试
//
// 功能描述：覆盖 handler.go 三个辅助函数（Success / Error / NotImplemented）
// 与 health.go HealthCheck 处理器
// 作者：易研智云团队
// 测试方法：
//
//	白盒 — 控制流图路径覆盖（每个函数单路径）
//	黑盒 — 等价类划分 + 边界值分析（nil / 各类型 data、多种 HTTP 状态码、空消息等）
package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/model"
)

// setupHandlerTest 初始化 Gin 测试模式并创建测试 Context
func setupHandlerTest(method, path string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, nil)
	return c, w
}

// =============================================================================
// NotImplemented 测试
// =============================================================================

// TestNotImplemented 验证返回 200 + 错误码 9999 + "功能尚未实现"
func TestNotImplemented(t *testing.T) {
	c, w := setupHandlerTest("GET", "/test")
	NotImplemented(c)

	if w.Code != http.StatusOK {
		t.Errorf("HTTP 状态码 = %d, 期望 %d", w.Code, http.StatusOK)
	}

	var resp model.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if resp.Code != model.ErrCodeNotImplemented {
		t.Errorf("code = %d, 期望 %d", resp.Code, model.ErrCodeNotImplemented)
	}
	if resp.Message != "功能尚未实现" {
		t.Errorf("message = %q, 期望 %q", resp.Message, "功能尚未实现")
	}
	if resp.Data != nil {
		t.Errorf("data = %v, 期望 nil", resp.Data)
	}
}

// =============================================================================
// Success 测试
// =============================================================================

func TestSuccess(t *testing.T) {
	tests := []struct {
		name string
		data interface{}
	}{
		{"data=nil", nil},
		{"data=string", "hello"},
		{"data=int", 42},
		{"data=struct", struct {
			Name string `json:"name"`
		}{Name: "test"}},
		{"data=map", map[string]interface{}{"key": "value"}},
		{"data=slice", []int{1, 2, 3}},
		{"data=bool", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, w := setupHandlerTest("GET", "/test")
			Success(c, tt.data)

			if w.Code != http.StatusOK {
				t.Errorf("HTTP 状态码 = %d, 期望 %d", w.Code, http.StatusOK)
			}

			var resp model.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("JSON 解析失败: %v", err)
			}
			if resp.Code != model.SuccessCode {
				t.Errorf("code = %d, 期望 %d", resp.Code, model.SuccessCode)
			}
			if resp.Message != "成功" {
				t.Errorf("message = %q, 期望 %q", resp.Message, "成功")
			}

			if tt.data == nil {
				if resp.Data != nil {
					t.Errorf("data 应为 nil, 实际 %v", resp.Data)
				}
			}
		})
	}
}

// =============================================================================
// Error 测试
// =============================================================================

func TestError(t *testing.T) {
	tests := []struct {
		name       string
		httpStatus int
		code       int
		message    string
	}{
		{"400-参数校验", http.StatusBadRequest, model.ErrCodeParamValidation, "参数校验失败"},
		{"401-未认证", http.StatusUnauthorized, model.ErrCodeInvalidToken, "Token 无效或已过期"},
		{"403-无权限", http.StatusForbidden, model.ErrCodeNoPermission, "无权限操作"},
		{"404-资源不存在", http.StatusNotFound, model.ErrCodeNotFound, "资源不存在"},
		{"500-内部错误", http.StatusInternalServerError, model.ErrCodeInternalServer, "服务器内部错误"},
		{"边界-空消息", http.StatusBadRequest, 1001, ""},
		{"边界-200状态码", http.StatusOK, 0, "自定义信息"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, w := setupHandlerTest("GET", "/test")
			Error(c, tt.httpStatus, tt.code, tt.message)

			if w.Code != tt.httpStatus {
				t.Errorf("HTTP 状态码 = %d, 期望 %d", w.Code, tt.httpStatus)
			}

			var resp model.Response
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("JSON 解析失败: %v", err)
			}
			if resp.Code != tt.code {
				t.Errorf("code = %d, 期望 %d", resp.Code, tt.code)
			}
			if resp.Message != tt.message {
				t.Errorf("message = %q, 期望 %q", resp.Message, tt.message)
			}
			if resp.Data != nil {
				t.Errorf("data = %v, 期望 nil", resp.Data)
			}
		})
	}
}

// =============================================================================
// HealthCheck 测试
// =============================================================================

// TestHealthCheck 验证返回 200 + 统一响应格式 { code:0, message:"成功", data:{status,service} }
func TestHealthCheck(t *testing.T) {
	c, w := setupHandlerTest("GET", "/health")
	HealthCheck(c)

	if w.Code != http.StatusOK {
		t.Errorf("HTTP 状态码 = %d, 期望 %d", w.Code, http.StatusOK)
	}

	var resp model.Response
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON 解析失败: %v", err)
	}
	if resp.Code != model.SuccessCode {
		t.Errorf("code = %d, 期望 %d", resp.Code, model.SuccessCode)
	}
	if resp.Message != "成功" {
		t.Errorf("message = %q, 期望 %q", resp.Message, "成功")
	}

	data, ok := resp.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("data 类型断言失败，实际类型: %T", resp.Data)
	}
	if data["status"] != "ok" {
		t.Errorf("data.status = %q, 期望 %q", data["status"], "ok")
	}
	if data["service"] != "yiyan-backend" {
		t.Errorf("data.service = %q, 期望 %q", data["service"], "yiyan-backend")
	}
}
