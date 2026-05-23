/**
 * EnterpriseDetail.integration.spec.ts — 企业详情页集成测试
 *
 * 功能描述：测试 EnterpriseDetail 组件的数据加载、状态按钮显隐逻辑、错误处理、导航和状态变更操作
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析（三明治集成）
 *
 * 桩模块：vue-router（useRoute/useRouter）、@/api/platform（GetEnterprise/UpdateEnterpriseStatus）、
 *         element-plus（ElMessageBox.confirm / ElMessage.success）、@element-plus/icons-vue
 * 驱动模块：@vue/test-utils mount + Element Plus 组件桩集合
 *
 * 组件 template 控制流：
 *   onMounted → fetchDetail()
 *     ├─ id 为空 → notFound=true, loading=false
 *     ├─ GetEnterprise 成功 → enterprise=response
 *     ├─ GetEnterprise 失败 + code=404 → notFound=true
 *     └─ GetEnterprise 失败 + code≠404 → error=true
 *   handleStatusChange(newStatus)
 *     ├─ ElMessageBox.confirm 取消 → 直接返回
 *     └─ ElMessageBox.confirm 确认 → UpdateEnterpriseStatus → 成功后 fetchDetail()
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { mockPush, mockRoute, mockGetEnterprise, mockUpdateEnterpriseStatus, mockElMessageBoxConfirm, mockElMessageSuccess } = vi.hoisted(() => ({
  mockPush: vi.fn(),
  mockRoute: { params: { id: 'ent-001' }, query: {} } as { params: Record<string, string>; query: Record<string, unknown> },
  mockGetEnterprise: vi.fn(),
  mockUpdateEnterpriseStatus: vi.fn(),
  mockElMessageBoxConfirm: vi.fn(),
  mockElMessageSuccess: vi.fn(),
}))

// ========== 模块级 mock ==========

/** mock vue-router：useRouter 返回含 push 的对象，useRoute 返回可变的 route 状态 */
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: mockPush }),
  useRoute: () => mockRoute,
}))

/** mock @/api/platform：GetEnterprise 和 UpdateEnterpriseStatus */
vi.mock('@/api/platform', () => ({
  GetEnterprise: mockGetEnterprise,
  UpdateEnterpriseStatus: mockUpdateEnterpriseStatus,
}))

/** mock element-plus：替换 ElMessageBox.confirm（异步二次确认）和 ElMessage.success（成功提示） */
vi.mock('element-plus', () => ({
  ElMessage: { success: mockElMessageSuccess },
  ElMessageBox: { confirm: mockElMessageBoxConfirm },
}))

/** mock @element-plus/icons-vue：ArrowLeft 图标 */
vi.mock('@element-plus/icons-vue', () => ({
  ArrowLeft: { name: 'ArrowLeft' },
}))

// ========== 导入被测组件 ==========
import EnterpriseDetail from './EnterpriseDetail.vue'

// ========== 测试辅助函数 ==========

/** 辅助接口：EnterpriseDetail 类型结构体 */
interface TestEnterpriseDetail {
  enterpriseId: string
  name: string
  taxId: string
  industry: string
  status: string
  createdAt: string
  expiredAt: string | null
  activeUsers: number
  dataRows: number
  apiCalls30d: number
}

/**
 * 构造企业详情数据（EnterpriseDetail 类型）
 * 用于 mock GetEnterprise 的返回值
 *
 * @param overrides - 可覆盖字段
 * @returns 完整的企业详情对象
 */
