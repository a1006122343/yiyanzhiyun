// 健康检查集成测试
//
// 功能描述：通过手动构造 Gin 引擎并注册健康检查路由，验证端到端行为
// 作者：易研智云团队
// 测试方法：三明治集成测试 — 上层用 httptest 驱动，目标层（handler）使用真实实现
package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"yiyan-backend/internal/model"
)

// setupIntegrationRouter 创建集成测试用 Gin 引擎并注册健康检查路由
//
// 功能描述：手动创建 Gin 引擎（不导入 router 包，避免循环依赖），
// 仅注册 /api/v1/health 路由，供集成测试使用。
// @return *gin.Engine 含健康检查路由的引擎实例
func setupIntegrationRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/v1/health", HealthCheck)
	r.HEAD("/api/v1/health", HealthCheck)
	return r
}

// TestHealthCheckIntegration 健康检查集成测试
//
// 功能描述：通过 httptest 发送真实 HTTP 请求到手动构造的 Gin 引擎，
// 验证健康检查端点的统一响应格式和边界行为。
// 测试用例：
//
//	TC-I01 — GET 正常请求返回 200 + 统一格式
//	TC-I02 — HEAD 请求边界值（也应返回 200）
//	TC-I03 — 未知路径返回 404
func TestHealthCheckIntegration(t *testing.T) {
	r := setupIntegrationRouter()

	// TC-I01: GET 正常请求返回 200 + code=0 + data.status="ok" + data.service="yiyan-backend"
	t.Run("TC-I01-GET正常请求", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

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
	})

	// TC-I02: HEAD 请求边界值（Gin 自动匹配 GET 路由处理函数，也应返回 200）
	t.Run("TC-I02-HEAD边界值", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("HEAD", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("HEAD 请求期望状态码 200，实际 %d", w.Code)
		}
	})

	// TC-I03: 未知路径返回 404
	t.Run("TC-I03-未知路径404", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/api/v1/nonexistent", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("未知路径期望状态码 404，实际 %d", w.Code)
		}
	})

	// TC-I04: POST 方法边界值 — 健康检查路由仅注册 GET/HEAD，POST 返回 404/405
	t.Run("TC-I04-POST边界值", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		// Gin 未注册 POST 路由时返回 404 或 405（取决于 Gin 版本）
		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST 请求期望状态码 404/405，实际 %d", w.Code)
		}
	})

	// TC-I05: PUT 方法边界值 — 同理应返回 404/405
	t.Run("TC-I05-PUT边界值", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("PUT", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("PUT 请求期望状态码 404/405，实际 %d", w.Code)
		}
	})

	// TC-I06: DELETE 方法边界值 — 同理应返回 404/405
	t.Run("TC-I06-DELETE边界值", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("DELETE", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("DELETE 请求期望状态码 404/405，实际 %d", w.Code)
		}
	})

	// TC-I07: OPTIONS 预检请求边界值 — 虽未显式注册，CORS 中间件会处理；此处裸引擎返回 404
	t.Run("TC-I07-OPTIONS边界值", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("OPTIONS", "/api/v1/health", nil)
		r.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("OPTIONS 请求期望状态码 404/405，实际 %d", w.Code)
		}
	})
}
