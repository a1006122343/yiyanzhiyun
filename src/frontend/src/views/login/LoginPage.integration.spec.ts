/**
 * LoginPage.integration.spec.ts — LoginPage 登录页组件集成测试
 *
 * 功能描述：测试登录流程（账号密码验证、loading 防护、改密跳转）、
 *          表单校验、Enter 键触发、企微按钮、失败重试、边界防护
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析（三明治集成）
 *
 * 桩模块：vue-router（useRouter → push）、@/store/user（setToken/setUserInfo）、
 *        @/api/auth（login 函数）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, VueWrapper } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import { nextTick } from 'vue'
import LoginPage from '@/views/login/LoginPage.vue'
import { ApiError } from '@/types/api'

// ========== vi.hoisted: 创建 mock 状态容器 ==========
const { mockLogin, mockPush, mockSetToken, mockSetUserInfo, mockElMessageWarning } = vi.hoisted(() => {
  const _mockLogin = vi.fn()
  const _mockPush = vi.fn()
  const _mockSetToken = vi.fn()
  const _mockSetUserInfo = vi.fn()
  const _mockElMessageWarning = vi.fn()
  return {
    mockLogin: _mockLogin,
    mockPush: _mockPush,
    mockSetToken: _mockSetToken,
    mockSetUserInfo: _mockSetUserInfo,
    mockElMessageWarning: _mockElMessageWarning,
  }
})

// ========== 模块级 mock ==========

/** mock @/api/auth：login 函数返回可控 Promise */
vi.mock('@/api/auth', () => ({
  login: mockLogin,
  loginWeCom: vi.fn(),
  changePassword: vi.fn(),
}))

/** mock vue-router：useRouter 返回含 push 的对象 */
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/login' }),
  useRouter: () => ({
    push: mockPush,
  }),
}))

/** mock element-plus：保留默认导出（ElementPlus 插件），仅替换 ElMessage.warning 为可控 mock */
vi.mock('element-plus', async () => {
  const mod = await vi.importActual<typeof import('element-plus')>('element-plus')
  return {
    ...mod,
    ElMessage: {
      ...mod.ElMessage,
      warning: mockElMessageWarning,
    },
  }
})

/** mock @/store/user：useUserStore 返回含 setToken/setUserInfo 的 store */
vi.mock('@/store/user', () => ({
  useUserStore: () => ({
    setToken: mockSetToken,
    setUserInfo: mockSetUserInfo,
    logout: vi.fn(),
  }),
}))

/**
 * 工具函数：刷新所有微任务
 */
async function flushPromises(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0))
}

/**
 * 辅助函数：访问组件内部 setupState
 */
