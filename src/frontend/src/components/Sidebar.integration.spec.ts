/**
 * Sidebar.integration.spec.ts — Sidebar 侧边栏导航组件集成测试
 *
 * 功能描述：测试 Sidebar 组件的菜单渲染（platform/tenant）、折叠状态切换、
 *          defaultOpeneds 子菜单自动展开逻辑、边界条件（userInfo=null/guest）
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析（三明治集成）
 *
 * 桩模块：vue-router（useRoute/useRouter）、@/store/user（useUserStore）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { setActivePinia, createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import { nextTick } from 'vue'
import Sidebar from './Sidebar.vue'

// ========== vi.hoisted: 创建 mock 状态容器（在所有导入之前执行） ==========
const { routeState, storeState } = vi.hoisted(() => {
  const _routeState: { path: string } = { path: '/' }
  const _storeState: { userInfo: Record<string, unknown> | null } = { userInfo: null }
  return {
    routeState: _routeState,
    storeState: _storeState,
  }
})

// ========== 模块级 mock ==========

/** mock vue-router：useRoute 返回 routeState，useRouter 返回含 push 的对象 */
vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    push: vi.fn(),
  }),
}))

/** mock @/store/user：useUserStore 返回 controlled store 对象 */
vi.mock('@/store/user', () => ({
  useUserStore: () => ({
    get userInfo() {
      return storeState.userInfo
    },
    setToken: vi.fn(),
    setUserInfo: vi.fn(),
    logout: vi.fn(),
  }),
}))

/**
 * 驱动模块：挂载 Sidebar 并注入 ElementPlus 全局插件
 *
 * @param collapse - 侧边栏折叠状态
 * @returns VueWrapper
 */
function mountSidebar(collapse = false): ReturnType<typeof mount> {
  return mount(Sidebar, {
    props: { collapse },
    global: {
      plugins: [ElementPlus],
    },
  }) as ReturnType<typeof mount>
}

/**
 * 辅助函数：访问组件内部 setupState（用于白盒验证 computed 值）
 *
 * @param wrapper - VueWrapper 实例
 * @returns setupState 对象
 */
function getSetupState(wrapper: ReturnType<typeof mount>): Record<string, unknown> {
  return (wrapper.vm as unknown as { $: { setupState: Record<string, unknown> } }).$.setupState
}

/**
 * 辅助函数：设置 platform 用户信息
 */
function setPlatformUser(): void {
  storeState.userInfo = {
    level: 'platform',
    userId: 'p1',
    name: '平台管理员',
    role: 'admin',
    enterpriseId: null,
    needChangePassword: false,
  }
}

/**
 * 辅助函数：设置 tenant 用户信息
 */
function setTenantUser(): void {
  storeState.userInfo = {
    level: 'tenant',
    userId: 't1',
    name: '租户用户',
    role: 'user',
    enterpriseId: 'ent-001',
    needChangePassword: false,
  }
}

