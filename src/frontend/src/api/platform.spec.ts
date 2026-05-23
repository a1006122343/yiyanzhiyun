/**
 * platform.ts API 模块单元测试
 *
 * 功能描述：测试平台监控、企业列表、企业详情、入驻、状态变更、平台配置等 API 函数
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { m } = vi.hoisted(() => {
  const mockGet = vi.fn()
  const mockPost = vi.fn()
  const mockPut = vi.fn()

  return {
    m: {
      mockGet,
      mockPost,
      mockPut,
    },
  }
})

// ========== 模块级 mock：替换 @/utils/request 的 get/post/put 导出 ==========
vi.mock('@/utils/request', () => ({
  get: m.mockGet,
  post: m.mockPost,
  put: m.mockPut,
}))

// ========== 导入被测模块（使用 mock 后的 get/post/put） ==========
import {
  GetPlatformMonitor,
  GetEnterprises,
  GetEnterprise,
  CreateEnterprise,
  UpdateEnterpriseStatus,
  UpdatePlatformConfig,
} from '@/api/platform'
import type {
  PlatformMonitor,
  EnterpriseDetail,
  EnterpriseListResponse,
  OnboardRequest,
  OnboardResponse,
  UpdateStatusRequest,
  PlatformConfig,
} from '@/api/platform'

/** 构造标准企业列表响应（EnterpriseListResponse = PageData<Enterprise>） */
function makeEnterpriseListResponse(
  overrides?: Partial<EnterpriseListResponse>
): EnterpriseListResponse {
  return {
    list: [
      {
        enterpriseId: 'ent-001',
        name: '测试企业A',
        taxId: 'TAX001',
        industry: '信息技术',
        status: 'active',
        hostedConsultantId: null,
        createdAt: '2026-01-01 00:00:00',
        expiredAt: null,
      },
      {
        enterpriseId: 'ent-002',
        name: '测试企业B',
        taxId: 'TAX002',
        industry: '制造业',
        status: 'suspended',
        hostedConsultantId: 'host-001',
        createdAt: '2026-02-01 00:00:00',
        expiredAt: '2027-01-01 00:00:00',
      },
    ],
    total: 2,
    page: 1,
    pageSize: 10,
    ...overrides,
  }
}

/** 构造标准企业详情 */
function makeEnterpriseDetail(overrides?: Partial<EnterpriseDetail>): EnterpriseDetail {
  return {
    enterpriseId: 'ent-001',
    name: '测试企业',
    taxId: 'TAX001',
    industry: '信息技术',
    status: 'active',
    createdAt: '2026-01-01 00:00:00',
    expiredAt: '2026-12-31 00:00:00',
    activeUsers: 10,
    dataRows: 1000,
    apiCalls30d: 500,
    ...overrides,
  }
}

/** 构造标准平台监控数据 */
function makePlatformMonitor(overrides?: Partial<PlatformMonitor>): PlatformMonitor {
  return {
    totalEnterprises: 100,
    activeEnterprises: 85,
    totalUsers: 5000,
    apiCallsToday: 12000,
    avgResponseMs: 45,
    ...overrides,
  }
}

/** 构造标准入驻请求体 */
function makeOnboardRequest(overrides?: Partial<OnboardRequest>): OnboardRequest {
  return {
    name: '新企业',
    taxId: 'TAXNEW001',
    industry: '金融',
    expiredAt: '2027-06-30 00:00:00',
    ...overrides,
  }
}

/** 构造标准入驻响应体 */
function makeOnboardResponse(overrides?: Partial<OnboardResponse>): OnboardResponse {
  return {
    enterpriseId: 'ent-new-001',
    adminAccount: 'admin_newenterprise',
    adminPassword: 'P@ssw0rd123!',
    ...overrides,
  }
}

/** 构造标准状态变更请求体 */
function makeUpdateStatusRequest(overrides?: Partial<UpdateStatusRequest>): UpdateStatusRequest {
  return {
    status: 'suspended',
    reason: '违规行为',
    ...overrides,
  }
}

