/**
 * health.ts API 模块单元测试
 *
 * 功能描述：测试健康检查 API 函数
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { m } = vi.hoisted(() => {
  const mockGet = vi.fn()

  return {
    m: {
      mockGet,
    },
  }
})

// ========== 模块级 mock：替换 @/utils/request 的 get 导出 ==========
vi.mock('@/utils/request', () => ({
  get: m.mockGet,
}))

// ========== 导入被测模块（使用 mock 后的 get） ==========
import { checkHealth } from '@/api/health'
import type { HealthResponse } from '@/api/health'

describe('health API 模块', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  // ==================== checkHealth 测试 ====================
  describe('checkHealth — 健康检查', () => {
    /**
     * TC01 checkHealth 调用 get 并传入 '/health'，返回正确的 HealthResponse
     * 覆盖：P1 主路径 — 参数正确传递到 get 方法，返回值正确传递
     */
    it('TC01 调用get并传入/health，验证返回正确的HealthResponse', async () => {
      const mockResponse: HealthResponse = {
        status: 'ok',
        service: 'yiyan-api',
      }
      m.mockGet.mockResolvedValue(mockResponse)

      const result = await checkHealth()

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/health')
      expect(result).toEqual(mockResponse)
    })

    /**
     * TC02 返回值类型符合 HealthResponse（status 和 service 都是 string）
     * 覆盖：类型验证 — Promise<HealthResponse> 各字段类型正确
     */
    it('TC02 返回值类型符合HealthResponse（status和service都是string）', async () => {
      const mockResponse: HealthResponse = {
        status: 'degraded',
        service: 'yiyan-api-v2',
      }
      m.mockGet.mockResolvedValue(mockResponse)

      const result = await checkHealth()

      // 验证返回对象包含所有 HealthResponse 字段且类型正确
      expect(typeof result.status).toBe('string')
      expect(typeof result.service).toBe('string')
      // 验证字段值正确传回
      expect(result.status).toBe('degraded')
      expect(result.service).toBe('yiyan-api-v2')
    })

    /**
     * TC03 get 返回 reject（网络错误/后端不可达），checkHealth 向上传播错误
     * 覆盖：P2 异常路径 — 底层 get 抛出异常时的错误传播
     * 等价类/边界值：网络异常
     */
    it('TC03 get返回reject时checkHealth向上传播错误', async () => {
      const networkError = new Error('Network Error')
      m.mockGet.mockRejectedValue(networkError)

      await expect(checkHealth()).rejects.toThrow('Network Error')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/health')
    })

    /**
     * TC04 get 返回 HTTP 错误（如 500 后端返回错误响应），checkHealth 向上传播错误
     * 覆盖：P2 异常路径 — 底层 get 返回业务错误时的错误传播
     * 等价类：服务端错误
     */
    it('TC04 get返回HTTP错误时checkHealth向上传播reject', async () => {
      const httpError = new Error('Request failed with status code 500')
      m.mockGet.mockRejectedValue(httpError)

      await expect(checkHealth()).rejects.toThrow('500')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
    })

    /**
     * TC05 边界值空对象 — get 返回空对象时 checkHealth 正常返回，不崩溃
     * 覆盖：边界值 — 后端返回异常但未抛错的空数据
     * 等价类：空对象返回值
     */
    it('TC05 边界值空对象正常返回不崩溃', async () => {
      const emptyResponse = {} as HealthResponse
      m.mockGet.mockResolvedValue(emptyResponse)

      const result = await checkHealth()

      expect(result).toEqual(emptyResponse)
      expect(result.status).toBeUndefined()
      expect(result.service).toBeUndefined()
    })
  })
})
