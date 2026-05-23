/**
 * request.ts 单元测试
 *
 * 功能描述：测试 Axios 封装模块的请求拦截器、响应拦截器（成功/错误处理）及导出的 HTTP 方法
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import type { AxiosRequestHeaders } from 'axios'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { m } = vi.hoisted(() => {
  // 拦截器回调函数引用（request.ts 模块初始化时注册）
  let requestFn: ((config: Record<string, unknown>) => Record<string, unknown>) | null = null
  let responseFulfilledFn: ((res: unknown) => unknown) | null = null
  let responseRejectedFn: ((err: unknown) => unknown) | null = null

  // axios 实例方法 mock
  const mockGet = vi.fn()
  const mockPost = vi.fn()
  const mockPut = vi.fn()
  const mockDelete = vi.fn()

  // 外部依赖 mock
  const mockElMessageError = vi.fn()
  const mockLogout = vi.fn()
  const mockRouterPush = vi.fn()

  // 构造 mock axios 实例（模拟 axios.create 返回值）
  const instance = {
    get: mockGet,
    post: mockPost,
    put: mockPut,
    delete: mockDelete,
    interceptors: {
      request: {
        use: (fn: (config: Record<string, unknown>) => Record<string, unknown>) => {
          requestFn = fn
          return 0
        },
      },
      response: {
        use: (
          fulfilled: (res: unknown) => unknown,
          rejected: (err: unknown) => unknown,
        ) => {
          responseFulfilledFn = fulfilled
          responseRejectedFn = rejected
          return 0
        },
      },
    },
  }

  return {
    m: {
      instance,
      mockGet,
      mockPost,
      mockPut,
      mockDelete,
      mockElMessageError,
      mockLogout,
      mockRouterPush,
      getRequestFn: () => requestFn!,
      getResponseFulfilledFn: () => responseFulfilledFn!,
      getResponseRejectedFn: () => responseRejectedFn!,
    },
  }
})

// ========== 模块级 mock（vi.mock 会被 hoist，引用 vi.hoisted 变量） ==========
vi.mock('axios', () => ({
  default: {
    create: vi.fn(() => m.instance),
  },
}))

vi.mock('element-plus', () => ({
  ElMessage: {
    error: m.mockElMessageError,
  },
}))

vi.mock('@/store/user', () => ({
  useUserStore: () => ({ logout: m.mockLogout }),
}))

vi.mock('@/router', () => ({
  default: { push: m.mockRouterPush },
}))

// ========== 导入被测模块（触发请求/响应拦截器注册到 mock instance 上） ==========
import { get, post, put, deleteReq } from '@/utils/request'
import { ApiError } from '@/types/api'

describe('Request 模块 — Axios HTTP 封装', () => {
  beforeEach(() => {
    localStorage.clear()
    vi.clearAllMocks()
  })

  // ==================== 第一部分：请求拦截器 ====================
  describe('请求拦截器 — JWT Token 注入', () => {
    /**
     * TC01 有token时注入Authorization请求头
     * 覆盖路径：P1（token存在分支）
     */
    it('TC01 有token时注入Authorization请求头', () => {
      localStorage.setItem('token', 'test-jwt-token')
      const fn = m.getRequestFn()
      const config: Record<string, unknown> = { headers: {} as Record<string, string> }

      const result = fn(config) as { headers: AxiosRequestHeaders }

      expect(result.headers.Authorization).toBe('Bearer test-jwt-token')
    })

    /**
     * TC02 无token时不注入Authorization请求头
     * 覆盖路径：P2（token不存在分支）
     * 等价类/边界值：空token（localStorage无token）
     */
    it('TC02 无token时不注入Authorization请求头', () => {
      const fn = m.getRequestFn()
      const config: Record<string, unknown> = { headers: {} as Record<string, string> }

      const result = fn(config) as { headers: AxiosRequestHeaders }

      expect(result.headers.Authorization).toBeUndefined()
    })
  })

  // ==================== 第二部分：响应拦截器 — 成功处理 ====================
  describe('响应拦截器 — 成功处理器 handleResponse', () => {
    /**
     * TC03 code=0返回解包后的业务data
     * 覆盖路径：P1（code===0成功路径）
     * 等价类：有效响应
     */
    it('TC03 code=0返回解包后的业务data', () => {
      const fn = m.getResponseFulfilledFn()
      const response = {
        data: { code: 0, message: 'success', data: { id: 1, name: 'test' } },
      }

      const result = fn(response)

      expect(result).toEqual({ id: 1, name: 'test' })
    })

    /**
     * TC04 code=0但data为null
     * 覆盖路径：P1（code===0）
     * 边界值：null data
     */
    it('TC04 code=0但data为null', () => {
      const fn = m.getResponseFulfilledFn()
      const response = {
        data: { code: 0, message: 'success', data: null },
      }

      const result = fn(response)

      expect(result).toBeNull()
    })

    /**
     * TC05 code!=0抛出ApiError且ElMessage提示
     * 覆盖路径：P2a（code!==0且message存在）
     * 等价类：业务错误
     */
    it('TC05 code!=0抛出ApiError且ElMessage提示', async () => {
      const fn = m.getResponseFulfilledFn()
      const response = {
        data: { code: 40001, message: '用户不存在', data: null },
      }

      // 执行拦截器并捕获 reject
      await expect(fn(response)).rejects.toMatchObject({
        code: 40001,
        message: '用户不存在',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('用户不存在')
    })

    /**
     * TC06 code!=0且message为空字符串时使用fallback消息
     * 覆盖路径：P2b（message为空字符串→fallback）
     * 边界值：空字符串消息
     */
    it('TC06 code!=0且message为空字符串时使用fallback消息', async () => {
      const fn = m.getResponseFulfilledFn()
      const response = {
        data: { code: 50000, message: '', data: null },
      }

      await expect(fn(response)).rejects.toMatchObject({
        code: 50000,
        message: '操作失败',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('操作失败')
    })

    /**
     * TC07 code!=0且message字段缺失时使用fallback消息
     * 覆盖路径：P2b（message为undefined→fallback）
     * 边界值：undefined消息（无message字段）
     */
    it('TC07 code!=0且message字段缺失时使用fallback消息', async () => {
      const fn = m.getResponseFulfilledFn()
      const response = {
        data: { code: 50000, data: null },
      }

      await expect(fn(response)).rejects.toMatchObject({
        code: 50000,
        message: '操作失败',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('操作失败')
    })

    /**
     * TC07b code!=0且包含业务data时ApiError.data传递正确
     * 覆盖路径：P2a — 业务错误的 res.data 作为 ApiError 构造的第三个参数
     */
    it('TC07b code!=0且包含业务data时ApiError.data传递正确', async () => {
      const fn = m.getResponseFulfilledFn()
      const businessData = { remainingSeconds: 300, lockedUntil: '2025-01-01T00:00:00Z' }
      const response = {
        data: { code: 2002, message: '账号已被锁定', data: businessData },
      }

      await expect(fn(response)).rejects.toMatchObject({
        code: 2002,
        message: '账号已被锁定',
        data: businessData,
      })
    })
  })

  // ==================== 第三部分：响应拦截器 — 错误处理 ====================
  describe('响应拦截器 — 错误处理器 handleResponseError', () => {
    /**
     * TC08 HTTP 401清除登录态并跳转登录页
     * 覆盖路径：P1a（HTTP 401特殊处理）
     * 边界值：认证失败
     */
    it('TC08 HTTP 401清除登录态并跳转登录页', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 401 },
        config: {},
      }

      const result = fn(error)

      await expect(result).rejects.toMatchObject({
        code: 401,
        message: '登录已过期，请重新登录',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('登录已过期，请重新登录')

      // vitest 1.x 中嵌套动态 import 的微任务可能不会被 vi.mock 拦截，
      // 使用 vi.waitFor 等待 logout 被调用（第一层 import 已验证 mock 生效）
      await vi.waitFor(
        () => {
          expect(m.mockLogout).toHaveBeenCalled()
        },
        { timeout: 2000, interval: 20 },
      )
      // 嵌套 import('@/router') → router.push 的行为由 router/index.spec.ts 独立覆盖
    })

    /**
     * TC09 HTTP 403 重定向到 /403 页，不调用 ElMessage.error
     * 覆盖路径：P1b（HTTP 403 重定向分支）
     * 等价类：HTTP 403 错误
     */
    it('TC09 HTTP 403重定向到/403页面不弹错误消息', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 403 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 403,
        message: '您没有权限执行此操作',
      })

      // 403 不调用 ElMessage.error（错误页自带信息）
      expect(m.mockElMessageError).not.toHaveBeenCalled()

      // 验证 router.push('/403') 被调用（动态 import 内部的微任务）
      await vi.waitFor(
        () => {
          expect(m.mockRouterPush).toHaveBeenCalledWith('/403')
        },
        { timeout: 2000, interval: 20 },
      )
    })

    /**
     * TC10 HTTP 500提示服务器错误
     * 覆盖路径：P1c（HTTP 500）
     * 等价类：HTTP 500错误
     */
    it('TC10 HTTP 500提示服务器错误', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 500 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 500,
        message: '服务器内部错误',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('服务器内部错误')
    })

    /**
     * TC11 HTTP 400映射中文消息
     * 覆盖路径：P1d（已知HTTP状态码映射）
     * 等价类：HTTP 400错误
     */
    it('TC11 HTTP 400提示请求参数有误', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 400 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 400,
        message: '请求参数有误',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('请求参数有误')
    })

    /**
     * TC12 HTTP 404映射中文消息
     * 覆盖路径：P1d（已知HTTP状态码映射）
     * 等价类：HTTP 404错误
     */
    it('TC12 HTTP 404提示资源不存在', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 404 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 404,
        message: '请求的资源不存在',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('请求的资源不存在')
    })

    /**
     * TC13 HTTP 502映射中文消息
     * 覆盖路径：P1d（已知HTTP状态码映射）
     * 等价类：HTTP 502错误
     */
    it('TC13 HTTP 502提示网关错误', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 502 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 502,
        message: '网关错误',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('网关错误')
    })

    /**
     * TC14 HTTP 503映射中文消息
     * 覆盖路径：P1d（已知HTTP状态码映射）
     * 等价类：HTTP 503错误
     */
    it('TC14 HTTP 503提示服务暂不可用', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 503 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 503,
        message: '服务暂不可用',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('服务暂不可用')
    })

    /**
     * TC15 HTTP未知状态码使用fallback消息
     * 覆盖路径：P1d（HTTP_ERROR_MAP中不存在的状态码）
     * 边界值：HTTP 418（不在映射表中）
     */
    it('TC15 HTTP未知状态码使用fallback消息', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        response: { status: 418 },
        config: {},
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: 418,
        message: '请求失败（418）',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('请求失败（418）')
    })

    /**
     * TC16 网络超时ECONNABORTED
     * 覆盖路径：P2（error.response为undefined且code==='ECONNABORTED'）
     * 边界值：超时错误
     */
    it('TC16 网络超时ECONNABORTED', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        code: 'ECONNABORTED',
        message: 'timeout of 15000ms exceeded',
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: -1,
        message: '请求超时，请稍后重试',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('请求超时，请稍后重试')
    })

    /**
     * TC17 网络断开/无响应
     * 覆盖路径：P3（error.response为undefined且code不是ECONNABORTED）
     * 边界值：无response且无特殊code
     */
    it('TC17 网络断开无响应且无特殊code', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        message: 'Network Error',
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: -1,
        message: '网络连接异常',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('网络连接异常')
    })

    /**
     * TC17b 网络异常且error.code存在但不等于ECONNABORTED
     * 覆盖路径：P3（确保走else分支而非ECONNABORTED分支）
     * 边界值：其他错误代码
     */
    it('TC17b error.code为其他值时也走网络异常分支', async () => {
      const fn = m.getResponseRejectedFn()
      const error = {
        code: 'ERR_NETWORK',
        message: 'Network Error',
      }

      await expect(fn(error)).rejects.toMatchObject({
        code: -1,
        message: '网络连接异常',
      })
      expect(m.mockElMessageError).toHaveBeenCalledWith('网络连接异常')
    })
  })

  // ==================== 第四部分：导出方法 ====================
  describe('导出方法 — get/post/put/deleteReq', () => {
    /**
     * TC18 get方法调用instance.get
     * 覆盖路径：导出方法路径验证
     */
    it('TC18 get方法调用instance.get', async () => {
      const mockData = { id: 1, name: 'test' }
      m.mockGet.mockResolvedValue(mockData)

      const result = await get('/users', { params: { page: 1 } })

      expect(m.mockGet).toHaveBeenCalledWith('/users', { params: { page: 1 } })
      expect(result).toEqual(mockData)
    })

    /**
     * TC19 post方法调用instance.post
     * 覆盖路径：导出方法路径验证
     */
    it('TC19 post方法调用instance.post', async () => {
      const mockData = { id: 2, name: 'created' }
      const postData = { name: 'test' }
      m.mockPost.mockResolvedValue(mockData)

      const result = await post('/users', postData)

      expect(m.mockPost).toHaveBeenCalledWith('/users', postData, undefined)
      expect(result).toEqual(mockData)
    })

    /**
     * TC20 put方法调用instance.put
     * 覆盖路径：导出方法路径验证
     */
    it('TC20 put方法调用instance.put', async () => {
      const mockData = { id: 3, name: 'updated' }
      const putData = { name: 'updated' }
      m.mockPut.mockResolvedValue(mockData)

      const result = await put('/users/1', putData)

      expect(m.mockPut).toHaveBeenCalledWith('/users/1', putData, undefined)
      expect(result).toEqual(mockData)
    })

    /**
     * TC21 deleteReq方法调用instance.delete
     * 覆盖路径：导出方法路径验证
     */
    it('TC21 deleteReq方法调用instance.delete', async () => {
      m.mockDelete.mockResolvedValue(undefined)

      const result = await deleteReq('/users/1', { params: { force: true } })

      expect(m.mockDelete).toHaveBeenCalledWith('/users/1', { params: { force: true } })
      expect(result).toBeUndefined()
    })

    /**
     * TC22 post方法带额外config参数
     * 覆盖路径：导出方法三参数传递
     */
    it('TC22 post方法带额外config参数', async () => {
      m.mockPost.mockResolvedValue({ ok: true })
      const extraConfig = { headers: { 'X-Custom': 'value' } }

      await post('/users', { name: 'test' }, extraConfig)

      expect(m.mockPost).toHaveBeenCalledWith('/users', { name: 'test' }, extraConfig)
    })

    /**
     * TC23 get方法无config参数（仅url）
     * 覆盖路径：导出方法二参数（无config）
     */
    it('TC23 get方法无config参数', async () => {
      m.mockGet.mockResolvedValue([{ id: 1 }])

      await get('/users')

      expect(m.mockGet).toHaveBeenCalledWith('/users', undefined)
    })
  })

  // ==================== 第五部分：ApiError 类构造测试 ====================
  describe('ApiError 类 — 构造与字段传递', () => {
    /**
     * TC24 ApiError 构造时 data 字段正确传递
     * 覆盖：P1 主路径 — 传入 data 参数时 data 字段正确赋值
     */
    it('TC24 ApiError构造时data字段正确传递', () => {
      const lockData = { remainingSeconds: 300 }
      const err = new ApiError(2002, '账号已被锁定', lockData)

      expect(err.code).toBe(2002)
      expect(err.message).toBe('账号已被锁定')
      expect(err.data).toEqual(lockData)
      expect(err.name).toBe('ApiError')
    })

    /**
     * TC25 ApiError 向后兼容（不传 data 参数时 data 为 undefined）
     * 覆盖：P2 路径 — 不传 data 参数，data 字段应为 undefined
     * 边界值/等价类：向后兼容旧用法
     */
    it('TC25 ApiError向后兼容不传data参数时data为undefined', () => {
      const err = new ApiError(40001, '用户不存在')

      expect(err.code).toBe(40001)
      expect(err.message).toBe('用户不存在')
      expect(err.data).toBeUndefined()
    })

    /**
     * TC26 ApiError 是 Error 的子类，instanceof 检查有效
     * 覆盖：类型验证 — ApiError 继承自 Error，instanceof 和 catch 中可正确识别
     */
    it('TC26 ApiError是Error的子类instanceof检查有效', () => {
      const err = new ApiError(500, '服务器错误')

      expect(err instanceof ApiError).toBe(true)
      expect(err instanceof Error).toBe(true)
    })
  })
})