function makeEnterpriseDetail(overrides: Partial<TestEnterpriseDetail> = {}): TestEnterpriseDetail {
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

/**
 * Element Plus 组件桩集合
 *
 * 桩设计原则：
 * - el-button 桩渲染为原生 <button>，@click 通过 Vue 3 fallthrough 自动变为原生事件监听器
 * - 其他桩保留 slot 内容以支持 DOM 文本断言
 * - el-result 桩添加 data-status 属性便于按状态选择
 */
const stubs = {
  'el-button': {
    template: '<button :disabled="loading"><slot /></button>',
    props: ['type', 'loading', 'icon', 'plain', 'round', 'circle', 'disabled', 'nativeType', 'size'],
  },
  'el-card': {
    template: '<div class="el-card-stub"><div v-if="$slots.header"><slot name="header" /></div><slot /></div>',
  },
  'el-descriptions': {
    template: '<div><slot /></div>',
    props: ['column', 'border'],
  },
  'el-descriptions-item': {
    template: '<span><slot /></span>',
    props: ['label'],
  },
  'el-tag': {
    template: '<span :class="type"><slot /></span>',
    props: ['type', 'size'],
  },
  'el-skeleton': {
    template: '<div class="el-skeleton-stub" />',
    props: ['animated', 'rows'],
  },
  'el-result': {
    template: '<div class="el-result-stub" :data-status="status"><h3>{{ title }}</h3><p>{{ subTitle }}</p><div v-if="$slots.extra"><slot name="extra" /></div></div>',
    props: ['status', 'title', 'subTitle'],
  },
  'el-statistic': {
    template: '<div><span>{{ title }}</span>: <span>{{ value }}</span></div>',
    props: ['title', 'value'],
  },
  'el-row': { template: '<div><slot /></div>', props: ['gutter'] },
  'el-col': { template: '<div><slot /></div>', props: ['span'] },
  'el-input': {
    template: '<textarea></textarea>',
    props: ['modelValue', 'type', 'rows', 'placeholder', 'maxlength', 'showWordLimit'],
  },
  'el-text': {
    template: '<span :class="type"><slot /></span>',
    props: ['type', 'size'],
  },
  'router-view': true,
}

/**
 * 驱动模块：挂载 EnterpriseDetail 组件
 *
 * @returns VueWrapper 实例
 */
function mountEnterpriseDetail(): VueWrapper {
  return mount(EnterpriseDetail, {
    global: { stubs },
  }) as VueWrapper
}

/**
 * 等待异步操作完成：flush Vue 微任务队列 + setTimeout macrotask
 * 确保 mock resolve/reject 的 Promise 链全部完成
 */
async function waitForAsync(): Promise<void> {
  await nextTick()
  await new Promise((resolve) => setTimeout(resolve, 20))
}

/**
 * 访问组件内部 setupState（用于白盒验证 ref 值如 loading/error/notFound/enterprise）
 *
 * @param wrapper - VueWrapper 实例
 * @returns setupState 对象
 */
function getSetupState(wrapper: VueWrapper): Record<string, unknown> {
  return (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
}

describe('EnterpriseDetail 集成测试', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    mockRoute.params.id = 'ent-001'
  })

  // ==================== 数据加载 ====================
  describe('数据加载', () => {
    /**
     * TC-ED-00 加载中显示骨架屏
     * 覆盖：P0 初始状态 — loading=true → v-if="loading" 分支渲染 el-skeleton
     */
    it('TC-ED-00 加载中显示骨架屏', async () => {
      let resolvePromise: (v: unknown) => void
      const deferred = new Promise((resolve) => { resolvePromise = resolve })
      mockGetEnterprise.mockReturnValue(deferred)

      const wrapper = mountEnterpriseDetail()
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(true)
      expect(wrapper.find('.el-skeleton-stub').exists()).toBe(true)

      resolvePromise!(makeEnterpriseDetail())
      await waitForAsync()
    })

    /**
     * TC-ED-01 正常加载企业详情，显示基本信息和运营数据
     * 覆盖：P1 主路径 — fetchDetail() 成功返回 → enterprise 赋值 → v-else-if="enterprise" 分支渲染
     *       三个信息卡片（基本信息、运营数据、状态管理）均正常渲染
     * 等价类：有效企业 ID，完整 EnterpriseDetail 返回值
     */
    it('TC-ED-01 正常加载企业详情，显示基本信息和运营数据', async () => {
      const detail = makeEnterpriseDetail()
      mockGetEnterprise.mockResolvedValue(detail)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)

      // 白盒验证：状态变量
      expect(setupState.loading).toBe(false)
      expect(setupState.error).toBe(false)
      expect(setupState.notFound).toBe(false)
      expect(setupState.enterprise).toEqual(detail)

      // 黑盒验证：DOM 文本内容
      const text = wrapper.text()
      // 基本信息
      expect(text).toContain('基本信息')
      expect(text).toContain('测试企业')
      expect(text).toContain('TAX001')
      expect(text).toContain('信息技术')
      expect(text).toContain('活跃') // statusLabel('active')
      expect(text).toContain('2026-01-01 00:00:00')
      expect(text).toContain('2026-12-31 00:00:00')

      // 运营数据
      expect(text).toContain('运营数据')
      expect(text).toContain('活跃用户数')
      expect(text).toContain('数据行数')
      expect(text).toContain('近30天API调用')

      // 状态管理卡片存在
      expect(text).toContain('状态管理')

      // 验证 API 调用
      expect(mockGetEnterprise).toHaveBeenCalledTimes(1)
      expect(mockGetEnterprise).toHaveBeenCalledWith('ent-001')
    })

    /**
     * TC-ED-01-边界值 到期时间为 null 时显示"—"
     * 覆盖：边界值 — expiredAt 为 null 时模板显示 {{ enterprise.expiredAt || '—' }} → 渲染"—"
     */
    it('TC-ED-01-边界值 到期时间为空时显示"—"', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ expiredAt: null }))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const text = wrapper.text()
      expect(text).toContain('—')
    })

    /**
     * TC-ED-01-边界值2 路由 id 为空时显示 404
     * 覆盖：P1 边界值 — route.params.id 为空字符串 → notFound=true, loading=false
     * 边界值：空 id（等价类：无效 route 参数）
     */
    it('TC-ED-01-边界值2 路由id为空时显示404', async () => {
      mockRoute.params.id = ''

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)
      expect(setupState.notFound).toBe(true)
      expect(setupState.loading).toBe(false)
      expect(wrapper.text()).toContain('企业不存在')
    })
  })

  // ==================== 状态按钮显隐逻辑 ====================
  describe('状态管理：按钮显示逻辑', () => {
    /**
     * TC-ED-02 active 状态显示"暂停"和"归档"按钮
     * 覆盖：P2 分支 — enterprise.status === 'active' → v-else-if 渲染 active 分支
     *       条件分支 true 方向
     * 等价类：active 状态
     */
    it('TC-ED-02 active状态显示暂停和归档按钮', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const buttons = wrapper.findAll('button')
      const buttonTexts = buttons.map((b) => b.text())

      // 应包含"暂停"和"归档"按钮
      expect(buttonTexts).toContain('暂停')
      expect(buttonTexts).toContain('归档')
      // 不应包含"激活"按钮
      expect(buttonTexts).not.toContain('激活')
      // 不应包含"终态不可变更"文本
      expect(wrapper.text()).not.toContain('终态不可变更')

      // 验证状态管理卡片存在
      expect(wrapper.text()).toContain('状态管理')
      expect(wrapper.text()).toContain('当前状态')
      expect(wrapper.text()).toContain('活跃')
    })

    /**
     * TC-ED-03 suspended 状态显示"激活"和"归档"按钮
     * 覆盖：P3 分支 — enterprise.status === 'suspended' → v-else-if 渲染 suspended 分支
     *       条件分支 true 方向
     * 等价类：suspended 状态
     */
    it('TC-ED-03 suspended状态显示激活和归档按钮', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'suspended' }))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const buttons = wrapper.findAll('button')
      const buttonTexts = buttons.map((b) => b.text())

      // 应包含"激活"和"归档"按钮
      expect(buttonTexts).toContain('激活')
      expect(buttonTexts).toContain('归档')
      // 不应包含"暂停"按钮
      expect(buttonTexts).not.toContain('暂停')
      // 不应包含"终态不可变更"
      expect(wrapper.text()).not.toContain('终态不可变更')
    })

    /**
     * TC-ED-03-S1 suspended状态点击激活按钮调用handleStatusChange('active')
     * 覆盖：suspended 分支 @click="handleStatusChange('active')" → fnIdx=8
     */
    it('TC-ED-03-S1 suspended状态点击激活按钮调用状态变更', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'suspended' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const buttons = wrapper.findAll('button')
      const activateButton = buttons.find((b) => b.text() === '激活')
      expect(activateButton).toBeTruthy()

      await activateButton!.trigger('click')
      await waitForAsync()

      expect(mockUpdateEnterpriseStatus).toHaveBeenCalledWith('ent-001', {
        status: 'active',
        reason: undefined,
      })
    })

    /**
     * TC-ED-03-S2 suspended状态点击归档按钮调用handleStatusChange('archived')
     * 覆盖：suspended 分支 @click="handleStatusChange('archived')" → fnIdx=9
     */
    it('TC-ED-03-S2 suspended状态点击归档按钮调用状态变更', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'suspended' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const buttons = wrapper.findAll('button')
      const archiveButton = buttons.find((b) => b.text() === '归档')
      expect(archiveButton).toBeTruthy()

      await archiveButton!.trigger('click')
      await waitForAsync()

      expect(mockUpdateEnterpriseStatus).toHaveBeenCalledWith('ent-001', {
        status: 'archived',
        reason: undefined,
      })
    })

    /**
     * TC-ED-04 archived 终态显示"终态不可变更"且无操作按钮
     * 覆盖：P4 分支 — enterprise.status === 'archived' → v-if 渲染终态分支
     *       边界值：终态（不可逆状态）
     * 等价类：archived 终态
     */
    it('TC-ED-04 archived终态显示终态不可变更且无操作按钮', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'archived' }))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 验证"终态不可变更"文本
      expect(wrapper.text()).toContain('终态不可变更')

      // 验证操作按钮区不包含操作按钮（只有顶部"返回企业列表"按钮）
      const buttons = wrapper.findAll('button')
      const actionButtonTexts = ['暂停', '激活', '归档']
      buttons.forEach((btn) => {
        expect(actionButtonTexts).not.toContain(btn.text())
      })

      // 验证变更原因输入框不渲染（v-if="enterprise.status !== 'archived'"）
      const textareas = wrapper.findAll('textarea')
      expect(textareas.length).toBe(0)
    })

    /**
     * TC-ED-04-边界值 inactive 未知状态使用兜底标签
     * 覆盖：边界值 — 非 active/suspended/archived 状态 → statusLabel 返回原始值
     * 等价类：无效等价类（未预期的状态值）
     */
    it('TC-ED-04-边界值 未知状态使用兜底标签', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'inactive' as string }))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // statusLabel('inactive') 返回 'inactive'（兜底）
      expect(wrapper.text()).toContain('inactive')
    })
  })

  // ==================== 错误处理 ====================
  describe('错误处理', () => {
    /**
     * TC-ED-05 404 错误显示 el-result 企业不存在
     * 覆盖：P5 异常路径 — GetEnterprise 失败 + code=404 → notFound=true
     *       条件分支：apiErr.code === 404 (true)
     * 等价类：无效企业 ID（404）
     */
    it('TC-ED-05 404错误显示el-result企业不存在', async () => {
      type ApiErrorLike = { code: number; message: string }
      const notFoundError: ApiErrorLike = { code: 404, message: '企业不存在' }
      mockGetEnterprise.mockRejectedValue(notFoundError)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)

      // 白盒验证：状态
      expect(setupState.notFound).toBe(true)
      expect(setupState.loading).toBe(false)
      expect(setupState.error).toBe(false)
      expect(setupState.enterprise).toBeNull()

      // 黑盒验证：DOM 显示 404 内容
      const text = wrapper.text()
      expect(text).toContain('企业不存在')
      expect(text).toContain('该企业可能已被删除或企业 ID 无效')

      // 验证 el-result 的 status="404"
      const result404 = wrapper.find('[data-status="404"]')
      expect(result404.exists()).toBe(true)

      // 验证 error 结果不渲染
      expect(wrapper.find('[data-status="error"]').exists()).toBe(false)

      // 验证有"返回企业列表"按钮
      const resultButtons = result404.findAll('button')
      expect(resultButtons.some((b) => b.text() === '返回企业列表')).toBe(true)
    })

    /**
     * TC-ED-06 其他错误（500）显示 el-result 错误状态 + 重试按钮
     * 覆盖：P6 异常路径 — GetEnterprise 失败 + code≠404 → error=true
     *       条件分支：apiErr.code === 404 (false) → else → error=true
     * 等价类：服务端错误（500）、网络异常
     */
    it('TC-ED-06 其他错误显示el-result错误状态+重试按钮', async () => {
      type ApiErrorLike = { code: number; message: string }
      const serverError: ApiErrorLike = { code: 500, message: '服务器内部错误' }
      mockGetEnterprise.mockRejectedValue(serverError)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)

      // 白盒验证：状态
      expect(setupState.error).toBe(true)
      expect(setupState.loading).toBe(false)
      expect(setupState.notFound).toBe(false)

      // 黑盒验证：DOM 显示错误内容
      const text = wrapper.text()
      expect(text).toContain('数据加载失败')
      expect(text).toContain('无法获取企业详情，请稍后重试')

      // 验证 el-result 的 status="error"
      const resultError = wrapper.find('[data-status="error"]')
      expect(resultError.exists()).toBe(true)

      // 验证 404 结果不渲染
      expect(wrapper.find('[data-status="404"]').exists()).toBe(false)

      // 验证有"返回列表"和"重试"按钮
      const resultButtons = resultError.findAll('button')
      expect(resultButtons.some((b) => b.text() === '返回列表')).toBe(true)
      expect(resultButtons.some((b) => b.text() === '重试')).toBe(true)
    })

    /**
     * TC-ED-06-边界值 无 code 属性的错误也显示 error 状态
     * 覆盖：P6 边界 — catch 到的错误无 code 属性（如网络异常）→ apiErr.code 为 undefined ≠ 404 → error=true
     * 边界值：异常对象的 code 属性缺失
     */
    it('TC-ED-06-边界值 无code属性的错误也显示error状态', async () => {
      const networkError = new Error('Network Error')
      mockGetEnterprise.mockRejectedValue(networkError)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)
      expect(setupState.error).toBe(true)
      expect(setupState.notFound).toBe(false)
      expect(wrapper.text()).toContain('数据加载失败')
    })
  })

  // ==================== 导航 ====================
  describe('导航', () => {
    /**
     * TC-ED-07 返回按钮触发 router.push 到 EnterpriseList
     * 覆盖：P7 路径 — goBack() → router.push({ name: 'EnterpriseList' })
     *       页面正常渲染后点击返回按钮
     */
    it('TC-ED-07 返回按钮触发router.push到EnterpriseList', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail())

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 找到顶部"返回企业列表"按钮（唯一的一个，正常渲染时不显示 404 结果）
      const buttons = wrapper.findAll('button')
      const backButton = buttons.find((b) => b.text() === '返回企业列表')
      expect(backButton).toBeTruthy()

      // 点击返回按钮
      await backButton!.trigger('click')

      // 验证 router.push 被调用
      expect(mockPush).toHaveBeenCalledTimes(1)
      expect(mockPush).toHaveBeenCalledWith({ name: 'EnterpriseList' })
    })

    /**
     * TC-ED-07-边界值 404 页面点击返回按钮也导航
     * 覆盖：P7 边界值 — 404 页面的 el-result 内也有"返回企业列表"按钮
     */
    it('TC-ED-07-边界值 404页面点击返回按钮也导航', async () => {
      mockGetEnterprise.mockRejectedValue({ code: 404, message: '企业不存在' })

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 找到 404 结果中的"返回企业列表"按钮
      const result404 = wrapper.find('[data-status="404"]')
      const buttons = result404.findAll('button')
      const backButton = buttons.find((b) => b.text() === '返回企业列表')
      expect(backButton).toBeTruthy()

      await backButton!.trigger('click')
      expect(mockPush).toHaveBeenCalledWith({ name: 'EnterpriseList' })
    })

    /**
     * TC-ED-07-边界值 重试按钮触发 fetchDetail 重新请求
     * 覆盖：P7 边界值 — error 页面的 el-result 内有"重试"按钮
     */
    it('TC-ED-07-边界值 重试按钮触发fetchDetail重新请求', async () => {
      // 第一次请求失败
      mockGetEnterprise.mockRejectedValueOnce({ code: 500, message: '服务器错误' })
      // 重试时第二次请求成功
      mockGetEnterprise.mockResolvedValueOnce(makeEnterpriseDetail())

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)
      expect(setupState.error).toBe(true)
      expect(mockGetEnterprise).toHaveBeenCalledTimes(1)

      // 点击"重试"按钮
      const resultError = wrapper.find('[data-status="error"]')
      const buttons = resultError.findAll('button')
      const retryButton = buttons.find((b) => b.text() === '重试')
      expect(retryButton).toBeTruthy()

      await retryButton!.trigger('click')
      await waitForAsync()

      // 验证：GetEnterprise 被调用第二次，状态变为成功
      expect(mockGetEnterprise).toHaveBeenCalledTimes(2)
      expect(getSetupState(wrapper).error).toBe(false)
      expect(getSetupState(wrapper).enterprise).not.toBeNull()
    })
  })

  // ==================== 状态变更操作 ====================
  describe('状态变更操作', () => {
    /**
     * TC-ED-08 状态变更二次确认取消时不调用 API
     * 覆盖：P8 异常路径 — handleStatusChange → ElMessageBox.confirm 取消 → catch 块 → return 提前退出
     *       条件分支：ElMessageBox.confirm rejects (false)
     * 等价类：用户取消操作
     */
    it('TC-ED-08 状态变更二次确认取消时不调用API', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      // ElMessageBox.confirm 拒绝（用户点击取消）
      mockElMessageBoxConfirm.mockRejectedValue('cancel')

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 找到"暂停"按钮
      const buttons = wrapper.findAll('button')
      const pauseButton = buttons.find((b) => b.text() === '暂停')
      expect(pauseButton).toBeTruthy()

      await pauseButton!.trigger('click')
      await waitForAsync()

      // 验证 API 未被调用（用户取消）
      expect(mockUpdateEnterpriseStatus).not.toHaveBeenCalled()
      // 验证 loading 状态保持 false
      expect(getSetupState(wrapper).statusChanging).toBe(false)
    })

    /**
     * TC-ED-09 状态变更确认后成功调用 API 并刷新详情
     * 覆盖：P9 主路径 — handleStatusChange → ElMessageBox.confirm 确认 → UpdateEnterpriseStatus 成功 → fetchDetail
     *       条件分支：ElMessageBox.confirm resolves (true) → UpdateEnterpriseStatus resolves → 完整成功链路
     * 等价类：管理员确认状态变更
     */
    it('TC-ED-09 状态变更成功后刷新详情', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      // ElMessageBox.confirm 确认
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      // UpdateEnterpriseStatus 成功返回 null
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 验证初始加载调用 GetEnterprise 1 次
      expect(mockGetEnterprise).toHaveBeenCalledTimes(1)

      // 找到"暂停"按钮并点击
      const buttons = wrapper.findAll('button')
      const pauseButton = buttons.find((b) => b.text() === '暂停')
      expect(pauseButton).toBeTruthy()

      await pauseButton!.trigger('click')
      await waitForAsync()

      // 验证 UpdateEnterpriseStatus 被正确调用
      expect(mockUpdateEnterpriseStatus).toHaveBeenCalledTimes(1)
      expect(mockUpdateEnterpriseStatus).toHaveBeenCalledWith('ent-001', {
        status: 'suspended',
        reason: undefined,
      })

      // 验证成功提示消息
      expect(mockElMessageSuccess).toHaveBeenCalledTimes(1)
      expect(mockElMessageSuccess).toHaveBeenCalledWith('企业已暂停')

      // 验证刷新详情（GetEnterprise 第 2 次调用 = fetchDetail）
      expect(mockGetEnterprise).toHaveBeenCalledTimes(2)
      expect(mockGetEnterprise).toHaveBeenNthCalledWith(2, 'ent-001')

      // 验证 loading 状态已重置为 false
      expect(getSetupState(wrapper).statusChanging).toBe(false)
    })

    /**
     * TC-ED-09-边界值 带变更原因时正确传递 reason 字段
     * 覆盖：边界值 — statusReason 有值时作为 reason 传递
     * 等价类：含可选字段的完整请求
     */
    it('TC-ED-09-边界值 带变更原因时正确传递reason字段', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 设置变更原因（通过 v-model 绑定的 el-input/textarea 模拟）
      const setupState = getSetupState(wrapper)
      setupState.statusReason = '测试变更原因'

      const buttons = wrapper.findAll('button')
      const pauseButton = buttons.find((b) => b.text() === '暂停')
      expect(pauseButton).toBeTruthy()

      await pauseButton!.trigger('click')
      await waitForAsync()

      // 验证 reason 字段正确传递
      expect(mockUpdateEnterpriseStatus).toHaveBeenCalledWith('ent-001', {
        status: 'suspended',
        reason: '测试变更原因',
      })
    })

    /**
     * TC-ED-09-边界值 归档操作显示正确的确认文案
     * 覆盖：P9 边界值 — 归档操作 → statusActionLabel('archived')='归档' → 二次确认文案为"归档确认"
     */
    it('TC-ED-09-边界值 归档操作调用确认框并传递正确参数', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 点击"归档"按钮
      const buttons = wrapper.findAll('button')
      const archiveButton = buttons.find((b) => b.text() === '归档')
      expect(archiveButton).toBeTruthy()

      await archiveButton!.trigger('click')
      await waitForAsync()

      // 验证 ElMessageBox.confirm 被调用的参数
      expect(mockElMessageBoxConfirm).toHaveBeenCalledTimes(1)
      const confirmArgs = mockElMessageBoxConfirm.mock.calls[0]
      expect(confirmArgs[0]).toContain('确定要归档企业「测试企业」吗')
      expect(confirmArgs[1]).toBe('归档确认')
    })

    /**
     * TC-ED-09-错误 状态变更 API 失败时 statusChanging 重置为 false
     * 覆盖：P9 异常路径 — UpdateEnterpriseStatus 失败 → finally 块重置 statusChanging
     */
    it('TC-ED-09-错误 状态变更API失败时statusChanging重置为false', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockRejectedValue(new Error('状态变更失败'))

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      const setupState = getSetupState(wrapper)

      const buttons = wrapper.findAll('button')
      const pauseButton = buttons.find((b) => b.text() === '暂停')
      expect(pauseButton).toBeTruthy()

      await pauseButton!.trigger('click')
      await waitForAsync()

      // 验证 finally 块重置了 statusChanging
      expect(setupState.statusChanging).toBe(false)
      // 验证 GetEnterprise 没有额外调用（刷新未触发）
      expect(mockGetEnterprise).toHaveBeenCalledTimes(1)
    })

    /**
     * TC-ED-09-边界值2 statusActionLabel 未知状态兜底值
     * 覆盖：statusActionLabel 边界值 — newStatus 不在 map 中 → 返回 '变更'
     */
    it('TC-ED-09-边界值2 未知状态变更使用兜底文案', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))
      mockElMessageBoxConfirm.mockResolvedValue('confirm')
      mockUpdateEnterpriseStatus.mockResolvedValue(null)

      const wrapper = mountEnterpriseDetail()
      await waitForAsync()

      // 直接调用 handleStatusChange（组件内部函数）传入未知状态
      const setupState = getSetupState(wrapper)
      await (setupState.handleStatusChange as (s: string) => Promise<void>)('unknown')
      await waitForAsync()

      // 验证确认框文案使用兜底值 "变更"
      expect(mockElMessageBoxConfirm).toHaveBeenCalledTimes(1)
      const confirmArgs = mockElMessageBoxConfirm.mock.calls[0]
      expect(confirmArgs[0]).toContain('确定要变更企业「测试企业」吗')
      expect(confirmArgs[1]).toBe('变更确认')
    })

    /**
     * TC-ED-10 变更原因 textarea 输入触发 v-model handler
     * 覆盖：el-input v-model="statusReason" → onUpdate:modelValue handler → fnIdx=10
     */
    it('TC-ED-10 变更原因输入触发v-model更新', async () => {
      mockGetEnterprise.mockResolvedValue(makeEnterpriseDetail({ status: 'active' }))

      const wrapper = mount(EnterpriseDetail, {
        global: {
          stubs: {
            ...stubs,
            'el-input': {
              template: '<textarea @input="$emit(\'update:modelValue\', $event.target.value)"></textarea>',
              props: ['modelValue', 'type', 'rows', 'placeholder', 'maxlength', 'showWordLimit'],
              emits: ['update:modelValue'],
            },
          },
        },
      })
      await waitForAsync()

      const textarea = wrapper.find('textarea')
      expect(textarea.exists()).toBe(true)

      await textarea.setValue('测试变更原因')
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.statusReason).toBe('测试变更原因')
    })
  })
})
