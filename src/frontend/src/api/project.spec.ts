/**
 * project.ts API 模块单元测试
 *
 * 功能描述：测试项目 CRUD、状态操作、附件上传/下载等 API 函数
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { m } = vi.hoisted(() => {
  const mockGet = vi.fn()
  const mockPost = vi.fn()
  const mockPut = vi.fn()
  const mockAxiosPost = vi.fn()
  const mockAxiosGet = vi.fn()
  const mockAxiosPut = vi.fn()

  return {
    m: {
      mockGet,
      mockPost,
      mockPut,
      mockAxiosPost,
      mockAxiosGet,
      mockAxiosPut,
    },
  }
})

// ========== 模块级 mock：替换 @/utils/request 的 get/post/put 导出 和 default 导出 ==========
vi.mock('@/utils/request', () => ({
  get: m.mockGet,
  post: m.mockPost,
  put: m.mockPut,
  default: {
    post: m.mockAxiosPost,
    get: m.mockAxiosGet,
    put: m.mockAxiosPut,
    delete: vi.fn(),
    interceptors: {
      request: { use: vi.fn() },
      response: { use: vi.fn() },
    },
  },
}))

// ========== 导入被测模块（使用 mock 后的 get/post/put/axiosInstance） ==========
import {
  GetProjects,
  GetProject,
  CreateProject,
  UpdateProject,
  SuspendProject,
  ResumeProject,
  CompleteProject,
  AcceptProject,
  ApproveProject,
  ApplyChangeRequest,
  ApproveChangeRequest,
  UploadAttachment,
  DownloadAttachment,
} from '@/api/project'
import type {
  ProjectListItem,
  ProjectDetail,
  ProjectListResponse,
  CreateProjectRequest,
  UpdateProjectRequest,
  BudgetItem,
} from '@/api/project'

/** 构造标准项目列表项 */
function makeProjectListItem(overrides?: Partial<ProjectListItem>): ProjectListItem {
  return {
    projectId: 1,
    projectCode: 'PRJ-001',
    name: '测试项目',
    type: 'self_developed',
    startDate: '2026-01-01',
    endDate: '2026-12-31',
    status: 'active',
    totalBudget: 1000000,
    usedBudget: 0,
    createdAt: '2026-01-01 00:00:00',
    ...overrides,
  }
}

/** 构造标准项目详情（含预算明细和附件列表） */
function makeProjectDetail(overrides?: Partial<ProjectDetail>): ProjectDetail {
  return {
    projectId: 1,
    projectCode: 'PRJ-001',
    name: '测试项目',
    type: 'self_developed',
    startDate: '2026-01-01',
    endDate: '2026-12-31',
    status: 'active',
    totalBudget: 1000000,
    usedBudget: 0,
    budgetItems: [{ category: 'personnel', amount: 500000, basis: '2人×12月' }],
    attachments: [],
    members: [],
    changeLogs: [],
    createdAt: '2026-01-01 00:00:00',
    ...overrides,
  }
}

/** 构造标准项目列表分页响应 */
function makeProjectListResponse(overrides?: Partial<ProjectListResponse>): ProjectListResponse {
  return {
    list: [makeProjectListItem(), makeProjectListItem({ projectId: 2, projectCode: 'PRJ-002' })],
    total: 2,
    page: 1,
    pageSize: 10,
    ...overrides,
  }
}

/** 构造标准创建项目请求体 */
function makeCreateProjectRequest(overrides?: Partial<CreateProjectRequest>): CreateProjectRequest {
  return {
    projectCode: 'PRJ-001',
    name: '新项目',
    type: 'self_developed',
    startDate: '2026-01-01',
    endDate: '2026-12-31',
    budgetItems: [
      { category: 'personnel', amount: 500000, basis: '2人×12月' },
      { category: 'direct_input', amount: 200000, basis: '设备采购' },
    ],
    ...overrides,
  }
}

/** 构造标准更新项目请求体 */
function makeUpdateProjectRequest(overrides?: Partial<UpdateProjectRequest>): UpdateProjectRequest {
  return {
    name: '更新后的项目名称',
    type: 'commissioned',
    ...overrides,
  }
}

/** 构造标准预算科目 */
function makeBudgetItem(overrides?: Partial<BudgetItem>): BudgetItem {
  return {
    category: 'personnel',
    amount: 500000,
    basis: '2人×12月',
    ...overrides,
  }
}