describe('Sidebar 集成测试', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    storeState.userInfo = null
    routeState.path = '/'
  })

  // ==================== platform 用户菜单 ====================
  describe('platform 用户菜单', () => {
    beforeEach(() => {
      setPlatformUser()
    })

    /**
     * TC01 platform用户展开状态显示完整标题和2个 menu-item
     * 覆盖路径：userInfo.level === 'platform' 分支 → v-if 渲染 platform 菜单
     */
    it('TC01 platform用户展开状态显示完整标题和2个 menu-item', async () => {
      const wrapper = mountSidebar(false)
      await nextTick()

      // 标题：展开状态显示"易研智云"
      const title = wrapper.find('.sidebar-title')
      expect(title.exists()).toBe(true)
      expect(title.text()).toBe('易研智云')

      // 验证 platform 菜单项：文本应包含"平台管理"和"企业管理"
      const text = wrapper.text()
      expect(text).toContain('平台管理')
      expect(text).toContain('企业管理')

      // 验证没有 tenant 菜单项（项目管理不应出现）
      expect(text).not.toContain('项目管理')
    })

    /**
     * TC02 platform用户折叠状态显示简化标题和折叠样式
     * 覆盖路径：collapse=true 分支
     * 边界值：el-menu--collapse class
     */
    it('TC02 platform用户折叠状态显示简化标题和折叠样式', async () => {
      const wrapper = mountSidebar(true)
      await nextTick()

      // 标题：折叠状态显示"易"
      const title = wrapper.find('.sidebar-title')
      expect(title.exists()).toBe(true)
      expect(title.text()).toBe('易')

      // el-menu 应有 collapse 样式类
      const menu = wrapper.find('.el-menu')
      expect(menu.exists()).toBe(true)
      expect(menu.classes()).toContain('el-menu--collapse')
    })

    /**
     * TC03 切换 collapse 状态 → 标题和菜单宽度变化
     * 覆盖路径：collapse prop 的两种状态对比
     */
    it('TC03 collapse切换后标题和菜单宽度变化', async () => {
      // 先挂载为展开状态
      const wrapper = mountSidebar(false)
      await nextTick()
      expect(wrapper.find('.sidebar-title').text()).toBe('易研智云')
      expect(wrapper.find('.el-menu').classes()).not.toContain('el-menu--collapse')

      // 切换为折叠状态（重新挂载）
      wrapper.unmount()
      const wrapper2 = mountSidebar(true)
      await nextTick()
      expect(wrapper2.find('.sidebar-title').text()).toBe('易')
      expect(wrapper2.find('.el-menu').classes()).toContain('el-menu--collapse')
    })
  })

  // ==================== tenant 用户 defaultOpeneds ====================
  describe('tenant 用户 defaultOpeneds 子菜单展开逻辑', () => {
    beforeEach(() => {
      setTenantUser()
    })

    /**
     * TC04 tenant 普通一级菜单 /projects → defaultOpeneds=[]
     * 覆盖路径：route.path 一级路径 /projects 不在 PARENT_ROUTES 中 → 返回 []
     */
    it('TC04 tenant普通一级菜单/projects时defaultOpeneds为空', async () => {
      routeState.path = '/projects'
      const wrapper = mountSidebar(false)
      await nextTick()

      // 白盒验证：defaultOpeneds computed 值应为空数组
      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual([])

      // 所有 sub-menu 不应处于展开状态（aria-expanded !== 'true'）
      const subMenus = wrapper.findAll('.el-sub-menu')
      subMenus.forEach((sm) => {
        expect(sm.element.getAttribute('aria-expanded')).not.toBe('true')
      })
    })

    /**
     * TC05 tenant 子菜单内 /material/catalog → defaultOpeneds=['/material']
     * 覆盖路径：route.path 二级路径 /material/catalog → 提取前缀 /material ∈ PARENT_ROUTES
     */
    it('TC05 tenant子菜单内/material/catalog时defaultOpeneds含/material', async () => {
      routeState.path = '/material/catalog'
      const wrapper = mountSidebar(false)
      await nextTick()

      // 白盒验证：defaultOpeneds computed 值应为 ['/material']
      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual(['/material'])

      // 物料资产 sub-menu 应处于展开状态
      const subMenus = wrapper.findAll('.el-sub-menu')
      const materialSub = subMenus.find((sm) => sm.text().includes('物料资产'))
      expect(materialSub?.element.getAttribute('aria-expanded')).toBe('true')
    })

    /**
     * TC06 tenant 子菜单内 /admin/users → defaultOpeneds=['/admin']
     * 覆盖路径：route.path 二级路径 /admin/users → 提取前缀 /admin ∈ PARENT_ROUTES
     */
    it('TC06 tenant子菜单内/admin/users时defaultOpeneds含/admin', async () => {
      routeState.path = '/admin/users'
      const wrapper = mountSidebar(false)
      await nextTick()

      // 白盒验证：defaultOpeneds computed 值应为 ['/admin']
      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual(['/admin'])

      // 系统管理 sub-menu 应处于展开状态
      const subMenus = wrapper.findAll('.el-sub-menu')
      const adminSub = subMenus.find((sm) => sm.text().includes('系统管理'))
      expect(adminSub?.element.getAttribute('aria-expanded')).toBe('true')
    })

    /**
     * TC07 精确匹配 /material → defaultOpeneds=['/material']
     * 覆盖路径：route.path === '/material'（无第二个斜杠）→ parentPath='/material' ∈ PARENT_ROUTES
     * 边界值：路径恰好等于父级路由前缀
     */
    it('TC07 精确匹配/material时defaultOpeneds含/material', async () => {
      routeState.path = '/material'
      const wrapper = mountSidebar(false)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual(['/material'])
    })

    /**
     * TC08 精确匹配 /admin → defaultOpeneds=['/admin']
     * 覆盖路径：route.path === '/admin' → parentPath='/admin' ∈ PARENT_ROUTES
     * 边界值：路径恰好等于父级路由前缀
     */
    it('TC08 精确匹配/admin时defaultOpeneds含/admin', async () => {
      routeState.path = '/admin'
      const wrapper = mountSidebar(false)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual(['/admin'])
    })

    /**
     * TC09 根路径 / → defaultOpeneds=[]
     * 覆盖路径：route.path === '/' → secondSlash=-1 → parentPath='/' 不在 PARENT_ROUTES
     * 边界值：根路径
     */
    it('TC09 根路径/时defaultOpeneds为空', async () => {
      routeState.path = '/'
      const wrapper = mountSidebar(false)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual([])
    })

    /**
     * TC10 /projects/abc 非子菜单的二级路径 → defaultOpeneds=[]
     * 覆盖路径：route.path 二级路径 /projects/abc → 前缀 /projects 不在 PARENT_ROUTES → 返回 []
     * 边界值：非 admin/material 前缀的二级路径
     */
    it('TC10 /projects/abc非子菜单路径时defaultOpeneds为空', async () => {
      routeState.path = '/projects/abc'
      const wrapper = mountSidebar(false)
      await nextTick()

      const setupState = getSetupState(wrapper)
      expect(setupState.defaultOpeneds).toEqual([])
    })
  })

  // ==================== tenant 用户折叠状态 ====================
  describe('tenant 用户折叠状态', () => {
    beforeEach(() => {
      setTenantUser()
    })

    /**
     * TC11 tenant 折叠状态 → 标题"易"
     * 覆盖路径：tenant 菜单 + collapse=true
     */
    it('TC11 tenant用户折叠状态显示简化标题', async () => {
      routeState.path = '/projects'
      const wrapper = mountSidebar(true)
      await nextTick()

      // 标题应为"易"
      expect(wrapper.find('.sidebar-title').text()).toBe('易')
      expect(wrapper.find('.el-menu').classes()).toContain('el-menu--collapse')
    })
  })

  // ==================== 边界条件：userInfo 为空或非预期值 ====================
  describe('边界条件：userInfo 为空或非预期值', () => {
    /**
     * TC12 userInfo=null → 无菜单项渲染
     * 覆盖路径：v-if="userStore.userInfo?.level === 'platform'" 和 'tenant' 均为 false
     * 边界值：userInfo=null（可选链返回 undefined）
     */
    it('TC12 userInfo为null时无菜单项渲染', async () => {
      storeState.userInfo = null
      const wrapper = mountSidebar(false)
      await nextTick()

      // 标题仍存在（标题不受 userInfo 控制）
      expect(wrapper.find('.sidebar-title').exists()).toBe(true)

      // 无 el-menu-item 和 el-sub-menu 渲染
      // 除了标题，sidebar 内不应有其他导航项（使用 .sidebar > 避免匹配嵌套）
      const menuItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      const subMenus = wrapper.findAll('.el-menu--vertical > .el-sub-menu')
      expect(menuItems.length).toBe(0)
      expect(subMenus.length).toBe(0)
    })

    /**
     * TC13 level='guest' → 无菜单项渲染
     * 覆盖路径：userInfo.level 不为 'platform' 也不为 'tenant' → 两个 v-if 都不渲染
     * 边界值/无效等价类：非预期 level 值
     */
    it('TC13 level为guest时无菜单项渲染', async () => {
      storeState.userInfo = {
        level: 'guest',
        userId: 'g1',
        name: '访客',
        role: 'guest',
        enterpriseId: null,
        needChangePassword: false,
      }
      const wrapper = mountSidebar(false)
      await nextTick()

      const menuItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      const subMenus = wrapper.findAll('.el-menu--vertical > .el-sub-menu')
      expect(menuItems.length).toBe(0)
      expect(subMenus.length).toBe(0)
    })
  })

  // ==================== tenant 菜单结构完整性 ====================
  describe('tenant 菜单结构完整性', () => {
    beforeEach(() => {
      setTenantUser()
    })

    /**
     * TC14 物料资产 sub-menu 结构 → 5 个子项
     * 覆盖路径：tenantMenuGroups 中 /material 的 children 数组渲染
     * 等价类：sub-menu 子项计数
     */
    it('TC14 物料资产sub-menu包含5个子项', async () => {
      routeState.path = '/material'
      const wrapper = mountSidebar(false)
      await nextTick()

      // 查找物料资产 sub-menu 内的 el-menu-item
      const subMenus = wrapper.findAll('.el-sub-menu')
      const materialSub = subMenus.find((sm) => sm.text().includes('物料资产'))
      expect(materialSub).toBeTruthy()

      // sub-menu 内部应有 5 个 el-menu-item（物料目录、物料领用、资产管理、无形资产、设备使用）
      const childItems = materialSub!.findAll('.el-menu-item')
      expect(childItems.length).toBe(5)

      const childTexts = childItems.map((item) => item.text())
      expect(childTexts).toContain('物料目录')
      expect(childTexts).toContain('物料领用')
      expect(childTexts).toContain('资产管理')
      expect(childTexts).toContain('无形资产')
      expect(childTexts).toContain('设备使用')
    })

    /**
     * TC15 系统管理 sub-menu 结构 → 4 个子项
     * 覆盖路径：tenantMenuGroups 中 /admin 的 children 数组渲染
     * 等价类：sub-menu 子项计数
     */
    it('TC15 系统管理sub-menu包含4个子项', async () => {
      routeState.path = '/admin'
      const wrapper = mountSidebar(false)
      await nextTick()

      const subMenus = wrapper.findAll('.el-sub-menu')
      const adminSub = subMenus.find((sm) => sm.text().includes('系统管理'))
      expect(adminSub).toBeTruthy()

      const childItems = adminSub!.findAll('.el-menu-item')
      expect(childItems.length).toBe(4)

      const childTexts = childItems.map((item) => item.text())
      expect(childTexts).toContain('用户管理')
      expect(childTexts).toContain('角色管理')
      expect(childTexts).toContain('配置管理')
      expect(childTexts).toContain('操作日志')
    })

    /**
     * TC16 无 children 的独立 menu-item → 6 个
     * 覆盖路径：tenantMenuGroups 中 children 为 undefined 的项 → 渲染为 el-menu-item
     * 等价类：独立菜单项计数
     */
    it('TC16 无children的独立menu-item共6个', async () => {
      routeState.path = '/projects'
      const wrapper = mountSidebar(false)
      await nextTick()

      // sidebar 根元素的直接子 el-menu-item（非 sub-menu 内），
      // 使用 .sidebar > 选择器避免匹配嵌套 el-menu--inline 内的子项
      const topLevelItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      expect(topLevelItems.length).toBe(6)

      const itemTexts = topLevelItems.map((item) => item.text())
      expect(itemTexts).toContain('项目管理')
      expect(itemTexts).toContain('工时管理')
      expect(itemTexts).toContain('费用归集')
      expect(itemTexts).toContain('辅助账')
      expect(itemTexts).toContain('风控驾驶舱')
      expect(itemTexts).toContain('托管模式')
    })

    /**
     * TC17 全部菜单项 → 2 个 sub-menu + 6 个独立 = 8 个顶级入口，共 15 个 el-menu-item
     * 覆盖路径：完整 tenant 菜单渲染（综合验证）
     * 等价类：全部菜单元素计数
     */
    it('TC17 全部菜单项渲染共15个el-menu-item导航目标', async () => {
      routeState.path = '/projects'
      const wrapper = mountSidebar(false)
      await nextTick()

      // 顶级入口：2 个 el-sub-menu + 6 个 el-menu-item（使用 .sidebar > 避免匹配嵌套）
      const topLevelSubMenus = wrapper.findAll('.el-menu--vertical > .el-sub-menu')
      const topLevelItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      expect(topLevelSubMenus.length).toBe(2)
      expect(topLevelItems.length).toBe(6)

      // 总计 el-menu-item = 6（顶级独立）+ 5（物料资产子项）+ 4（系统管理子项）= 15
      const allItems = wrapper.findAll('.el-menu-item')
      expect(allItems.length).toBe(15)
    })
  })

  // ==================== 角色菜单过滤 ====================
  describe('角色菜单过滤 — 风控驾驶舱权限控制', () => {
    beforeEach(() => {
      routeState.path = '/projects'
    })

    /**
     * TC18 普通员工角色不显示风控驾驶舱菜单
     * 覆盖路径：userRole === '普通员工' → filteredTenantMenus 过滤掉 /dashboard
     */
    it('TC18 普通员工角色不显示风控驾驶舱菜单', async () => {
      storeState.userInfo = {
        level: 'tenant',
        userId: 't2',
        name: '普通员工测试',
        role: '普通员工',
        enterpriseId: 'ent-001',
        needChangePassword: false,
      }
      const wrapper = mountSidebar(false)
      await nextTick()

      const topLevelItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      // 普通员工只有 5 个顶级独立菜单项（风控驾驶舱被隐藏）
      expect(topLevelItems.length).toBe(5)

      const itemTexts = topLevelItems.map((item) => item.text())
      expect(itemTexts).toContain('项目管理')
      expect(itemTexts).toContain('工时管理')
      expect(itemTexts).toContain('费用归集')
      expect(itemTexts).toContain('辅助账')
      expect(itemTexts).toContain('托管模式')
      // 确认风控驾驶舱不在菜单中
      expect(itemTexts).not.toContain('风控驾驶舱')

      // 子菜单（物料资产 + 系统管理）应正常渲染
      const topLevelSubMenus = wrapper.findAll('.el-menu--vertical > .el-sub-menu')
      expect(topLevelSubMenus.length).toBe(2)

      // 总计 = 5 顶级独立 + 5 物料资产 + 4 系统管理 = 14
      const allItems = wrapper.findAll('.el-menu-item')
      expect(allItems.length).toBe(14)
    })

    /**
     * TC19 非普通员工角色显示风控驾驶舱菜单
     * 覆盖路径：userRole !== '普通员工' → 完整菜单（含 /dashboard）
     */
    it('TC19 非普通员工角色显示风控驾驶舱菜单', async () => {
      storeState.userInfo = {
        level: 'tenant',
        userId: 't3',
        name: '管理员',
        role: 'admin',
        enterpriseId: 'ent-001',
        needChangePassword: false,
      }
      const wrapper = mountSidebar(false)
      await nextTick()

      const topLevelItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      // 管理员看到全部 6 个顶级独立菜单项
      expect(topLevelItems.length).toBe(6)

      const itemTexts = topLevelItems.map((item) => item.text())
      expect(itemTexts).toContain('风控驾驶舱')
    })

    /**
     * TC20 localStorage userRole fallback（store.role 为空时从 localStorage 读取角色）
     * 覆盖路径：userRole computed → userStore.userInfo?.role 为空时 → localStorage.getItem('userRole') 兜底
     */
    it('TC20 localStorage userRole fallback为空role时从localStorage读取', async () => {
      // 设置 tenant 用户但 role 为空字符串，触发 localStorage fallback
      storeState.userInfo = {
        level: 'tenant',
        userId: 't4',
        name: 'fallback用户',
        role: '',
        enterpriseId: 'ent-001',
        needChangePassword: false,
      }
      localStorage.setItem('userRole', '普通员工')
      const wrapper = mountSidebar(false)
      await nextTick()

      // 因为 localStorage 中 userRole='普通员工'，风控驾驶舱应被隐藏
      const topLevelItems = wrapper.findAll('.el-menu--vertical > .el-menu-item')
      expect(topLevelItems.length).toBe(5)

      const itemTexts = topLevelItems.map((item) => item.text())
      expect(itemTexts).not.toContain('风控驾驶舱')
    })
  })
})
