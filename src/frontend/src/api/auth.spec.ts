/**
 * auth.ts API 模块单元测试
 *
 * 功能描述：测试登录、企微登录、修改密码 API 函数
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { m } = vi.hoisted(() => {
  const mockPost = vi.fn()
  const mockPut = vi.fn()

  return {
    m: {
      mockPost,
      mockPut,
    },
  }
})

// ========== 模块级 mock：替换 @/utils/request 的 post/put 导出 ==========
vi.mock('@/utils/request', () => ({
  post: m.mockPost,
  put: m.mockPut,
}))

// ========== 导入被测模块（使用 mock 后的 post/put） ==========
import { login, loginWeCom, changePassword } from '@/api/auth'
import type { LoginResponse } from '@/api/auth'

describe('auth API 模块', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  // ==================== login 测试 ====================
  describe('login — 账号密码登录', () => {
    /**
     * TC01 login 调用 post 并传入正确参数
     * 覆盖：P1 主路径 — 参数正确传递到 post 方法，返回值正确传递
     */
    it('TC01 调用post并传入正确参数', async () => {
      const mockResponse: LoginResponse = {
        token: 'jwt-token-123',
        userId: 'user-001',
        name: '测试用户',
        role: 'admin',
        level: 'platform',
        enterpriseId: 'ent-001',
        needChangePassword: false,
      }
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await login({ account: 'testuser', password: 'pass123', enterpriseId: 'test-enterprise' })

      expect(m.mockPost).toHaveBeenCalledTimes(1)
      expect(m.mockPost).toHaveBeenCalledWith('/auth/login', {
        account: 'testuser',
        password: 'pass123',
        enterpriseId: 'test-enterprise',
      })
      expect(result).toEqual(mockResponse)
    })

    /**
     * TC02 验证 enterpriseId 参数正确传递到请求体
     * 覆盖：P1 参数完整性 — 确认 login 请求体包含 enterpriseId 字段
     */
    it('TC02 验证enterpriseId参数正确传递到请求体', async () => {
      const mockResponse: LoginResponse = {
        token: 'jwt-ent-test',
        userId: 'user-ent',
        name: '企业用户',
        role: 'admin',
        level: 'platform',
        enterpriseId: 'ent-specific',
        needChangePassword: false,
      }
      m.mockPost.mockResolvedValue(mockResponse)

      await login({ account: 'admin', password: 'secret', enterpriseId: 'ent-specific' })

      expect(m.mockPost).toHaveBeenCalledWith('/auth/login', {
        account: 'admin',
        password: 'secret',
        enterpriseId: 'ent-specific',
      })
    })

    /**
     * TC04 返回值类型符合 LoginResponse 结构
     * 覆盖：类型验证 — Promise<LoginResponse> 各字段类型正确
     */
    it('TC04 返回值类型符合LoginResponse', async () => {
      const mockResponse: LoginResponse = {
        token: 'token-type-test',
        userId: 'user-type',
        name: '类型测试',
        role: 'user',
        level: 'tenant',
        enterpriseId: null,
        needChangePassword: true,
      }
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await login({ account: 'typeuser', password: 'typepass', enterpriseId: 'type-ent' })

      // 验证返回对象包含所有 LoginResponse 字段且类型正确
      expect(typeof result.token).toBe('string')
      expect(typeof result.userId).toBe('string')
      expect(typeof result.name).toBe('string')
      expect(typeof result.role).toBe('string')
      expect(['platform', 'tenant']).toContain(result.level)
      expect(typeof result.needChangePassword).toBe('boolean')
      // enterpriseId 可为 string 或 null
      expect(result.enterpriseId === null || typeof result.enterpriseId === 'string').toBe(true)
    })
  })

  // ==================== loginWeCom 测试 ====================
  describe('loginWeCom — 企业微信扫码登录', () => {
    /**
     * TC02 loginWeCom 调用 post 并传入 code
     * 覆盖：P1 主路径 — code 参数正确包装为 {code} 对象并传递
     */
    it('TC02 调用post并传入code', async () => {
      const mockResponse: LoginResponse = {
        token: 'wecom-jwt-token',
        userId: 'wecom-user-001',
        name: '企微用户',
        role: 'user',
        level: 'tenant',
        enterpriseId: 'ent-002',
        needChangePassword: false,
      }
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await loginWeCom('wx-code-123')

      expect(m.mockPost).toHaveBeenCalledTimes(1)
      expect(m.mockPost).toHaveBeenCalledWith('/auth/login/wecom', {
        code: 'wx-code-123',
      })
      expect(result).toEqual(mockResponse)
    })
  })

  // ==================== changePassword 测试 ====================
  describe('changePassword — 修改密码', () => {
    /**
     * TC03 changePassword 调用 put 并传入正确参数
     * 覆盖：P1 主路径 — 参数正确传递到 put 方法
     */
    it('TC03 调用put并传入正确参数', async () => {
      m.mockPut.mockResolvedValue(undefined)

      const result = await changePassword({
        oldPassword: 'old-pass-123',
        newPassword: 'new-pass-456',
      })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/auth/password', {
        oldPassword: 'old-pass-123',
        newPassword: 'new-pass-456',
      })
      expect(result).toBeUndefined()
    })

    /**
     * TC05 changePassword 返回 Promise<void>（不返回数据）
     * 覆盖：类型验证 — put<void> 调用后返回 undefined
     */
    it('TC05 返回Promise<void>', async () => {
      m.mockPut.mockResolvedValue(undefined)

      const result = await changePassword({
        oldPassword: 'any-old',
        newPassword: 'any-new',
      })

      // 验证 void 返回（undefined）
      expect(result).toBeUndefined()
      expect(m.mockPut).toHaveBeenCalledTimes(1)
    })
  })
})