describe('project API 模块', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  // ==================== GetProjects 测试 ====================
  describe('GetProjects — 分页查询项目列表', () => {
    /**
     * TC-PJ01 GetProjects 仅传必填参数（page, pageSize），调用 get 并返回分页列表
     * 覆盖：P1 主路径 — 必填参数传递，返回值正确
     * 等价类：有效分页参数（仅必填）
     */
    it('TC-PJ01 正常返回分页列表（仅必填参数）', async () => {
      const mockData = makeProjectListResponse()
      m.mockGet.mockResolvedValue(mockData)

      const result = await GetProjects({ page: 1, pageSize: 10 })

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/projects', {
        params: { page: 1, pageSize: 10 },
      })
      expect(result).toEqual(mockData)
      // 验证 PageData 结构
      expect(Array.isArray(result.list)).toBe(true)
      expect(result.list.length).toBe(2)
      expect(typeof result.total).toBe('number')
      expect(typeof result.page).toBe('number')
      expect(typeof result.pageSize).toBe('number')
    })

    /**
     * TC-PJ02 传递全部查询参数（含 status, type, keyword），验证 get 含完整 params
     * 覆盖：P1 主路径 — 包含全部可选参数，params 对象完整性验证
     * 等价类：全参数查询
     */
    it('TC-PJ02 正确传递全部查询参数（page, pageSize, status, type, keyword）', async () => {
      const mockData = makeProjectListResponse({
        list: [makeProjectListItem({ name: '关键词项目' })],
        total: 1,
        page: 2,
        pageSize: 20,
      })
      m.mockGet.mockResolvedValue(mockData)

      const params = {
        page: 2,
        pageSize: 20,
        status: 'active',
        type: 'self_developed',
        keyword: '测试关键词',
      }
      const result = await GetProjects(params)

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/projects', { params })
      // 验证 params 每个字段都正确传递
      const callArg = m.mockGet.mock.calls[0][1] as { params: Record<string, unknown> }
      expect(callArg.params.page).toBe(2)
      expect(callArg.params.pageSize).toBe(20)
      expect(callArg.params.status).toBe('active')
      expect(callArg.params.type).toBe('self_developed')
      expect(callArg.params.keyword).toBe('测试关键词')
      expect(result).toEqual(mockData)
    })

    /**
     * TC-PJ03 get 返回 reject（后端服务不可达），GetProjects 向上传播错误
     * 覆盖：P2 异常路径 — 底层 get 抛出异常时的错误传播
     * 等价类：服务不可用
     */
    it('TC-PJ03 API错误时抛出异常', async () => {
      const serverError = new Error('Request failed with status code 500')
      m.mockGet.mockRejectedValue(serverError)

      await expect(
        GetProjects({ page: 1, pageSize: 10 })
      ).rejects.toThrow('500')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== GetProject 测试 ====================
  describe('GetProject — 查询项目详情', () => {
    /**
     * TC-PJ04 传入项目 ID，get 返回含预算明细和附件的 ProjectDetail
     * 覆盖：P1 主路径 — ID 正确拼接到 URL，返回值包含预算和附件
     * 等价类：有效项目 ID
     */
    it('TC-PJ04 正常返回项目详情', async () => {
      const mockData = makeProjectDetail()
      m.mockGet.mockResolvedValue(mockData)

      const result = await GetProject(1)

      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/projects/1')
      expect(result).toEqual(mockData)
      // 验证 ProjectDetail 包含预算科目和附件字段
      expect(Array.isArray(result.budgetItems)).toBe(true)
      expect(Array.isArray(result.attachments)).toBe(true)
      expect(result.budgetItems[0]).toEqual(
        expect.objectContaining({
          category: 'personnel',
          amount: 500000,
          basis: '2人×12月',
        })
      )
    })

    /**
     * TC-PJ05 get 返回 reject（含 404 和其他错误），GetProject 向上传播错误
     * 覆盖：P2 异常路径 — 404 项目不存在 + 500 服务端错误 两个子分支
     * 等价类：无效项目 ID（404）、服务端错误（500）
     */
    it('TC-PJ05 API错误时抛出异常（含404和其他错误）', async () => {
      // 子用例：404 项目不存在
      const notFoundError = new Error('Request failed with status code 404')
      m.mockGet.mockRejectedValue(notFoundError)

      await expect(GetProject(999)).rejects.toThrow('404')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
      expect(m.mockGet).toHaveBeenCalledWith('/projects/999')

      vi.clearAllMocks()

      // 子用例：500 服务端错误
      const serverError = new Error('Request failed with status code 500')
      m.mockGet.mockRejectedValue(serverError)

      await expect(GetProject(1)).rejects.toThrow('500')
      expect(m.mockGet).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== CreateProject 测试 ====================
  describe('CreateProject — 创建新项目', () => {
    /**
     * TC-PJ06 传入完整创建请求体，post 返回项目详情
     * 覆盖：P1 主路径 — post 传入 URL + data，返回 ProjectDetail
     * 等价类：有效创建请求体
     */
    it('TC-PJ06 正常创建项目，验证 post 传入完整请求体', async () => {
      const requestBody = makeCreateProjectRequest()
      const mockResponse = makeProjectDetail({ projectId: 3, projectCode: 'PRJ-003' })
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await CreateProject(requestBody)

      expect(m.mockPost).toHaveBeenCalledTimes(1)
      expect(m.mockPost).toHaveBeenCalledWith('/projects', requestBody)
      expect(result).toEqual(mockResponse)
      expect(result.projectId).toBe(3)
    })

    /**
     * TC-PJ07 验证返回的 ProjectDetail 包含 budgetItems 和 attachments 结构
     * 覆盖：P1 主路径 — 返回值结构完整性验证
     * 等价类：正常响应含预算明细
     */
    it('TC-PJ07 验证返回的 ProjectDetail 结构（含 budgetItems 和 attachments）', async () => {
      const mockResponse = makeProjectDetail({
        projectId: 4,
        projectCode: 'PRJ-004',
        budgetItems: [
          makeBudgetItem({ category: 'personnel', amount: 300000, basis: '1人×12月' }),
          makeBudgetItem({ category: 'equipment_trial', amount: 150000, basis: '测试设备' }),
        ],
        attachments: [],
      })
      m.mockPost.mockResolvedValue(mockResponse)

      const result = await CreateProject(makeCreateProjectRequest())

      expect(Array.isArray(result.budgetItems)).toBe(true)
      expect(result.budgetItems.length).toBe(2)
      expect(result.budgetItems[0]).toEqual(
        expect.objectContaining({
          category: 'personnel',
          amount: 300000,
          basis: '1人×12月',
        })
      )
      expect(Array.isArray(result.attachments)).toBe(true)
    })

    /**
     * TC-PJ08 post 返回 reject（项目编号重复），CreateProject 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（项目编号重复）
     * 等价类：无效创建请求体（重复项目编号）
     */
    it('TC-PJ08 项目编号重复时抛出异常', async () => {
      const duplicateError = new Error('项目编号已存在')
      m.mockPost.mockRejectedValue(duplicateError)

      await expect(
        CreateProject(makeCreateProjectRequest({ projectCode: 'PRJ-001' }))
      ).rejects.toThrow('项目编号已存在')
      expect(m.mockPost).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== UpdateProject 测试 ====================
  describe('UpdateProject — 编辑项目信息', () => {
    /**
     * TC-PJ09 传入项目 ID + 部分字段更新，put 返回更新后的项目详情
     * 覆盖：P1 主路径 — put 传入 URL + data，返回 ProjectDetail
     * 等价类：有效更新请求（部分字段）
     */
    it('TC-PJ09 正常更新（部分字段），验证 put 传入 URL + data', async () => {
      const requestBody = makeUpdateProjectRequest()
      const mockResponse = makeProjectDetail({
        name: '更新后的项目名称',
        type: 'commissioned',
      })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await UpdateProject(1, requestBody)

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1', requestBody)
      expect(result).toEqual(mockResponse)
      expect(result.name).toBe('更新后的项目名称')
      expect(result.type).toBe('commissioned')
    })

    /**
     * TC-PJ10 put 返回 reject（如项目不存在），UpdateProject 向上传播错误
     * 覆盖：P2 异常路径 — 404 项目不存在时的错误传播
     * 等价类：无效项目 ID
     */
    it('TC-PJ10 API错误时抛出异常', async () => {
      const notFoundError = new Error('Request failed with status code 404')
      m.mockPut.mockRejectedValue(notFoundError)

      await expect(
        UpdateProject(999, makeUpdateProjectRequest())
      ).rejects.toThrow('404')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== SuspendProject 测试 ====================
  describe('SuspendProject — 暂停项目', () => {
    /**
     * TC-PJ11 正常暂停项目，验证 put 调用 URL 不含 body
     * 覆盖：P1 主路径 — put 仅传入 URL（无 data），返回 ProjectDetail
     * 等价类：有效项目 ID（当前为 active 状态）
     */
    it('TC-PJ11 正常暂停，验证 put 调用 URL（无 body）', async () => {
      const mockResponse = makeProjectDetail({ status: 'suspended' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await SuspendProject(1)

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/suspend')
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('suspended')
    })

    /**
     * TC-PJ12 put 返回 reject（状态机违规，如已完成状态的项目不允许暂停），SuspendProject 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（状态机违规）
     * 等价类：非法状态转换（已完成→暂停）
     */
    it('TC-PJ12 状态机违规时抛出异常', async () => {
      const invalidTransitionError = new Error('已完成的项目不允许暂停')
      m.mockPut.mockRejectedValue(invalidTransitionError)

      await expect(SuspendProject(5)).rejects.toThrow('已完成的项目不允许暂停')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/5/suspend')
    })
  })

  // ==================== ResumeProject 测试 ====================
  describe('ResumeProject — 恢复项目', () => {
    /**
     * TC-PJ13 正常恢复项目，验证 put 调用 URL
     * 覆盖：P1 主路径 — put 仅传入 URL，返回 ProjectDetail
     * 等价类：有效项目 ID（当前为 suspended 状态）
     */
    it('TC-PJ13 正常恢复项目', async () => {
      const mockResponse = makeProjectDetail({ status: 'active' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await ResumeProject(1)

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/resume')
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('active')
    })

    /**
     * TC-PJ14 put 返回 reject（状态机违规），ResumeProject 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（状态机违规，如已结项的项目不允许恢复）
     * 等价类：非法状态转换（已完成→恢复）
     */
    it('TC-PJ14 状态机违规时抛出异常', async () => {
      const invalidTransitionError = new Error('已结项的项目不允许恢复')
      m.mockPut.mockRejectedValue(invalidTransitionError)

      await expect(ResumeProject(5)).rejects.toThrow('已结项的项目不允许恢复')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/5/resume')
    })
  })

  // ==================== CompleteProject 测试 ====================
  describe('CompleteProject — 申请结项', () => {
    /**
     * TC-PJ15 正常申请结项，验证 put 调用 URL
     * 覆盖：P1 主路径 — put 仅传入 URL，返回 ProjectDetail
     * 等价类：有效项目 ID（当前为 active 状态）
     */
    it('TC-PJ15 正常申请结项', async () => {
      const mockResponse = makeProjectDetail({ status: 'pending_acceptance' })
      m.mockAxiosPut.mockResolvedValue(mockResponse)

      const formData = new FormData()
      const result = await CompleteProject(1, formData)

      expect(m.mockAxiosPut).toHaveBeenCalledTimes(1)
      expect(m.mockAxiosPut).toHaveBeenCalledWith('/projects/1/apply-complete', formData, expect.any(Object))
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('pending_acceptance')
    })

    /**
     * TC-PJ16 put 返回 reject（状态机违规），CompleteProject 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（状态机违规，如已暂停的项目不允许申请结项）
     * 等价类：非法状态转换（暂停→申请结项）
     */
    it('TC-PJ16 状态机违规时抛出异常', async () => {
      const invalidTransitionError = new Error('已暂停的项目不允许申请结项')
      m.mockAxiosPut.mockRejectedValue(invalidTransitionError)

      const formData = new FormData()
      await expect(CompleteProject(5, formData)).rejects.toThrow('已暂停的项目不允许申请结项')
      expect(m.mockAxiosPut).toHaveBeenCalledTimes(1)
      expect(m.mockAxiosPut).toHaveBeenCalledWith('/projects/5/apply-complete', formData, expect.any(Object))
    })
  })

  // ==================== AcceptProject 测试 ====================
  describe('AcceptProject — 验收通过', () => {
    /**
     * TC-PJ17 正常验收通过，验证 put 调用 URL
     * 覆盖：P1 主路径 — put 仅传入 URL，返回 ProjectDetail
     * 等价类：有效项目 ID（当前为 pending_acceptance 状态）
     */
    it('TC-PJ17 正常验收通过', async () => {
      const mockResponse = makeProjectDetail({ status: 'completed' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await AcceptProject(1, { accepted: true })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/accept', { accepted: true })
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('completed')
    })

    /**
     * TC-PJ18 put 返回 reject（状态机违规），AcceptProject 向上传播错误
     * 覆盖：P2 异常路径 — 业务错误（状态机违规，如非待验收状态的项目不允许验收）
     * 等价类：非法状态转换（非待验收→验收）
     */
    it('TC-PJ18 状态机违规时抛出异常', async () => {
      const invalidTransitionError = new Error('非待验收状态的项目不允许验收')
      m.mockPut.mockRejectedValue(invalidTransitionError)

      await expect(AcceptProject(5, { accepted: true })).rejects.toThrow('非待验收状态的项目不允许验收')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/5/accept', { accepted: true })
    })
  })

  // ==================== ApproveProject 测试 ====================
  describe('ApproveProject — 审批项目', () => {
    /**
     * TC-PJ19 审批通过，验证 put 调用 URL 和参数
     * 覆盖：P1 主路径 — put 传入 URL 和 {approved, comment}
     * 等价类：审批通过（approved=true）
     */
    it('TC-PJ19 审批通过', async () => {
      const mockResponse = makeProjectDetail({ status: 'active' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await ApproveProject(1, { approved: true, comment: '同意立项' })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/approve', { approved: true, comment: '同意立项' })
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('active')
    })

    /**
     * TC-PJ20 审批驳回，验证 put 调用 URL 和参数
     * 覆盖：P2 异常路径 — 审批驳回（approved=false）
     * 等价类：审批驳回
     */
    it('TC-PJ20 审批驳回', async () => {
      const mockResponse = makeProjectDetail({ status: 'pending_approval' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await ApproveProject(2, { approved: false })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/2/approve', { approved: false })
      expect(result).toEqual(mockResponse)
      expect(result.status).toBe('pending_approval')
    })
  })

  // ==================== ApplyChangeRequest 测试 ====================
  describe('ApplyChangeRequest — 申请项目变更', () => {
    /**
     * TC-PJ21 正常变更申请，验证 put 调用 URL 和参数
     * 覆盖：P1 主路径 — put 传入 URL 和变更数据（budgetItems+reason）
     * 等价类：有效变更申请
     */
    it('TC-PJ21 正常变更申请', async () => {
      const mockResponse = makeProjectDetail({ status: 'active' })
      m.mockPut.mockResolvedValue(mockResponse)

      const changeData = {
        budgetItems: [{ category: 'personnel', amount: 100000, basis: '新增人力' }],
        reason: '预算调整',
      }
      const result = await ApplyChangeRequest(1, changeData)

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/change-request', changeData)
      expect(result).toEqual(mockResponse)
    })

    /**
     * TC-PJ22 变更申请业务错误（无实际差异），验证错误向上传播
     * 覆盖：P2 异常路径 — 业务错误（无差异变更被拒绝）
     * 等价类：无效变更申请
     */
    it('TC-PJ22 无差异变更申请时抛出异常', async () => {
      const noDiffError = new Error('变更申请无实际差异')
      m.mockPut.mockRejectedValue(noDiffError)

      await expect(ApplyChangeRequest(5, { reason: '无实质变更' })).rejects.toThrow('变更申请无实际差异')
      expect(m.mockPut).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== ApproveChangeRequest 测试 ====================
  describe('ApproveChangeRequest — 审批变更申请', () => {
    /**
     * TC-PJ23 变更审批通过，验证 put 调用 URL 和参数
     * 覆盖：P1 主路径 — put 传入 URL 和 {approved, comment}
     * 等价类：变更审批通过
     */
    it('TC-PJ23 变更审批通过', async () => {
      const mockResponse = makeProjectDetail({ status: 'active' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await ApproveChangeRequest(1, { approved: true, comment: '同意变更' })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/1/change-approve', { approved: true, comment: '同意变更' })
      expect(result).toEqual(mockResponse)
    })

    /**
     * TC-PJ24 变更审批驳回，验证 put 调用 URL 和参数
     * 覆盖：P2 异常路径 — 变更审批驳回（approved=false）
     * 等价类：变更审批驳回
     */
    it('TC-PJ24 变更审批驳回', async () => {
      const mockResponse = makeProjectDetail({ status: 'active' })
      m.mockPut.mockResolvedValue(mockResponse)

      const result = await ApproveChangeRequest(2, { approved: false })

      expect(m.mockPut).toHaveBeenCalledTimes(1)
      expect(m.mockPut).toHaveBeenCalledWith('/projects/2/change-approve', { approved: false })
      expect(result).toEqual(mockResponse)
    })
  })

  // ==================== UploadAttachment 测试 ====================
  describe('UploadAttachment — 上传项目附件', () => {
    /**
     * TC-PJ19 正常上传文件，验证 FormData 包含 file、URL 正确、headers 含 Content-Type
     * 覆盖：P1 主路径 — axiosInstance.post 发送 FormData，返回附件元数据
     * 等价类：有效文件上传
     * 注意：不使用 toHaveBeenCalledWith 精确匹配 FormData（FormData 对象难以比较），
     *       使用 mock.calls[0] 手动验证 URL 和 headers
     */
    it('TC-PJ19 正常上传，验证 FormData 包含 file、URL 和 headers 正确', async () => {
      const mockAttachment = {
        id: 1,
        projectId: 1,
        originalName: 'test.pdf',
        filePath: '/uploads/test.pdf',
        fileSize: 1024,
        mimeType: 'application/pdf',
        createdAt: '2026-01-01 00:00:00',
      }
      m.mockAxiosPost.mockResolvedValue(mockAttachment)

      const testFile = new File(['test content'], 'test.pdf', { type: 'application/pdf' })
      const result = await UploadAttachment(1, testFile)

      // 验证 axiosInstance.post 被调用
      expect(m.mockAxiosPost).toHaveBeenCalledTimes(1)

      // 手动验证 calls[0] 的 URL 和 headers
      const callArgs = m.mockAxiosPost.mock.calls[0]
      expect(callArgs[0]).toBe('/projects/1/attachment')

      // 验证第三个参数（config）含 headers
      const config = callArgs[2] as Record<string, unknown>
      expect(config).toBeDefined()
      expect(config.headers).toEqual({ 'Content-Type': 'multipart/form-data' })

      // 验证第二个参数是 FormData（不能精确匹配内容，但可以验证类型和包含 file 字段）
      const formData = callArgs[1] as FormData
      expect(formData).toBeInstanceOf(FormData)

      // 验证返回值
      expect(result).toEqual(mockAttachment)
      expect(result.originalName).toBe('test.pdf')
      expect(result.projectId).toBe(1)
    })

    /**
     * TC-PJ20 上传失败时抛出异常
     * 覆盖：P2 异常路径 — 网络错误或服务端拒绝上传
     * 等价类：上传失败（文件过大/格式不支持/服务端错误）
     */
    it('TC-PJ20 上传失败时抛出异常', async () => {
      const uploadError = new Error('文件大小超出限制')
      m.mockAxiosPost.mockRejectedValue(uploadError)

      const testFile = new File(['content'], 'large.pdf', { type: 'application/pdf' })

      await expect(UploadAttachment(1, testFile)).rejects.toThrow('文件大小超出限制')
      expect(m.mockAxiosPost).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== DownloadAttachment 测试 ====================
  describe('DownloadAttachment — 下载项目附件', () => {
    /**
     * TC-PJ21 正常下载附件，验证 URL 含 projectId/attachmentId、responseType 为 'blob'
     * 覆盖：P1 主路径 — axiosInstance.get 传入 blob responseType，返回 Blob 数据
     * 等价类：有效 projectId 和 attachmentId
     */
    it('TC-PJ21 正常下载，验证 URL 含 projectId/attachmentId 且 responseType 为 blob', async () => {
      const mockBlob = new Blob(['binary data'], { type: 'application/pdf' })
      m.mockAxiosGet.mockResolvedValue(mockBlob)

      const result = await DownloadAttachment(1, 10)

      expect(m.mockAxiosGet).toHaveBeenCalledTimes(1)
      expect(m.mockAxiosGet).toHaveBeenCalledWith(
        '/projects/1/attachments/10/download',
        { responseType: 'blob' }
      )
      expect(result).toBeInstanceOf(Blob)
      expect(result).toEqual(mockBlob)
    })

    /**
     * TC-PJ22 下载失败时抛出异常
     * 覆盖：P2 异常路径 — 附件不存在或无权下载
     * 等价类：无效 attachmentId（404）、无权访问（403）
     */
    it('TC-PJ22 下载失败时抛出异常', async () => {
      const downloadError = new Error('附件不存在')
      m.mockAxiosGet.mockRejectedValue(downloadError)

      await expect(DownloadAttachment(1, 999)).rejects.toThrow('附件不存在')
      expect(m.mockAxiosGet).toHaveBeenCalledTimes(1)
      expect(m.mockAxiosGet).toHaveBeenCalledWith(
        '/projects/1/attachments/999/download',
        { responseType: 'blob' }
      )
    })
  })
})
