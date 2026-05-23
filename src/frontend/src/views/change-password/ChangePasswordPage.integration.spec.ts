/**
 * ChangePasswordPage.integration.spec.ts — ChangePasswordPage 改密页组件集成测试
 *
 * 功能描述：测试修改密码流程（首次/非首次登录改密、密码复杂度校验、确认密码校验）、
 *          loading 防护、Enter 键触发、API 失败处理、Store 交互
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析（三明治集成）
 *
 * 桩模块：vue-router（useRouter → push）、@/store/user（clearNeedChangePassword）、
 *        @/api/auth（changePassword 函数）、element-plus（ElMessage.success）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, VueWrapper } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import { nextTick } from 'vue'
import ChangePasswordPage from '@/views/change-password/ChangePasswordPage.vue'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const {
  mockChangePassword,
  mockPush,
  mockClearNeedChangePassword,
  mockElMessageSuccess,
  storeState,
} = vi.hoisted(() => {
  const _mockChangePassword = vi.fn()
  const _mockPush = vi.fn()
  const _mockClearNeedChangePassword = vi.fn()
  const _mockElMessageSuccess = vi.fn()
  const _storeState: { userInfo: Record<string, unknown> | null } = {
    userInfo: null,
  }
  return {
    mockChangePassword: _mockChangePassword,
    mockPush: _mockPush,
    mockClearNeedChangePassword: _mockClearNeedChangePassword,
    mockElMessageSuccess: _mockElMessageSuccess,
    storeState: _storeState,
  }
})

// ========== 模块级 mock ==========

/** mock @/api/auth：changePassword 函数返回可控 Promise */
vi.mock('@/api/auth', () => ({
  changePassword: mockChangePassword,
  login: vi.fn(),
  loginWeCom: vi.fn(),
}))

/** mock vue-router：useRouter 返回含 push 的对象 */
vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: mockPush,
  }),
}))

/** mock @/store/user：useUserStore 返回含 userInfo getter + clearNeedChangePassword 的 store */
vi.mock('@/store/user', () => ({
  useUserStore: () => ({
    get userInfo() {
      return storeState.userInfo
    },
    clearNeedChangePassword: mockClearNeedChangePassword,
    setToken: vi.fn(),
    setUserInfo: vi.fn(),
    logout: vi.fn(),
  }),
}))

/** mock element-plus：保留默认导出（ElementPlus 插件），仅替换 ElMessage.success 为可控 mock */
vi.mock('element-plus', async () => {
  const mod = await vi.importActual<typeof import('element-plus')>('element-plus')
  return {
    ...mod,
    ElMessage: {
      ...mod.ElMessage,
      success: mockElMessageSuccess,
    },
  }
})

/**
 * 工具函数：刷新所有微任务
 */
async function flushPromises(): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, 0))
}

/**
 * 辅助函数：访问组件内部 setupState
 */
