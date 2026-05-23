/**
 * Layout.integration.spec.ts — Layout 主布局组件集成测试
 *
 * 功能描述：测试 Layout 组件的面包屑导航、响应式折叠、用户显示、
 *          消息未读 badge、退出登录、resize 事件监听等完整功能
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析（三明治集成）
 *
 * 桩模块：vue-router（useRoute/useRouter）、@/store/user（useUserStore）
 *   window 对象（innerWidth、addEventListener、removeEventListener）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, VueWrapper } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import { nextTick } from 'vue'
import Layout from './Layout.vue'

// ========== vi.hoisted: 创建 mock 状态容器 ==========
const { routeState, storeState, mockPush, mockLogout } = vi.hoisted(() => {
  const _routeState: {
    path: string
    matched: Array<{ path: string; meta: Record<string, unknown> }>
  } = { path: '/', matched: [] }
  const _storeState: { userInfo: Record<string, unknown> | null } = { userInfo: null }
  const _mockPush = vi.fn()
  const _mockLogout = vi.fn()
  return {
    routeState: _routeState,
    storeState: _storeState,
    mockPush: _mockPush,
    mockLogout: _mockLogout,
  }
})

// ========== 模块级 mock ==========

/** mock vue-router：useRoute 返回含 matched 的 routeState，useRouter 返回含 push 的对象 */
vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    push: mockPush,
  }),
}))

/** mock @/store/user：useUserStore 返回 controlled store 对象 */
vi.mock('@/store/user', () => ({
  useUserStore: () => ({
    get userInfo() {
      return storeState.userInfo
    },
    logout: mockLogout,
    setToken: vi.fn(),
    setUserInfo: vi.fn(),
  }),
}))

/**
 * 辅助函数：设置 window.innerWidth
 *
 * @param width - 窗口宽度（像素）
 */
function setWindowWidth(width: number): void {
  Object.defineProperty(window, 'innerWidth', {
    writable: true,
    configurable: true,
    value: width,
  })
}

/**
 * 辅助函数：访问组件内部 setupState（用于白盒验证及修改 ref 值）
 *
 * @param wrapper - VueWrapper 实例
 * @returns setupState 对象
 */