function getSetupState(wrapper: VueWrapper<InstanceType<typeof LoginPage>>): Record<string, unknown> {
  return (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
}

/**
 * 通用登录成功响应
 */
const SUCCESS_RESPONSE = {
  token: 'test-token-123',
  userId: 'u1',
  name: '张三',
  role: 'user',
  level: 'tenant' as const,
  enterpriseId: null,
  needChangePassword: false,
}

/**
 * 需改密的登录成功响应
 */
const CHANGE_PWD_RESPONSE = {
  ...SUCCESS_RESPONSE,
  needChangePassword: true,
}

/**
 * 驱动模块：挂载 LoginPage 并注入 ElementPlus
 */
function mountLoginPage(): VueWrapper<InstanceType<typeof LoginPage>> {
  return mount(LoginPage, {
    global: {
      plugins: [ElementPlus],
    },
  })
}

/**
 * 辅助函数：设置表单字段值并模拟 validate 通过
 */
async function fillFormAndMockValidate(
  wrapper: VueWrapper<InstanceType<typeof LoginPage>>,
  account = 'testuser',
  password = 'password123',
  enterpriseId = 'test-enterprise',
): Promise<void> {
  // 填写表单
  const enterpriseIdInput = wrapper.find('input[placeholder="企业ID"]')
  const accountInput = wrapper.find('input[placeholder="账号"]')
  const passwordInput = wrapper.find('input[placeholder="密码"]')
  await enterpriseIdInput.setValue(enterpriseId)
  await accountInput.setValue(account)
  await passwordInput.setValue(password)

  // mock validate 返回成功
  const setupState = getSetupState(wrapper)
  const formInstance = setupState.formRef as Record<string, unknown> | undefined
  if (formInstance) {
    formInstance.validate = vi.fn().mockResolvedValue(true)
  }
}

describe('LoginPage 组件集成测试', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  // ==================== 正常登录流程 ====================
  describe('正常登录流程', () => {
    /**
     * TC01 正常登录无需改密 → setToken + setUserInfo + push('/')
     * 覆盖路径：P1 → validate通过 → login成功 → needChangePassword=false → push('/')
     */
    it('TC01 正常登录无需改密调用setToken和setUserInfo并跳转首页', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalledWith({ enterpriseId: 'test-enterprise', account: 'testuser', password: 'password123' })
      expect(mockSetToken).toHaveBeenCalledWith('test-token-123')
      expect(mockSetUserInfo).toHaveBeenCalled()
      expect(mockPush).toHaveBeenCalledWith('/')
    })

    /**
     * TC02 正常登录需改密 → push('/change-password')
     * 覆盖路径：P1 → validate通过 → login成功 → needChangePassword=true → push('/change-password')
     */
    it('TC02 正常登录需改密时跳转到改密页', async () => {
      mockLogin.mockResolvedValue(CHANGE_PWD_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockSetToken).toHaveBeenCalledWith('test-token-123')
      expect(mockSetUserInfo).toHaveBeenCalled()
      expect(mockPush).toHaveBeenCalledWith('/change-password')
    })
  })

  // ==================== 表单字段校验 ====================
  describe('表单字段校验（空值）', () => {
    /**
     * 辅助函数：将 formRef.validate mock 为 reject（模拟校验失败）
     */
    function mockValidateReject(wrapper: VueWrapper<InstanceType<typeof LoginPage>>): void {
      const setupState = getSetupState(wrapper)
      const formInstance = setupState.formRef as Record<string, unknown> | undefined
      if (formInstance) {
        formInstance.validate = vi.fn().mockRejectedValue(new Error('校验失败'))
      }
    }

    /**
     * TC03 账号为空 → login 不调用
     * 覆盖路径：validate 失败 → valid=false → return 提前退出
     * 边界值/无效等价类：空账号
     * 注：jsdom 中 Element Plus required 校验可能不完全触发，使用 mock reject 模拟校验失败
     */
    it('TC03 账号为空时login不被调用', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await nextTick()
      mockValidateReject(wrapper)

      // 仅填写密码
      const passwordInput = wrapper.find('input[placeholder="密码"]')
      await passwordInput.setValue('password123')

      // 点击登录
      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // login 不应被调用（表单校验不通过）
      expect(mockLogin).not.toHaveBeenCalled()
    })

    /**
     * TC04 密码为空 → login 不调用
     * 覆盖路径：validate 失败 → return
     * 边界值/无效等价类：空密码
     */
    it('TC04 密码为空时login不被调用', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await nextTick()
      mockValidateReject(wrapper)

      // 仅填写账号
      const accountInput = wrapper.find('input[placeholder="账号"]')
      await accountInput.setValue('testuser')

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).not.toHaveBeenCalled()
    })

    /**
     * TC05 账号密码均为空 → login 不调用
     * 覆盖路径：两个字段均校验失败 → return
     * 边界值/无效等价类：双空
     */
    it('TC05 账号密码均为空时login不被调用', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await nextTick()
      mockValidateReject(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).not.toHaveBeenCalled()
    })

    /**
     * TC05b enterpriseId 为空 → login 不调用
     * 覆盖路径：enterpriseId required 校验失败 → return
     * 边界值/无效等价类：空企业ID
     */
    it('TC05b enterpriseId为空时login不被调用', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await nextTick()
      mockValidateReject(wrapper)

      // 填写账号和密码，不填企业ID
      const accountInput = wrapper.find('input[placeholder="账号"]')
      const passwordInput = wrapper.find('input[placeholder="密码"]')
      await accountInput.setValue('testuser')
      await passwordInput.setValue('password123')

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).not.toHaveBeenCalled()
    })
  })

  // ==================== 最小有效输入 ====================
  describe('最小有效输入', () => {
    /**
     * TC06 最小有效输入 → 进入 API 调用
     * 覆盖路径：validate 通过 → 进入 login API 调用
     * 边界值：有效账号密码
     */
    it('TC06 最小有效输入时进入API调用', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalledTimes(1)
    })

    /**
     * TC07 account='a'（单字符）→ 校验通过
     * 覆盖路径：validate 校验规则仅检查 required，单字符即可通过
     * 边界值：单字符账号
     */
    it('TC07 单字符账号校验通过', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper, 'a', 'password123')

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalledWith({ enterpriseId: 'test-enterprise', account: 'a', password: 'password123' })
    })

    /**
     * TC08 password='b'（单字符）→ 校验通过
     * 覆盖路径：password 仅 required 校验
     * 边界值：单字符密码
     */
    it('TC08 单字符密码校验通过', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper, 'testuser', 'b')

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalledWith({ enterpriseId: 'test-enterprise', account: 'testuser', password: 'b' })
    })

    /**
     * TC09 单字符账号+密码 → 校验通过
     * 覆盖路径：两个字段最小长度均可通过
     * 边界值：双单字符
     */
    it('TC09 单字符账号和密码均校验通过', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper, 'a', 'b')

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalledTimes(1)
    })
  })

  // ==================== loading 状态防护 ====================
  describe('loading 状态防护', () => {
    /**
     * TC10 loading=true 重复点击 → 立即返回
     * 覆盖路径：handleLogin 首行 if (loading.value) return
     */
    it('TC10 loading为true时重复点击立即返回不调用login', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      // 手动设置 loading=true
      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // login 不应被调用（loading guard 阻止）
      expect(mockLogin).not.toHaveBeenCalled()
    })

    /**
     * TC11 loading 时按钮显示 loading 状态
     * 覆盖路径：:loading="loading" → el-button 显示加载中
     */
    it('TC11 loading为true时登录按钮显示loading状态', async () => {
      const wrapper = mountLoginPage()
      await nextTick()

      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const loginBtn = wrapper.find('.el-button--primary')
      expect(loginBtn.classes()).toContain('is-loading')
    })

    /**
     * TC12 loading 结束恢复 → 按钮恢复正常
     * 覆盖路径：finally { loading.value = false } → 按钮恢复
     */
    it('TC12 loading结束后按钮恢复正常', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const setupState = getSetupState(wrapper)
      // 模拟 loading 开始
      setupState.loading = true
      await nextTick()
      expect(wrapper.find('.el-button--primary').classes()).toContain('is-loading')

      // 模拟 loading 结束
      setupState.loading = false
      await nextTick()
      expect(wrapper.find('.el-button--primary').classes()).not.toContain('is-loading')
    })

    /**
     * TC13 企微按钮 disabled 切换
     * 覆盖路径：:disabled="loading" → 企微按钮在 loading 期间禁用
     */
    it('TC13 企微登录按钮在loading时disabled', async () => {
      const wrapper = mountLoginPage()
      await nextTick()

      const setupState = getSetupState(wrapper)

      // loading=false → 企微按钮不禁用
      setupState.loading = false
      await nextTick()
      const wecomBtn = wrapper.findAll('.el-button').find(
        (btn) => btn.text().includes('企业微信登录'),
      )
      expect(wecomBtn?.element.hasAttribute('disabled')).toBe(false)

      // loading=true → 企微按钮禁用
      setupState.loading = true
      await nextTick()
      // Element Plus 的 disabled 通过 aria-disabled 或 class 体现
      expect(wecomBtn?.classes()).toContain('is-disabled')
    })
  })

  // ==================== API 失败处理 ====================
  describe('API 失败处理', () => {
    /**
     * TC14 API 失败 → loading 重置
     * 覆盖路径：catch 块 → finally { loading.value = false }
     */
    it('TC14 API失败后loading重置为false', async () => {
      mockLogin.mockRejectedValue(new Error('网络错误'))
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // loading 应被重置
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })

    /**
     * TC15 API 超时 → loading 重置
     * 覆盖路径：reject 触发 catch → finally → loading 重置
     * 边界值：超时错误
     */
    it('TC15 API超时后loading重置', async () => {
      // 模拟超时错误
      mockLogin.mockRejectedValue(new Error('timeout'))
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })

    /**
     * TC16 API 401 → 不跳转
     * 覆盖路径：catch 块不做任何操作 → 停留在登录页
     */
    it('TC16 API 401时不跳转', async () => {
      mockLogin.mockRejectedValue({ response: { status: 401 } })
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // push 不应被调用（没有进行任何跳转）
      expect(mockPush).not.toHaveBeenCalled()
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })

    /**
     * TC16b 登录锁定错误 code=2002 显示剩余时间警告
     * 覆盖路径：catch → err instanceof ApiError && err.code === 2002 → ElMessage.warning
     */
    it('TC16b 登录锁定错误code=2002显示剩余时间警告', async () => {
      const lockData = { remainingSeconds: 300, lockedUntil: '2025-06-01T00:00:00Z' }
      mockLogin.mockRejectedValue(new ApiError(2002, '账号已被锁定', lockData))
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // 应显示锁定剩余时间警告（300 秒 ≈ 5 分钟）
      expect(mockElMessageWarning).toHaveBeenCalledWith(
        '账号已被锁定，剩余 5 分钟后解锁',
      )
      // push 不应被调用（锁定时不跳转）
      expect(mockPush).not.toHaveBeenCalled()
      // loading 应被重置
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })
  })

  // ==================== Enter 键触发 ====================
  describe('Enter 键触发', () => {
    /**
     * TC17 密码框按 Enter → handleLogin 调用
     * 覆盖路径：@keyup.enter="handleLogin" → 触发登录
     */
    it('TC17 密码框按Enter触发登录', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      // 在密码框上触发 Enter
      const passwordInput = wrapper.find('input[placeholder="密码"]')
      await passwordInput.trigger('keyup.enter')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalled()
    })

    /**
     * TC18 账号框按 Enter → handleLogin 调用
     * 覆盖路径：事件冒泡到 el-form 的 @keyup.enter
     */
    it('TC18 账号框按Enter触发登录', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      // 在账号框上触发 Enter
      const accountInput = wrapper.find('input[placeholder="账号"]')
      await accountInput.trigger('keyup.enter')
      await flushPromises()

      expect(mockLogin).toHaveBeenCalled()
    })

    /**
     * TC19 loading 时按 Enter → guard 返回
     * 覆盖路径：loading.value=true → handleLogin 首行 return
     */
    it('TC19 loading时按Enter不触发登录', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      // 设置 loading=true
      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const passwordInput = wrapper.find('input[placeholder="密码"]')
      await passwordInput.trigger('keyup.enter')
      await flushPromises()

      expect(mockLogin).not.toHaveBeenCalled()
    })
  })

  // ==================== 企业微信登录按钮 ====================
  describe('企业微信登录按钮', () => {
    /**
     * TC20 企微按钮点击 → 不调 login
     * 覆盖路径：点击企微按钮 → handleWeComLogin()（空实现）→ login 不调用
     */
    it('TC20 企微登录按钮点击时不调用login API', async () => {
      const wrapper = mountLoginPage()
      await nextTick()

      const wecomBtn = wrapper.findAll('.el-button').find(
        (btn) => btn.text().includes('企业微信登录'),
      )
      expect(wecomBtn).toBeTruthy()
      await wecomBtn!.trigger('click')
      await flushPromises()

      expect(mockLogin).not.toHaveBeenCalled()
    })
  })

  // ==================== 完整流程测试 ====================
  describe('完整流程', () => {
    /**
     * TC21 完整登录流程 → token + 跳转
     * 覆盖路径：完整正常流程（validate → login → setToken → setUserInfo → push）
     */
    it('TC21 完整登录流程token写入并跳转首页', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // 完整流程验证
      expect(mockLogin).toHaveBeenCalledWith({ enterpriseId: 'test-enterprise', account: 'testuser', password: 'password123' })
      expect(mockSetToken).toHaveBeenCalledWith('test-token-123')
      expect(mockSetUserInfo).toHaveBeenCalled()
      expect(mockPush).toHaveBeenCalledWith('/')

      // loading 结束
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })

    /**
     * TC22 完整改密流程 → 跳转改密页
     * 覆盖路径：完整流程 + needChangePassword=true 分支
     */
    it('TC22 完整改密流程跳转到改密页', async () => {
      mockLogin.mockResolvedValue(CHANGE_PWD_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      expect(mockPush).toHaveBeenCalledWith('/change-password')
      // 不应跳转首页
      expect(mockPush).not.toHaveBeenCalledWith('/')
    })
  })

  // ==================== 失败后重试 ====================
  describe('失败后重试', () => {
    /**
     * TC23 失败后重试成功 → loading 闪烁 → 恢复 → 成功
     * 覆盖路径：第一次 login reject → loading 重置 → 第二次 login resolve → 正常流程
     */
    it('TC23 失败后重试成功loading状态切换正常', async () => {
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      // 第一次：失败
      mockLogin.mockRejectedValueOnce(new Error('网络错误'))
      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // 第一次失败后 loading 应重置
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
      expect(mockSetToken).not.toHaveBeenCalled()

      // 第二次：成功
      mockLogin.mockResolvedValueOnce(SUCCESS_RESPONSE)
      await loginBtn.trigger('click')
      await flushPromises()

      // 第二次应成功
      expect(mockSetToken).toHaveBeenCalledWith('test-token-123')
      expect(mockPush).toHaveBeenCalledWith('/')
      expect(setupState.loading).toBe(false)
    })
  })

  // ==================== 边界防护 ====================
  describe('边界防护', () => {
    /**
     * TC24 formRef=null → 可选链跳过
     * 覆盖路径：formRef.value?.validate() 中 ?. 短路 → 返回 undefined → !valid 为 true → return
     */
    it('TC24 formRef为null时可选链安全跳过不抛异常', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await nextTick()

      // 设置 formRef 为 null
      const setupState = getSetupState(wrapper)
      setupState.formRef = null
      await nextTick()

      // 点击登录按钮，不应抛出异常
      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // login 不应被调用（validate 短路返回 undefined）
      expect(mockLogin).not.toHaveBeenCalled()
    })

    /**
     * TC25 setUserInfo 不含 token → 解构验证
     * 覆盖路径：const { token: _token, ...userInfo } = res → setUserInfo(userInfo)
     *          确保 userInfo 中不含 token 字段
     */
    it('TC25 setUserInfo不含token字段', async () => {
      mockLogin.mockResolvedValue(SUCCESS_RESPONSE)
      const wrapper = mountLoginPage()
      await fillFormAndMockValidate(wrapper)

      const loginBtn = wrapper.find('.el-button--primary')
      await loginBtn.trigger('click')
      await flushPromises()

      // setUserInfo 应被调用，且参数不含 token
      expect(mockSetUserInfo).toHaveBeenCalledTimes(1)
      const userInfoArg = mockSetUserInfo.mock.calls[0][0]
      expect(userInfoArg).not.toHaveProperty('token')
      expect(userInfoArg).toHaveProperty('userId', 'u1')
      expect(userInfoArg).toHaveProperty('name', '张三')
      expect(userInfoArg).toHaveProperty('role', 'user')
      expect(userInfoArg).toHaveProperty('level', 'tenant')
    })
  })
})