/** 构造标准平台配置 */
function makePlatformConfig(overrides?: Partial<PlatformConfig>): PlatformConfig {
  return {
    logLevel: 'info',
    ...overrides,
  }
}

describe('platform API 模块', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  // ==================== GetPlatformMonitor 测试 ====================
  describe('GetPlatformMonitor — 查询平台监控数据', () => {
    /**
     * TC-PA-01 GetPlatformMonitor 调用 get 并传入 '/platform/monitor'，返回正确的 PlatformMonitor
     * 覆盖：P1 主路径 — 无参数调用 get，返回值正确传递
     * 等价类/边界值：正常监控指标（包含所有5个字段）
     */
    it('TC-PA-01 正常返回监控数据', async () => {
      const mockData = makePlatformMonitor()
      m.mockGet.mockResolvedValue(mockData)

      const result = await GetPlatformMonitor()

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/monitor')
      expect(result).toEqual(mockData)
      // 验证返回对象包含所有 PlatformMonitor 字段
      expect(typeof result.totalEnterprises).toBe('number')
      expect(typeof result.activeEnterprises).toBe('number')
      expect(typeof result.totalUsers).toBe('number')
      expect(typeof result.apiCallsToday).toBe('number')
      expect(typeof result.avgResponseMs).toBe('number')
    })

    /**
     * TC-PA-02 get 返回 reject（后端服务不可达），GetPlatformMonitor 向上传播错误
     * 覆盖：P2 异常路径 — 底层 get 抛出异常时的错误传播
     * 等价类：网络异常/服务端错误
     */
    it('TC-PA-02 API错误时抛出异常', async () => {
      const serverError = new Error('Request failed with status code 500')
      m.mockGet.mockRejectedValue(serverError)

      await expect(GetPlatformMonitor()).rejects.toThrow('500')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/monitor')
    })
  })

  // ==================== GetEnterprises 测试 ====================
  describe('GetEnterprises — 分页查询企业列表', () => {
    /**
     * TC-PA-03 仅传必填参数（page, page_size），get 返回分页列表
     * 覆盖：P1 主路径 — 必填参数传递，返回值正确
     * 等价类：有效分页参数（仅必填）
     */
    it('TC-PA-03 正常返回分页列表（仅必填参数）', async () => {
      const mockData = makeEnterpriseListResponse()
      m.mockGet.mockResolvedValue(mockData)

      const result = await GetEnterprises({ page: 1, page_size: 10 })

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/enterprises', {
        params: { page: 1, page_size: 10 },
      })
      expect(result).toEqual(mockData)
      // 验证 PageData 结构
      expect(Array.isArray(result.list)).toBe(true)
      expect(result.list.length).toBe(2)
      expect(typeof result.total).toBe('number')
      expect(typeof result.page).toBe('number')
      expect(typeof result.pageSize).toBe('number')
      // 验证 list 内 Enterprise 字段
      const firstItem = result.list[0]
      expect(typeof firstItem.enterpriseId).toBe('string')
      expect(typeof firstItem.name).toBe('string')
      expect(typeof firstItem.taxId).toBe('string')
      expect(typeof firstItem.industry).toBe('string')
      expect(typeof firstItem.status).toBe('string')
    })

    /**
     * TC-PA-04 传递全部查询参数（含可选字段 status、keyword），验证 get 含完整 params
     * 覆盖：P1 主路径 — 包含全部可选参数，params 对象完整性验证
     * 等价类：全参数查询
     */
    it('TC-PA-04 正确传递全部查询参数（page, page_size, status, keyword）', async () => {
      const mockData = makeEnterpriseListResponse({
        list: [{
          enterpriseId: 'ent-001',
          name: '关键词企业',
          taxId: 'TAX001',
          industry: '信息技术',
          status: 'active',
          hostedConsultantId: null,
          createdAt: '2026-01-01 00:00:00',
          expiredAt: null,
        }],
        total: 1,
        page: 2,
        pageSize: 20,
      })
      m.mockGet.mockResolvedValue(mockData)

      const params = { page: 2, page_size: 20, status: 'active', keyword: '关键词' }
      const result = await GetEnterprises(params)

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/enterprises', { params })
      // 验证 params 每个字段都正确传递
      const callArg = m.mockGet.mock.calls[0][1] as { params: Record<string, unknown> }
      expect(callArg.params.page).toBe(2)
      expect(callArg.params.page_size).toBe(20)
      expect(callArg.params.status).toBe('active')
      expect(callArg.params.keyword).toBe('关键词')
      expect(result).toEqual(mockData)
    })

    /**
     * TC-PA-05 get 返回 reject（如后端 503），GetEnterprises 向上传播错误
     * 覆盖：P2 异常路径 — 底层 get 抛出异常时的错误传播
     * 等价类：服务不可用
     */
    it('TC-PA-05 API错误时抛出异常', async () => {
      const serviceError = new Error('Request failed with status code 503')
      m.mockGet.mockRejectedValue(serviceError)

      await expect(
        GetEnterprises({ page: 1, page_size: 10 })
      ).rejects.toThrow('503')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== GetEnterprise 测试 ====================
  describe('GetEnterprise — 查询企业详情', () => {
    /**
     * TC-PA-06 传入企业 ID，get 返回含运营数据的 EnterpriseDetail
     * 覆盖：P1 主路径 — ID 正确拼接到 URL，返回值包含运营数据
     * 等价类：有效企业 ID
     */
    it('TC-PA-06 正常返回企业详情', async () => {
      const mockData = makeEnterpriseDetail()
      m.mockGet.mockResolvedValue(mockData)

      const result = await GetEnterprise('ent-001')

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/enterprises/ent-001')
      expect(result).toEqual(mockData)
      // 验证 EnterpriseDetail 包含运营数据字段
      expect(typeof result.activeUsers).toBe('number')
      expect(typeof result.dataRows).toBe('number')
      expect(typeof result.apiCalls30d).toBe('number')
    })

    /**
     * TC-PA-07 get 返回 reject（含 404 和其他错误），GetEnterprise 向上传播错误
     * 覆盖：P2 异常路径 — 404 企业不存在 + 500 服务端错误 两个子分支
     * 等价类：无效企业 ID（404）、服务端错误（500）
     */
    it('TC-PA-07 API错误时抛出异常（含404和其他错误）', async () => {
      // 子用例：404 企业不存在
      const notFoundError = new Error('Request failed with status code 404')
      m.mockGet.mockRejectedValue(notFoundError)

      await expect(GetEnterprise('non-existent')).rejects.toThrow('404')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/platform/enterprises/non-existent')

      vi.clearAllMocks()

      // 子用例：500 服务端错误
      const serverError = new Error('Request failed with status code 500')
      m.mockGet.mockRejectedValue(serverError)

      await expect(GetEnterprise('ent-001')).rejects.toThrow('500')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== CreateEnterprise 测试 ====================
  describe('CreateEnterprise — 入驻新企业', () => {
    /**
     * TC-PA-08 传入入驻请求体，post 返回管理员账号密码凭证
     * 覆盖：P1 主路径 — post 传入 URL + data，返回 OnboardResponse
     * 等价类：有效入驻信息（含企业名、税号、行业）
     */
    it('TC-PA-08 正常返回入驻凭证', async () => {
      const requestBody = makeOnboardRequest()
      const mockResponse = makeOnboardResponse()
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await CreateEnterprise(requestBody)

      expect(m.mockPost).toHaveBeenCalledTimes(1)
      expect(m.mockPost).toHaveBeenCalledWith('/platform/enterprises', requestBody)
      expect(result).toEqual(mockResponse)
      // 验证 OnboardResponse 含关键凭证字段
      expect(typeof result.enterpriseId).toBe('string')
      expect(typeof result.adminAccount).toBe('string')
      expect(typeof result.adminPassword).toBe('string')
    })

    /**
     * TC-PA-09 post 返回 reject（税号重复，业务错误），CreateEnterprise 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（税号重复）
     * 等价类：无效入驻信息（重复税号）
     */
    it('TC-PA-09 税号重复时抛出异常', async () => {
      const duplicateError = new Error('税号已存在')
      m.mockPost.mockRejectedValue(duplicateError)
      const requestBody = makeOnboardRequest({ taxId: 'TAX001' })

      await expect(CreateEnterprise(requestBody)).rejects.toThrow('税号已存在')
      expect(m.mockPost).toHaveBeenCalledTimes(1)
      expect(m.mockPost).toHaveBeenCalledWith('/platform/enterprises', requestBody)
    })
  })

  // ==================== UpdateEnterpriseStatus 测试 ====================
  describe('UpdateEnterpriseStatus — 变更企业状态', () => {
    /**
     * TC-PA-10 传入企业 ID + 状态变更请求，put 返回 null（无业务数据仅代表成功）
     * 覆盖：P1 主路径 — put 传入 URL + data，返回 null
     * 等价类/边界值：有效状态变更（active → suspended）
     */
    it('TC-PA-10 正常调用返回null', async () => {
      m.mockPut.mockResolvedValue(null)
      const requestBody = makeUpdateStatusRequest({ status: 'suspended' })

      const result = await UpdateEnterpriseStatus('ent-001', requestBody)

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/platform/enterprises/ent-001/status', requestBody)
      expect(result).toBeNull()
    })

    /**
     * TC-PA-11 put 返回 reject（状态机违规，如 archived→active），UpdateEnterpriseStatus 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（状态机违规）
     * 等价类：非法状态转换（archived→active）
     */
    it('TC-PA-11 状态机违规时抛出异常', async () => {
      const invalidTransitionError = new Error('不允许的状态转换：archived → active')
      m.mockPut.mockRejectedValue(invalidTransitionError)
      const requestBody = makeUpdateStatusRequest({ status: 'active' })

      await expect(
        UpdateEnterpriseStatus('ent-archived', requestBody)
      ).rejects.toThrow('不允许的状态转换')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith(
        '/platform/enterprises/ent-archived/status',
        { status: 'active', reason: '违规行为' }
      )
    })
  })

  // ==================== UpdatePlatformConfig 测试 ====================
  describe('UpdatePlatformConfig — 更新平台配置', () => {
    /**
     * TC-PA-12 传入 logLevel 配置，put 返回当前生效配置
     * 覆盖：P1 主路径 — put 传入 URL + data，返回 PlatformConfig
     * 等价类：有效日志级别（debug / info / warn / error）
     */
    it('TC-PA-12 正常返回配置', async () => {
      const mockConfig = makePlatformConfig({ logLevel: 'debug' })
      m.mockPut.mockResolvedValue(mockConfig)

      const result = await UpdatePlatformConfig({ logLevel: 'debug' })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/platform/config', { logLevel: 'debug' })
      expect(result).toEqual(mockConfig)
      expect(typeof result.logLevel).toBe('string')
    })

    /**
     * TC-PA-13 put 返回 reject（无效日志级别），UpdatePlatformConfig 向上传播错误
     * 覆盖：P2 异常路径 — 参数校验失败（无效 logLevel 值）
     * 等价类/边界值：无效等价类（非法日志级别字符串）
     */
    it('TC-PA-13 无效日志级别时抛出异常', async () => {
      const invalidLogLevelError = new Error('无效的日志级别：verbose')
      m.mockPut.mockRejectedValue(invalidLogLevelError)

      await expect(
        UpdatePlatformConfig({ logLevel: 'verbose' })
      ).rejects.toThrow('无效的日志级别')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/platform/config', { logLevel: 'verbose' })
    })
  })
})