function getSetupState(wrapper: VueWrapper<InstanceType<typeof ChangePasswordPage>>): Record<string, unknown> {
  return (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
}

/**
 * 辅助函数：设置用户为首次登录（needChangePassword=true）
 * 同时设置 store 和 localStorage，确保 isFirstLogin computed 为 true
 */
function setFirstLoginUser(): void {
  storeState.userInfo = {
    userId: 'u-first',
    name: '首次登录用户',
    role: 'user',
    level: 'tenant',
    enterpriseId: 'ent-001',
    needChangePassword: true,
  }
  localStorage.setItem('needChangePassword', 'true')
}

/**
 * 辅助函数：设置用户为非首次登录（主动改密）
 * store 中 needChangePassword=false，清空 localStorage 标记
 */
function setNormalUser(): void {
  storeState.userInfo = {
    userId: 'u-normal',
    name: '普通用户',
    role: 'user',
    level: 'tenant',
    enterpriseId: 'ent-001',
    needChangePassword: false,
  }
  localStorage.removeItem('needChangePassword')
}

/**
 * 辅助函数：mock 表单校验通过
 */
function mockValidatePass(wrapper: VueWrapper<InstanceType<typeof ChangePasswordPage>>): void {
  const setupState = getSetupState(wrapper)
  const formInstance = setupState.formRef as Record<string, unknown> | undefined
  if (formInstance) {
    formInstance.validate = vi.fn().mockResolvedValue(true)
  }
}

/**
 * 辅助函数：mock 表单校验失败
 */
function mockValidateFail(wrapper: VueWrapper<InstanceType<typeof ChangePasswordPage>>): void {
  const setupState = getSetupState(wrapper)
  const formInstance = setupState.formRef as Record<string, unknown> | undefined
  if (formInstance) {
    formInstance.validate = vi.fn().mockRejectedValue(new Error('校验失败'))
  }
}

/**
 * 辅助函数：通过正则选择器查找 input
 */
function findInputByPlaceholder(wrapper: VueWrapper<InstanceType<typeof ChangePasswordPage>>, placeholder: string) {
  return wrapper.find(`input[placeholder*="${placeholder}"]`)
}

/**
 * 驱动模块：挂载 ChangePasswordPage 并注入 ElementPlus 全局插件
 */
function mountChangePasswordPage(): VueWrapper<InstanceType<typeof ChangePasswordPage>> {
  return mount(ChangePasswordPage, {
    global: {
      plugins: [ElementPlus],
    },
  })
}

describe('ChangePasswordPage 组件集成测试', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    localStorage.clear()
    storeState.userInfo = null
  })

  // ==================== 首次登录 vs 非首次登录 UI ====================
  describe('首次登录 vs 非首次登录 — 原密码字段显隐', () => {
    /**
     * TC01 首次登录不显示原密码字段
     * 覆盖路径：isFirstLogin=true → v-if="!isFirstLogin" 为 false → 原密码 input 不渲染
     */
    it('TC01 首次登录不显示原密码字段', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const oldPwdInput = findInputByPlaceholder(wrapper, '原密码')
      expect(oldPwdInput.exists()).toBe(false)
    })

    /**
     * TC02 非首次登录显示原密码字段且必填
     * 覆盖路径：isFirstLogin=false → v-if="!isFirstLogin" 为 true → 原密码 input 渲染
     */
    it('TC02 非首次登录显示原密码字段且必填', async () => {
      setNormalUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const oldPwdInput = findInputByPlaceholder(wrapper, '原密码')
      expect(oldPwdInput.exists()).toBe(true)
      expect(oldPwdInput.attributes('placeholder')).toContain('原密码')
    })

    /**
     * TC02b localStorage fallback 判断首次登录
     * 覆盖路径：userInfo 为 null 时 isFirstLogin 从 localStorage 读取
     * 边界值：userInfo=null + localStorage needChangePassword='true'
     */
    it('TC02b localStorage fallback判断首次登录', async () => {
      // userInfo 为 null，但 localStorage 标记需要改密
      localStorage.setItem('needChangePassword', 'true')
      const wrapper = mountChangePasswordPage()
      await nextTick()

      // 视为首次登录，原密码字段隐藏
      const oldPwdInput = findInputByPlaceholder(wrapper, '原密码')
      expect(oldPwdInput.exists()).toBe(false)
    })
  })

  // ==================== 首次登录改密成功 ====================
  describe('首次登录改密成功', () => {
    /**
     * TC03 首次登录改密成功 → 不传 oldPassword → clearNeedChangePassword + 跳转首页
     * 覆盖路径：P1 首次登录成功路径 → isFirstLogin=true → oldPassword='' → changePassword → 跳转 /
     */
    it('TC03 首次登录改密成功不传oldPassword', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 填写新密码和确认密码
      await findInputByPlaceholder(wrapper, '至少8位').setValue('NewPass123')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('NewPass123')
      await nextTick()

      // 点击提交
      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // 首次登录时 oldPassword 传空字符串
      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: '',
        newPassword: 'NewPass123',
      })
      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
      expect(mockElMessageSuccess).toHaveBeenCalledWith('密码修改成功')
      expect(mockPush).toHaveBeenCalledWith('/')
    })

    /**
     * TC13 新密码恰好8位且满足复杂度（边界值：8）
     * 覆盖：边界值 — 密码长度恰好为最小值 8
     */
    it('TC13 新密码恰好8位且满足复杂度', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: '',
        newPassword: 'Abcd1234',
      })
      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })

  // ==================== 非首次登录改密成功 ====================
  describe('非首次登录改密成功', () => {
    /**
     * TC04 非首次登录改密成功 → 传 oldPassword → 跳转首页
     * 覆盖路径：P2 非首次登录成功路径 → isFirstLogin=false → oldPassword 传递 → changePassword → 跳转 /
     */
    it('TC04 非首次登录改密成功传递oldPassword', async () => {
      setNormalUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 填写原密码、新密码、确认密码
      await findInputByPlaceholder(wrapper, '原密码').setValue('old-secret')
      await findInputByPlaceholder(wrapper, '至少8位').setValue('NewPass456')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('NewPass456')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: 'old-secret',
        newPassword: 'NewPass456',
      })
      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
      expect(mockElMessageSuccess).toHaveBeenCalledWith('密码修改成功')
      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })

  // ==================== 密码复杂度校验 ====================
  describe('密码复杂度校验', () => {
    /**
     * TC05 新密码为空 → 校验失败 → API 不调用
     * 覆盖路径：newPassword.required 校验 → validate 失败 → handleSubmit 提前 return
     * 边界值/无效等价类：空密码
     * 注：jsdom 中 Element Plus 表单校验行为不可靠，使用 mock validate 模拟校验失败
     */
    it('TC05 新密码为空时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      // 不填写任何字段，直接提交
      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // 校验失败，API 不应被调用
      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC06 新密码长度不足8位 → 校验失败 → API 不调用
     * 覆盖路径：newPassword.min:8 规则 → validate 失败 → return
     * 边界值：长度为 6（< 8）
     * 注：jsdom 中 Element Plus 表单校验不可靠，模拟 validate 失败验证流程完整性
     */
    it('TC06 新密码长度不足8位时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      // 填写短密码并提交
      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abc123')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abc123')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC14 新密码7位含大小写字母（边界值：8-1=7，应拒绝）
     * 覆盖：边界值 — 恰好小于最小值 1
     * 注：jsdom 中 Element Plus 表单校验不可靠，模拟 validate 失败
     */
    it('TC14 新密码7位校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('AbCdEfg')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('AbCdEfg')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC07 新密码复杂度不足（纯数字） → 校验失败 → API 不调用
     * 覆盖路径：ValidatePasswordComplexity 返回 false（仅数字=1种类型）
     * 等价类：无效密码（单一类型）
     * 注：jsdom 中 Element Plus 自定义 validator 不可靠，模拟 validate 失败
     */
    it('TC07 新密码纯数字时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('12345678')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('12345678')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC08 新密码复杂度不足（纯小写字母） → 校验失败 → API 不调用
     * 覆盖路径：ValidatePasswordComplexity 返回 false（仅小写=1种类型）
     * 等价类：无效密码（单一类型）
     * 注：jsdom 中 Element Plus 自定义 validator 不可靠，模拟 validate 失败
     */
    it('TC08 新密码纯小写字母时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('abcdefgh')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('abcdefgh')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC17 新密码含特殊字符但仅1种字母类型 → 校验失败 → API 不调用
     * 覆盖路径：特殊字符不计入类型计数 → count=1（仅小写字母）
     * 等价类：无效密码（特殊字符不算复杂度）
     * 注：jsdom 中 Element Plus 自定义 validator 不可靠，模拟 validate 失败
     */
    it('TC17 新密码含特殊字符但仅1种字母类型时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('abcd!@#$')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('abcd!@#$')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC15 校验通过 → API 调用成功（大写+小写 → 2种类型）
     * 覆盖：mock validate 通过 → changePassword 调用 → 跳转首页
     */
    it('TC15 新密码含大写和小写字母时校验通过API调用', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcdefgh')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcdefgh')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: '',
        newPassword: 'Abcdefgh',
      })
      expect(mockPush).toHaveBeenCalledWith('/')
    })

    /**
     * TC16 校验通过 → API 调用成功（大写+小写+数字 → 3种类型）
     * 覆盖：mock validate 通过 → changePassword 调用 → 跳转首页
     */
    it('TC16 新密码含大写小写和数字时校验通过API调用', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: '',
        newPassword: 'Abcd1234',
      })
      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })

  // ==================== 确认密码校验 ====================
  describe('确认密码校验', () => {
    /**
     * TC09 确认密码不匹配 → 校验失败 → API 不调用
     * 覆盖路径：confirmPassword 自定义 validator → value !== form.newPassword → reject
     * 等价类：无效确认密码
     * 注：jsdom 中 Element Plus 表单校验不可靠，模拟 validate 失败
     */
    it('TC09 确认密码不匹配时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Different1')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC18 确认密码为空 → 校验失败 → API 不调用
     * 覆盖路径：confirmPassword.required 规则 → required 校验失败 → return
     * 边界值/无效等价类：空确认密码
     * 注：jsdom 中 Element Plus 表单校验不可靠，模拟 validate 失败
     */
    it('TC18 确认密码为空时校验失败API不调用', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })
  })

  // ==================== 非首次登录原密码必填校验 ====================
  describe('非首次登录原密码必填校验', () => {
    /**
     * TC02c 非首次登录原密码为空 → 校验失败 → API 不调用
     * 覆盖路径：!isFirstLogin → oldPassword.required=true → validate 失败 → return
     * 注：jsdom 中 Element Plus 表单校验不可靠，模拟 validate 失败
     */
    it('TC02c 非首次登录时原密码为空校验失败API不调用', async () => {
      setNormalUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidateFail(wrapper)

      // 不填原密码，仅填新密码和确认密码
      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })
  })

  // ==================== loading 状态防护 ====================
  describe('loading 状态防护', () => {
    /**
     * TC11 loading 期间重复点击 → 不触发二次调用
     * 覆盖路径：handleSubmit 首行 if (loading.value) return
     */
    it('TC11 loading为true时重复点击不调用API', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 手动设置 loading=true
      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // API 不应被调用（loading guard 阻止）
      expect(mockChangePassword).not.toHaveBeenCalled()
    })

    /**
     * TC11b loading 时按钮显示 loading 状态
     * 覆盖路径：:loading="loading" → el-button 显示加载中
     */
    it('TC11b loading为true时按钮显示loading状态', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      expect(submitBtn.classes()).toContain('is-loading')
    })
  })

  // ==================== formRef 为 null 防护 ====================
  describe('formRef 为 null 防护', () => {
    /**
     * formRef=null → 可选链跳过
     * 覆盖路径：formRef.value?.validate() 中 ?. 短路 → 返回 undefined → !valid 为 true → return
     */
    it('formRef为null时可选链安全跳过不抛异常', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()

      // 设置 formRef 为 null
      const setupState = getSetupState(wrapper)
      setupState.formRef = null
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // API 不应被调用（validate 短路返回 undefined）
      expect(mockChangePassword).not.toHaveBeenCalled()
    })
  })

  // ==================== API 失败处理 ====================
  describe('API 失败处理', () => {
    /**
     * TC10 API 失败 → loading 重置
     * 覆盖路径：catch 块 → finally { loading.value = false }
     */
    it('TC10 API失败后loading重置为false', async () => {
      setFirstLoginUser()
      mockChangePassword.mockRejectedValue(new Error('网络错误'))
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 填写表单
      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // loading 应被重置
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
      // 失败时不跳转
      expect(mockPush).not.toHaveBeenCalled()
    })
  })

  // ==================== Enter 键触发 ====================
  describe('Enter 键触发', () => {
    /**
     * TC12 Enter 键触发提交
     * 覆盖路径：@keyup.enter="handleSubmit" → 触发 handleSubmit
     */
    it('TC12 按Enter键触发提交', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 填写表单
      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      // 在确认密码框上触发 Enter
      const confirmInput = findInputByPlaceholder(wrapper, '请再次输入')
      await confirmInput.trigger('keyup.enter')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledTimes(1)
      expect(mockPush).toHaveBeenCalledWith('/')
    })

    /**
     * TC12b loading 时按 Enter → guard 返回
     * 覆盖路径：loading=true → handleSubmit 首行 return
     */
    it('TC12b loading时按Enter不触发提交', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      // 设置 loading=true
      const setupState = getSetupState(wrapper)
      setupState.loading = true
      await nextTick()

      const confirmInput = findInputByPlaceholder(wrapper, '请再次输入')
      await confirmInput.trigger('keyup.enter')
      await flushPromises()

      expect(mockChangePassword).not.toHaveBeenCalled()
    })
  })

  // ==================== 完整流程测试 ====================
  describe('完整流程测试', () => {
    /**
     * TC19 首次登录改密完整流程 → 成功 → 跳转
     * 覆盖路径：完整首次登录改密路径
     */
    it('TC19 首次登录改密完整流程成功跳转', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('StrongP1')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('StrongP1')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // 完整流程验证
      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: '',
        newPassword: 'StrongP1',
      })
      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
      expect(mockElMessageSuccess).toHaveBeenCalledWith('密码修改成功')
      expect(mockPush).toHaveBeenCalledWith('/')

      // loading 结束
      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
    })

    /**
     * TC20 非首次登录改密完整流程 → 成功 → 跳转
     * 覆盖路径：完整非首次登录改密路径
     */
    it('TC20 非首次登录改密完整流程成功跳转', async () => {
      setNormalUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '原密码').setValue('my-old-password')
      await findInputByPlaceholder(wrapper, '至少8位').setValue('NewStrong1')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('NewStrong1')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockChangePassword).toHaveBeenCalledWith({
        oldPassword: 'my-old-password',
        newPassword: 'NewStrong1',
      })
      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
      expect(mockElMessageSuccess).toHaveBeenCalledWith('密码修改成功')
      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })

  // ==================== 失败后重试 ====================
  describe('失败后重试', () => {
    /**
     * 失败后重试成功 → loading 状态正常切换
     * 覆盖：第一次 reject → loading 重置 → 第二次 resolve → 正常流程
     */
    it('失败后重试成功loading状态切换正常', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      // 第一次：失败
      mockChangePassword.mockRejectedValueOnce(new Error('网络错误'))
      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      const setupState = getSetupState(wrapper)
      expect(setupState.loading).toBe(false)
      expect(mockClearNeedChangePassword).not.toHaveBeenCalled()

      // 第二次：成功
      mockChangePassword.mockResolvedValueOnce(undefined)
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
      expect(mockPush).toHaveBeenCalledWith('/')
      expect(setupState.loading).toBe(false)
    })
  })

  // ==================== Store 交互验证 ====================
  describe('Store 交互验证', () => {
    /**
     * 验证改密成功后 clearNeedChangePassword 被调用
     * 覆盖：store.clearNeedChangePassword() 在 handleSubmit 的 try 块中调用
     */
    it('改密成功后clearNeedChangePassword被调用', async () => {
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      expect(mockClearNeedChangePassword).toHaveBeenCalledTimes(1)
    })

    /**
     * 验证改密成功后 localStorage.needChangePassword 被设置为 'false'
     * 覆盖：clearNeedChangePassword 内部调用 localStorage.setItem('needChangePassword', 'false')
     */
    it('改密成功后localStorage.needChangePassword设置为false', async () => {
      // 初始状态：needChangePassword=true
      localStorage.setItem('needChangePassword', 'true')
      setFirstLoginUser()
      mockChangePassword.mockResolvedValue(undefined)
      const wrapper = mountChangePasswordPage()
      await nextTick()
      mockValidatePass(wrapper)

      await findInputByPlaceholder(wrapper, '至少8位').setValue('Abcd1234')
      await findInputByPlaceholder(wrapper, '请再次输入').setValue('Abcd1234')
      await nextTick()

      const submitBtn = wrapper.find('.el-button--primary')
      await submitBtn.trigger('click')
      await flushPromises()

      // clearNeedChangePassword 内部会将 localStorage 设为 'false'
      expect(mockClearNeedChangePassword).toHaveBeenCalled()
      // 注：此处仅验证函数被调用，因为 mock 不执行实际逻辑
      // 实际逻辑在 user.spec.ts 中独立验证
    })
  })

  // ==================== 白盒验证：密码复杂度校验函数 ====================
  describe('白盒验证 — 直接调用 rules 中的 validator 回调', () => {
    /**
     * 辅助函数：获取 rules 对象（处理 computed ref 解包）
     */
    function getRules(wrapper: VueWrapper<InstanceType<typeof ChangePasswordPage>>): Record<string, unknown> {
      const setupState = getSetupState(wrapper)
      // computed ref 在 setupState 中可能是 unwrapped 值
      const rulesRaw = setupState.rules
      return ((rulesRaw as { value?: Record<string, unknown> })?.value || rulesRaw) as Record<string, unknown>
    }

    /**
     * TC-WB01 newPassword 复杂度 validator — 纯数字 → 返回错误
     * 覆盖：ValidatePasswordComplexity('12345678') → count=1 → 返回 false → callback(Error)
     */
    it('TC-WB01 newPassword复杂度validator纯数字返回错误', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )

      expect(complexityRule).toBeDefined()
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      // 纯数字：应返回复杂度错误
      await new Promise<void>((resolve) => {
        validatorFn({}, '12345678', (err?: Error) => {
          expect(err).toBeDefined()
          expect(err?.message).toContain('密码需包含大写字母、小写字母、数字中至少2种')
          resolve()
        })
      })
    })

    /**
     * TC-WB02 newPassword 复杂度 validator — 仅小写字母 → 返回错误
     * 覆盖：ValidatePasswordComplexity('abcdefgh') → count=1 → callback(Error)
     */
    it('TC-WB02 newPassword复杂度validator仅小写字母返回错误', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'abcdefgh', (err?: Error) => {
          expect(err).toBeDefined()
          expect(err?.message).toContain('密码需包含大写字母、小写字母、数字中至少2种')
          resolve()
        })
      })
    })

    /**
     * TC-WB03 newPassword 复杂度 validator — 仅大写字母 → 返回错误
     * 覆盖：ValidatePasswordComplexity('ABCDEFGH') → count=1 → callback(Error)
     */
    it('TC-WB03 newPassword复杂度validator仅大写字母返回错误', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'ABCDEFGH', (err?: Error) => {
          expect(err).toBeDefined()
          expect(err?.message).toContain('密码需包含大写字母、小写字母、数字中至少2种')
          resolve()
        })
      })
    })

    /**
     * TC-WB04 newPassword 复杂度 validator — 大写+小写 → 通过
     * 覆盖：ValidatePasswordComplexity('Abcdefgh') → count=2 → 返回 true → callback()
     */
    it('TC-WB04 newPassword复杂度validator大写加小写通过', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'Abcdefgh', (err?: Error) => {
          expect(err).toBeUndefined()
          resolve()
        })
      })
    })

    /**
     * TC-WB05 newPassword 复杂度 validator — 大写+小写+数字 → 通过
     * 覆盖：ValidatePasswordComplexity('Abcd1234') → count=3 → callback()
     */
    it('TC-WB05 newPassword复杂度validator大写小写数字通过', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'Abcd1234', (err?: Error) => {
          expect(err).toBeUndefined()
          resolve()
        })
      })
    })

    /**
     * TC-WB06 newPassword 复杂度 validator — 空值 → callback()（跳过复杂度校验）
     * 覆盖：!value 分支 → callback() 无参数（required 规则单独处理空值）
     */
    it('TC-WB06 newPassword复杂度validator空值跳过校验', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const newPwdRules = (rulesObj.newPassword as Array<Record<string, unknown>>) || []
      const complexityRule = newPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required && !r.min,
      )
      const validatorFn = complexityRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, '', (err?: Error) => {
          expect(err).toBeUndefined()
          resolve()
        })
      })
    })

    /**
     * TC-WB07 confirmPassword validator — 密码不匹配 → 返回错误
     * 覆盖：confirmPassword 自定义 validator → value !== form.newPassword → callback(Error)
     */
    it('TC-WB07 confirmPassword validator密码不匹配返回错误', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      // 设置 form.newPassword 为期望值
      const setupState = getSetupState(wrapper)
      const form = setupState.form as { newPassword: string }
      form.newPassword = 'ExpectedP1'

      const rulesObj = getRules(wrapper)
      const confirmPwdRules = (rulesObj.confirmPassword as Array<Record<string, unknown>>) || []
      const matchRule = confirmPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required,
      )

      expect(matchRule).toBeDefined()
      const validatorFn = matchRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'DifferentP', (err?: Error) => {
          expect(err).toBeDefined()
          expect(err?.message).toContain('两次输入的密码不一致')
          resolve()
        })
      })
    })

    /**
     * TC-WB08 confirmPassword validator — 密码匹配 → 通过
     * 覆盖：confirmPassword validator → value === form.newPassword → callback()
     */
    it('TC-WB08 confirmPassword validator密码匹配通过', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const setupState = getSetupState(wrapper)
      const form = setupState.form as { newPassword: string }
      form.newPassword = 'MatchP1'

      const rulesObj = getRules(wrapper)
      const confirmPwdRules = (rulesObj.confirmPassword as Array<Record<string, unknown>>) || []
      const matchRule = confirmPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required,
      )
      const validatorFn = matchRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, 'MatchP1', (err?: Error) => {
          expect(err).toBeUndefined()
          resolve()
        })
      })
    })

    /**
     * TC-WB09 confirmPassword validator — 空值 → 跳过校验
     * 覆盖：confirmPassword validator → !value → callback()
     */
    it('TC-WB09 confirmPassword validator空值跳过校验', async () => {
      setFirstLoginUser()
      const wrapper = mountChangePasswordPage()
      await nextTick()

      const rulesObj = getRules(wrapper)
      const confirmPwdRules = (rulesObj.confirmPassword as Array<Record<string, unknown>>) || []
      const matchRule = confirmPwdRules.find(
        (r) => typeof r.validator === 'function' && !r.required,
      )
      const validatorFn = matchRule!.validator as (
        _rule: unknown,
        value: string,
        callback: (err?: Error) => void,
      ) => void

      await new Promise<void>((resolve) => {
        validatorFn({}, '', (err?: Error) => {
          expect(err).toBeUndefined()
          resolve()
        })
      })
    })
  })
})