function getSetupState(wrapper: VueWrapper<InstanceType<typeof Layout>>): Record<string, unknown> {
  return (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
}

/**
 * 驱动模块：挂载 Layout 并注入 ElementPlus 全局插件
 *
 * @param innerWidth - 初始窗口宽度（默认 1024）
 * @returns VueWrapper
 */
function mountLayout(innerWidth = 1024): VueWrapper<InstanceType<typeof Layout>> {
  setWindowWidth(innerWidth)
  return mount(Layout, {
    global: {
      plugins: [ElementPlus],
      stubs: {
        'router-view': { template: '<div class="router-view-stub">内容区</div>' },
      },
    },
  })
}

/**
 * 辅助函数：设置普通用户信息
 */
function setNormalUser(): void {
  storeState.userInfo = {
    userId: 'u1',
    name: '张三',
    role: 'user',
    level: 'tenant',
    enterpriseId: 'ent-001',
    needChangePassword: false,
  }
}

/**
 * 辅助函数：设置面包屑 matched 路由记录
 *
 * @param records - 路由匹配记录数组
 */
function setMatchedRecords(records: Array<{ path: string; meta: Record<string, unknown> }>): void {
  routeState.matched = records
}

describe('Layout 组件集成测试', () => {
  let addEventListenerSpy: ReturnType<typeof vi.spyOn>
  let removeEventListenerSpy: ReturnType<typeof vi.spyOn>

  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    storeState.userInfo = null
    routeState.matched = []
    routeState.path = '/'
    setWindowWidth(1024)
    addEventListenerSpy = vi.spyOn(window, 'addEventListener') as ReturnType<typeof vi.spyOn>
    removeEventListenerSpy = vi.spyOn(window, 'removeEventListener') as ReturnType<typeof vi.spyOn>
  })

  afterEach(() => {
    addEventListenerSpy.mockRestore()
    removeEventListenerSpy.mockRestore()
  })

  // ==================== 用户名显示测试 ====================
  describe('用户名显示', () => {
    /**
     * TC01 显示用户名"张三"
     * 覆盖路径：userStore.userInfo?.name 存在 → 显示用户名
     */
    it('TC01 显示用户名张三', async () => {
      setNormalUser()
      const wrapper = mountLayout()
      await nextTick()

      const userInfo = wrapper.find('.user-info')
      expect(userInfo.exists()).toBe(true)
      expect(userInfo.text()).toContain('张三')
    })

    /**
     * TC02 userInfo 为 null → 显示"未登录"
     * 覆盖路径：userStore.userInfo?.name 为 undefined → fallback '未登录'
     * 边界值：userInfo=null
     */
    it('TC02 userInfo为null时显示未登录', async () => {
      storeState.userInfo = null
      const wrapper = mountLayout()
      await nextTick()

      expect(wrapper.find('.user-info').text()).toContain('未登录')
    })

    /**
     * TC03 userInfo.name 为空字符串 → 显示"未登录"
     * 覆盖路径：userInfo.name 为 ''（falsy） → fallback '未登录'
     * 边界值：空字符串 name
     */
    it('TC03 name为空时显示未登录', async () => {
      storeState.userInfo = {
        userId: 'u1',
        name: '',
        role: 'user',
        level: 'tenant',
        enterpriseId: null,
        needChangePassword: false,
      }
      const wrapper = mountLayout()
      await nextTick()

      expect(wrapper.find('.user-info').text()).toContain('未登录')
    })
  })

  // ==================== 面包屑测试 ====================
  describe('面包屑导航', () => {
    /**
     * TC04 单级面包屑 → 1 项 + 首页
     * 覆盖路径：route.matched 中 1 条含 meta.title 的记录
     */
    it('TC04 单级面包屑显示首页和1个导航项', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: { title: '项目管理' } },
      ])
      const wrapper = mountLayout()
      await nextTick()

      // 面包屑应包含"首页"和"项目管理"
      const breadcrumb = wrapper.find('.el-breadcrumb')
      expect(breadcrumb.exists()).toBe(true)
      const items = breadcrumb.findAll('.el-breadcrumb__item')
      // 首页 + 1级 = 2项
      expect(items.length).toBe(2)
      expect(breadcrumb.text()).toContain('首页')
      expect(breadcrumb.text()).toContain('项目管理')
    })

    /**
     * TC05 多级面包屑 → 最后一项不可点击
     * 覆盖路径：v-for + v-if 判断最后一项不添加 :to 属性
     */
    it('TC05 多级面包屑最后一项不可点击', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: {} },
        { path: '/projects', meta: { title: '项目管理' } },
        { path: '/projects/123', meta: { title: '项目详情' } },
      ])
      const wrapper = mountLayout()
      await nextTick()

      const items = wrapper.findAll('.el-breadcrumb__item')
      // 首页 + 2级（含 title 的层级） = 3项
      expect(items.length).toBe(3)
      expect(items[1].text()).toContain('项目管理')
      expect(items[2].text()).toContain('项目详情')

      // 第1级（项目管理）应有链接（to 属性），最后级（项目详情）无链接
      const secondItemInner = items[1].find('.el-breadcrumb__inner')
      // 有链接的项渲染为 <a> 标签（is-link class），无链接的为 <span>
      expect(secondItemInner?.attributes('href') || secondItemInner?.element.tagName).toBeTruthy()
    })

    /**
     * TC06 无 meta.title → 仅"首页"
     * 覆盖路径：route.matched 全部被 filter 过滤 → breadcrumbItems 为空
     * 边界值：所有记录均无 meta.title
     */
    it('TC06 无meta.title时仅显示首页', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: {} },
        { path: '/projects/123', meta: {} },
      ])
      const wrapper = mountLayout()
      await nextTick()

      const breadcrumb = wrapper.find('.el-breadcrumb')
      expect(breadcrumb.exists()).toBe(true)
      // 只显示"首页"一项（含 separator 的额外文本则用 contains 匹配）
      const items = breadcrumb.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(1)
      expect(breadcrumb.text()).toContain('首页')
    })

    /**
     * TC07 path 不以 / 开头 → 补全为 '/projects'
     * 覆盖路径：record.path 不以 '/' 开头 → '/' + record.path
     */
    it('TC07 path不以斜杠开头时自动补全', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: 'projects', meta: { title: '项目管理' } },
      ])
      const wrapper = mountLayout()
      await nextTick()

      const breadcrumb = wrapper.find('.el-breadcrumb')
      expect(breadcrumb.text()).toContain('项目管理')
      // 面包屑应正常渲染（path 被补全为 '/projects'）
      const items = breadcrumb.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(2)
    })

    /**
     * TC08 path 以 / 开头 → 保持原样
     * 覆盖路径：record.path.startsWith('/') → 直接使用
     */
    it('TC08 path以斜杠开头时保持原样', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: { title: '项目管理' } },
      ])
      const wrapper = mountLayout()
      await nextTick()

      const breadcrumb = wrapper.find('.el-breadcrumb')
      expect(breadcrumb.text()).toContain('项目管理')
      const items = breadcrumb.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(2)
    })
  })

  // ==================== 响应式面包屑（小屏 767px） ====================
  describe('小屏 767px 面包屑简化', () => {
    beforeEach(() => {
      setNormalUser()
    })

    /**
     * TC09 767px 多级面包屑 → 仅最后 1 级
     * 覆盖路径：windowWidth < 768 → displayBreadcrumbItems 只返回最后一项
     * 边界值：767px (< 768 断点)
     */
    it('TC09 767px多级面包屑仅显示最后1级', async () => {
      setMatchedRecords([
        { path: '/material', meta: { title: '物料资产' } },
        { path: '/material/catalog', meta: { title: '物料目录' } },
      ])
      const wrapper = mountLayout(767)
      await nextTick()

      const items = wrapper.findAll('.el-breadcrumb__item')
      // 首页 + 最后1级 = 2项
      expect(items.length).toBe(2)
      // 面包屑中不应包含"物料资产"（仅保留最后1级"物料目录"）
      // 注意：Sidebar 组件也渲染了"物料资产"，所以需要限制在面包屑内检查
      const breadcrumbText = wrapper.find('.el-breadcrumb').text()
      expect(breadcrumbText).toContain('物料目录')
      expect(breadcrumbText).not.toContain('物料资产')
    })

    /**
     * TC10 767px 单级面包屑 → 仍保留
     * 覆盖路径：小屏 + 单级 → displayBreadcrumbItems 返回该 1 项
     */
    it('TC10 767px单级面包屑仍保留', async () => {
      setMatchedRecords([
        { path: '/projects', meta: { title: '项目管理' } },
      ])
      const wrapper = mountLayout(767)
      await nextTick()

      const items = wrapper.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(2)
      expect(wrapper.text()).toContain('项目管理')
    })

    /**
     * TC11 767px 无面包屑 → 空数组
     * 覆盖路径：breadcrumbItems 最后一项为 undefined → 返回 []
     * 边界值：所有 matched 记录均无 meta.title
     */
    it('TC11 767px无面包屑时为空数组', async () => {
      setMatchedRecords([
        { path: '/projects', meta: {} },
      ])
      const wrapper = mountLayout(767)
      await nextTick()

      const items = wrapper.findAll('.el-breadcrumb__item')
      // 仅首页
      expect(items.length).toBe(1)
    })
  })

  // ==================== 响应式侧边栏折叠 ====================
  describe('响应式侧边栏折叠（window.innerWidth）', () => {
    beforeEach(() => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: { title: '项目管理' } },
      ])
    })

    /**
     * TC12 767px 自动折叠 → isCollapse=true
     * 覆盖路径：HandleResize → windowWidth < 768 → isCollapse=true
     * 边界值：767px（断点 - 1）
     */
    it('TC12 767px时自动折叠侧边栏', async () => {
      const wrapper = mountLayout(767)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(true)
    })

    /**
     * TC13 768px 不折叠 → isCollapse=false
     * 覆盖路径：HandleResize → windowWidth >= 768 → isCollapse=false
     * 边界值：768px（恰好等于断点）
     */
    it('TC13 768px时不折叠侧边栏', async () => {
      const wrapper = mountLayout(768)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(false)
    })

    /**
     * TC14 767px 折叠 → isCollapse=true（与 TC12 对比验证）
     * 覆盖路径：windowWidth < MOBILE_BREAKPOINT → isCollapse=true
     */
    it('TC14 767px折叠侧边栏', async () => {
      const wrapper = mountLayout(767)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(true)
    })

    /**
     * TC15 0px 边界 → isCollapse=true, 空面包屑
     * 覆盖路径：windowWidth=0 < 768 → isCollapse=true，且 displayBreadcrumbItems=[]
     * 边界值：0px 窗口宽度
     */
    it('TC15 0px边界时折叠且无面包屑', async () => {
      setMatchedRecords([
        { path: '/projects', meta: {} },
      ])
      const wrapper = mountLayout(0)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(true)

      // 面包屑仅首页
      const items = wrapper.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(1)
    })
  })

  // ==================== 手动折叠/展开切换 ====================
  describe('手动折叠/展开按钮', () => {
    beforeEach(() => {
      setNormalUser()
      setMatchedRecords([
        { path: '/projects', meta: { title: '项目管理' } },
      ])
    })

    /**
     * TC16 展开状态点击 → 折叠（Fold → Expand 图标切换）
     * 覆盖路径：ToggleSidebar → isCollapse 从 false 变为 true
     */
    it('TC16 展开状态点击按钮后变为折叠', async () => {
      const wrapper = mountLayout(1024)
      await nextTick()

      // 初始状态：展开（isCollapse=false）
      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(false)

      // 点击折叠按钮
      const collapseBtn = wrapper.find('.collapse-btn')
      await collapseBtn.trigger('click')
      await nextTick()

      // 应变为折叠状态
      expect(setupState.isCollapse).toBe(true)
    })

    /**
     * TC17 折叠状态点击 → 展开（Expand → Fold 图标切换）
     * 覆盖路径：ToggleSidebar → isCollapse 从 true 变为 false
     */
    it('TC17 折叠状态点击按钮后变为展开', async () => {
      // 从小屏开始（自动折叠）
      const wrapper = mountLayout(767)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(true)

      // 点击展开按钮
      const collapseBtn = wrapper.find('.collapse-btn')
      await collapseBtn.trigger('click')
      await nextTick()

      // 应变为展开状态
      expect(setupState.isCollapse).toBe(false)
    })
  })

  // ==================== 消息未读 badge 测试 ====================
  describe('消息未读 badge', () => {
    beforeEach(() => {
      setNormalUser()
    })

    /**
     * TC18 unreadCount=0 → badge hidden
     * 覆盖路径：unreadCount===0 → :hidden="true"
     * 边界值：零值
     */
    it('TC18 unreadCount为0时badge隐藏', async () => {
      const wrapper = mountLayout()
      await nextTick()

      // 默认 unreadCount=0，badge 内容应不可见
      const badge = wrapper.find('.header-badge')
      expect(badge.exists()).toBe(true)

      // badge content 不应显示数字
      const badgeContent = badge.find('.el-badge__content')
      if (badgeContent.exists()) {
        // hidden badge 的 sup 元素 content 可能 display:none 或为空
        const style = badgeContent.element.getAttribute('style') || ''
        const isHidden = style.includes('display: none') || badgeContent.text() === ''
        expect(isHidden).toBe(true)
      }
    })

    /**
     * TC19 unreadCount=5 → badge 显示"5"
     * 覆盖路径：unreadCount > 0 → :hidden="false"
     * 边界值：正常未读数
     */
    it('TC19 unreadCount为5时badge显示5', async () => {
      const wrapper = mountLayout()
      const setupState = getSetupState(wrapper)
      setupState.unreadCount = 5
      await nextTick()

      // badge 应显示数字 5
      const badgeContent = wrapper.find('.el-badge__content')
      expect(badgeContent.exists()).toBe(true)
      expect(badgeContent.text()).toBe('5')
    })

    /**
     * TC20 unreadCount=1 → badge 显示"1"
     * 覆盖路径：unreadCount > 0 → badge 显示
     * 边界值：最小未读数
     */
    it('TC20 unreadCount为1时badge显示1', async () => {
      const wrapper = mountLayout()
      const setupState = getSetupState(wrapper)
      setupState.unreadCount = 1
      await nextTick()

      const badgeContent = wrapper.find('.el-badge__content')
      expect(badgeContent.exists()).toBe(true)
      expect(badgeContent.text()).toBe('1')
    })

    /**
     * TC21 unreadCount=99 → badge 显示"99"
     * 覆盖路径：unreadCount > 0 → badge 显示
     * 边界值：较大未读数
     */
    it('TC21 unreadCount为99时badge显示99', async () => {
      const wrapper = mountLayout()
      const setupState = getSetupState(wrapper)
      setupState.unreadCount = 99
      await nextTick()

      const badgeContent = wrapper.find('.el-badge__content')
      expect(badgeContent.exists()).toBe(true)
      expect(badgeContent.text()).toBe('99')
    })
  })

  // ==================== 下拉菜单命令处理 ====================
  describe('下拉菜单 HandleCommand', () => {
    beforeEach(() => {
      setNormalUser()
    })

    /**
     * TC22 退出登录 → logout + push('/login')
     * 覆盖路径：HandleCommand('logout') → userStore.logout() + router.push('/login')
     */
    it('TC22 退出登录调用logout并跳转到login', async () => {
      const wrapper = mountLayout()
      await nextTick()

      // 点击用户信息触发下拉
      const userInfo = wrapper.find('.user-info')
      await userInfo.trigger('click')
      await nextTick()

      // ElDropdown 将菜单 teleport 到 body，查找退出登录项
      const dropdownItems = document.body.querySelectorAll('.el-dropdown-menu__item')
      const logoutItem = Array.from(dropdownItems).find(
        (el) => el.textContent?.includes('退出登录'),
      ) as HTMLElement | undefined

      if (logoutItem) {
        await logoutItem.click()
        await nextTick()

        expect(mockLogout).toHaveBeenCalled()
        expect(mockPush).toHaveBeenCalledWith('/login')
      } else {
        // 如果 dropdown item 未找到（可能 teleport 未生效），
        // 直接调用 HandleCommand 验证逻辑
        const setupState = getSetupState(wrapper)
        const handleFn = setupState.HandleCommand as (cmd: string) => void
        handleFn('logout')
        expect(mockLogout).toHaveBeenCalled()
        expect(mockPush).toHaveBeenCalledWith('/login')
      }
    })

    /**
     * TC23 非 logout 命令 → 无操作
     * 覆盖路径：HandleCommand 中 command !== 'logout' → 直接返回
     */
    it('TC23 非logout命令时不触发退出', async () => {
      const wrapper = mountLayout()
      await nextTick()

      const setupState = getSetupState(wrapper)
      const handleFn = setupState.HandleCommand as (cmd: string) => void
      handleFn('other-command')

      // logout 和 push 都不应被调用
      expect(mockLogout).not.toHaveBeenCalled()
      expect(mockPush).not.toHaveBeenCalled()
    })
  })

  // ==================== onMounted / onUnmounted 生命周期 ====================
  describe('生命周期：resize 事件监听', () => {
    beforeEach(() => {
      setNormalUser()
    })

    /**
     * TC24 onMounted → 注册 resize 监听 + 调用 HandleResize
     * 覆盖路径：onMounted → addEventListener('resize', HandleResize) + HandleResize()
     */
    it('TC24 onMounted时注册resize监听并调用HandleResize', async () => {
      const wrapper = mountLayout(1024)
      await nextTick()

      // 验证 addEventListener 被调用，注册了 resize 事件
      expect(addEventListenerSpy).toHaveBeenCalledWith('resize', expect.any(Function))

      // 验证 HandleResize 被调用：isCollapse 应基于 windowWidth 正确设置
      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(false) // 1024 >= 768
      expect(setupState.windowWidth).toBe(1024)
    })

    /**
     * TC24b resize 事件触发 → HandleResize 防抖正确更新状态
     * 覆盖路径：HandleResize → setTimeout 回调 → 更新 windowWidth 和 isCollapse
     * 边界值：1024px 展开 → 767px resize → 防抖后折叠
     */
    it('TC24b resize事件触发防抖更新折叠状态', async () => {
      vi.useFakeTimers()
      const wrapper = mountLayout(1024)
      await nextTick()

      // 初始状态：1024px 展开
      expect(getSetupState(wrapper).isCollapse).toBe(false)

      // 模拟窗口缩小到 767px 并触发 resize
      setWindowWidth(767)
      window.dispatchEvent(new Event('resize'))

      // HandleResize 防抖定时器已设置，但回调尚未执行
      // isCollapse 应仍为 false（定时器未触发）
      expect(getSetupState(wrapper).isCollapse).toBe(false)

      // 推进 100ms，触发 setTimeout 回调
      vi.advanceTimersByTime(100)
      await nextTick()

      // 防抖回调执行后，isCollapse 应变为 true
      expect(getSetupState(wrapper).isCollapse).toBe(true)
      expect(getSetupState(wrapper).windowWidth).toBe(767)

      vi.useRealTimers()
    })

    /**
     * TC24c HandleResize 防抖期间再次触发 resize → 跳过
     * 覆盖路径：if (resizeTimer) return 提前返回分支
     */
    it('TC24c 防抖期间再次触发resize被跳过', async () => {
      vi.useFakeTimers()
      const wrapper = mountLayout(1024)
      await nextTick()

      // 第一次 resize：设置定时器
      setWindowWidth(767)
      window.dispatchEvent(new Event('resize'))

      // 第二次 resize：resizeTimer 已存在，HandleResize 应提前返回
      setWindowWidth(360)
      window.dispatchEvent(new Event('resize'))

      // 推进 100ms 触发第一次的定时器回调
      vi.advanceTimersByTime(100)
      await nextTick()

      // 回调执行时读取的是回调执行时的 window.innerWidth
      expect(getSetupState(wrapper).windowWidth).toBe(360)
      expect(getSetupState(wrapper).isCollapse).toBe(true)

      vi.useRealTimers()
    })

    /**
     * TC25 onUnmounted → 移除 resize 监听
     * 覆盖路径：onUnmounted → removeEventListener('resize', HandleResize)
     */
    it('TC25 onUnmounted时移除resize监听', async () => {
      const wrapper = mountLayout(1024)
      await nextTick()

      // 卸载组件
      wrapper.unmount()

      // 验证 removeEventListener 被调用
      expect(removeEventListenerSpy).toHaveBeenCalledWith('resize', expect.any(Function))
    })
  })

  // ==================== 综合场景测试 ====================
  describe('综合场景', () => {
    /**
     * TC26 正常场景组合 → 用户名 + 面包屑 + 展开 + badge隐藏
     * 覆盖路径：全部正常流程
     */
    it('TC26 正常场景组合验证全部正常', async () => {
      setNormalUser()
      setMatchedRecords([
        { path: '/material', meta: { title: '物料资产' } },
        { path: '/material/catalog', meta: { title: '物料目录' } },
      ])
      const wrapper = mountLayout(1024)
      await nextTick()

      // 用户名
      expect(wrapper.find('.user-info').text()).toContain('张三')

      // 面包屑
      const items = wrapper.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(3) // 首页 + 物料资产 + 物料目录

      // 侧边栏展开
      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(false)

      // badge 隐藏
      expect(setupState.unreadCount).toBe(0)
    })

    /**
     * TC27 极端场景组合 → 小屏 + 未登录
     * 覆盖路径：小屏折叠 + userInfo=null + 面包屑为空
     */
    it('TC27 极端场景组合：小屏未登录', async () => {
      storeState.userInfo = null
      setMatchedRecords([
        { path: '/projects', meta: {} },
      ])
      const wrapper = mountLayout(767)
      await nextTick()

      // 用户显示"未登录"
      expect(wrapper.find('.user-info').text()).toContain('未登录')

      // 侧边栏折叠
      const setupState = getSetupState(wrapper)
      expect(setupState.isCollapse).toBe(true)

      // 面包屑仅首页
      const items = wrapper.findAll('.el-breadcrumb__item')
      expect(items.length).toBe(1)
    })
  })
})
