/**
 * 易研智云 — 路由配置
 *
 * 功能描述：按模块分组注册路由，配置 beforeEach 守卫（无 Token 跳转登录、level 分流、强制改密）
 * 作者：易研智云团队
 * 使用场景：main.ts 注册时调用
 */
import { createRouter, createWebHistory } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useUserStore } from '@/store/user'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/login/LoginPage.vue'),
      meta: { title: '登录', public: true },
    },
    {
      path: '/change-password',
      name: 'ChangePassword',
      component: () => import('@/views/change-password/ChangePasswordPage.vue'),
      meta: { title: '修改密码', public: true },
    },
    {
      path: '/',
      component: () => import('@/components/Layout.vue'),
      children: [
        // 平台管理（仅 platform 级用户可访问）
        {
          path: 'platform',
          name: 'PlatformDashboard',
          component: () => import('@/views/platform/PlatformDashboard.vue'),
          meta: { title: '平台管理', level: 'platform' },
        },
        {
          path: 'platform/enterprises',
          name: 'EnterpriseList',
          component: () => import('@/views/platform/EnterpriseList.vue'),
          meta: { title: '企业管理', level: 'platform' },
        },
        {
          path: 'platform/enterprises/:id',
          name: 'EnterpriseDetail',
          component: () => import('@/views/platform/EnterpriseDetail.vue'),
          meta: { title: '企业详情', level: 'platform' },
        },

        // 消息通知
        {
          path: 'notifications',
          name: 'Notifications',
          component: () => import('@/views/notifications/NotificationCenter.vue'),
          meta: { title: '消息通知', level: 'tenant' },
        },

        // F1 项目管理
        {
          path: 'projects',
          name: 'ProjectList',
          component: () => import('@/views/project/ProjectList.vue'),
          meta: { title: '项目管理', level: 'tenant' },
        },
        {
          path: 'projects/:project_id',
          name: 'ProjectDetail',
          component: () => import('@/views/project/ProjectDetail.vue'),
          meta: { title: '项目详情', level: 'tenant' },
        },

        // F2 工时管理
        {
          path: 'timesheet',
          name: 'TimesheetFill',
          component: () => import('@/views/timesheet/TimesheetFill.vue'),
          meta: { title: '工时填报', level: 'tenant' },
        },
        {
          path: 'timesheet/approval',
          name: 'TimesheetApproval',
          component: () => import('@/views/timesheet/TimesheetApproval.vue'),
          meta: { title: '工时审批', level: 'tenant' },
        },

        // F3 费用归集
        {
          path: 'expenses',
          name: 'ExpenseCenter',
          component: () => import('@/views/expense/ExpenseCenter.vue'),
          meta: { title: '费用归集', level: 'tenant' },
        },
        {
          path: 'expenses/monthly-salary',
          name: 'MonthlySalary',
          component: () => import('@/views/expense/MonthlySalary.vue'),
          meta: { title: '月度薪酬', level: 'tenant' },
        },

        // F4 辅助账
        {
          path: 'ledger',
          name: 'LedgerGenerate',
          component: () => import('@/views/ledger/LedgerGenerate.vue'),
          meta: { title: '辅助账', level: 'tenant' },
        },

        // F5 物料资产
        {
          path: 'material/catalog',
          name: 'MaterialCatalog',
          component: () => import('@/views/material/MaterialCatalog.vue'),
          meta: { title: '物料目录', level: 'tenant' },
        },
        {
          path: 'material',
          name: 'MaterialRequisition',
          component: () => import('@/views/material/MaterialRequisition.vue'),
          meta: { title: '物料领用', level: 'tenant' },
        },
        {
          path: 'material/assets',
          name: 'AssetManage',
          component: () => import('@/views/material/AssetManage.vue'),
          meta: { title: '资产管理', level: 'tenant' },
        },
        {
          path: 'material/intangible',
          name: 'IntangibleAsset',
          component: () => import('@/views/material/IntangibleAsset.vue'),
          meta: { title: '无形资产', level: 'tenant' },
        },
        {
          path: 'material/equipment-usage',
          name: 'EquipmentUsage',
          component: () => import('@/views/material/EquipmentUsage.vue'),
          meta: { title: '设备使用', level: 'tenant' },
        },

        // F6 驾驶舱
        {
          path: 'dashboard',
          name: 'Dashboard',
          component: () => import('@/views/dashboard/DashboardMain.vue'),
          meta: { title: '风控驾驶舱', level: 'tenant' },
        },

        // F7 系统管理
        {
          path: 'admin/users',
          name: 'UserManage',
          component: () => import('@/views/admin/UserManage.vue'),
          meta: { title: '用户管理', level: 'tenant' },
        },
        {
          path: 'admin/roles',
          name: 'RoleManage',
          component: () => import('@/views/admin/RoleManage.vue'),
          meta: { title: '角色管理', level: 'tenant' },
        },
        {
          path: 'admin/config',
          name: 'ConfigManage',
          component: () => import('@/views/admin/ConfigManage.vue'),
          meta: { title: '配置管理', level: 'tenant' },
        },
        {
          path: 'admin/audit-logs',
          name: 'AuditLogs',
          component: () => import('@/views/admin/AuditLogs.vue'),
          meta: { title: '操作日志', level: 'tenant' },
        },

        // F8 托管模式
        {
          path: 'hosted',
          name: 'HostedMode',
          component: () => import('@/views/hosted/HostedMode.vue'),
          meta: { title: '托管模式', level: 'tenant' },
        },
      ],
    },
    {
      path: '/403',
      name: 'Forbidden',
      component: () => import('@/views/error/ForbiddenPage.vue'),
      meta: { title: '403 无权限', public: true },
    },
    {
      path: '/404',
      name: 'NotFound',
      component: () => import('@/views/error/NotFoundPage.vue'),
      meta: { title: '404 页面不存在', public: true },
    },
    {
      path: '/500',
      name: 'ServerError',
      component: () => import('@/views/error/ServerErrorPage.vue'),
      meta: { title: '500 服务器错误', public: true },
    },
  ],
})

/**
 * 根据用户级别和角色获取默认首页路由
 *
 * platform 用户 → PlatformDashboard；R5 系统管理员 → UserManage；其他租户 → ProjectList
 * @param level - 用户级别（platform / tenant）
 * @param role - 用户角色标识
 * @returns 默认路由名称
 */
function getDefaultRoute(level: string | null | undefined, role: string) {
  if (level === 'platform') {
    return { name: 'PlatformDashboard' }
  }
  if (role === 'R5') {
    return { name: 'UserManage' }
  }
  return { name: 'ProjectList' }
}

/**
 * 全局前置守卫：鉴权 + 页面标题 + 层级保护 + 角色保护
 *
 * 检查顺序：
 * 1. 设置页面标题
 * 2. 公开路由直接放行；已登录访问 login 则重定向首页
 * 3. 无 token → 重定向 /login
 * 4. needChangePassword → 强制跳转 /change-password
 * 5. level 路由保护（platform 路由仅 platform 用户可访问）
 * 6. role 路由保护（普通员工不可访问驾驶舱）
 */
router.beforeEach((to, _from) => {
  // 1. 设置页面标题
  document.title = (to.meta.title as string) || '易研智云'

  const token = localStorage.getItem('token')
  // 运行时调用 useUserStore，避免顶层 import 循环依赖
  const userStore = useUserStore()

  // localStorage fallback（页面刷新后 userInfo 为 null 时使用）
  const userLevel = userStore.userInfo?.level || localStorage.getItem('userLevel') as 'platform' | 'tenant' | null
  const needChangePwd = userStore.userInfo?.needChangePassword ?? (localStorage.getItem('needChangePassword') === 'true')
  const userRole = userStore.userInfo?.role || localStorage.getItem('userRole') || ''

  // 2. 公开路由直接放行；已登录访问 login → 重定向首页
  if (to.meta.public) {
    if (token && to.name === 'Login' && !needChangePwd) {
      return getDefaultRoute(userLevel, userRole)
    }
    return true
  }

  // 3. 无 token → 重定向 /login
  if (!token) {
    return { name: 'Login' }
  }

  // 5. needChangePassword → 强制跳转 /change-password（优先于根路径跳转，避免双重重定向）
  if (needChangePwd && to.name !== 'ChangePassword') {
    return { name: 'ChangePassword' }
  }

  // 6. 根路径 `/` 根据角色跳转默认页面（避免无 child 的空白 Layout）
  if (to.path === '/') {
    return getDefaultRoute(userLevel, userRole)
  }

  // 7. level 路由保护
  const routeLevel = to.meta.level as string | undefined
  if (routeLevel && userLevel && routeLevel !== userLevel) {
    ElMessage.error('无权访问该页面')
    return getDefaultRoute(userLevel, userRole)
  }

  // 8. role 路由保护：R2 普通研发人员不可访问驾驶舱及管理类页面
  if (userRole === 'R2' && to.path.startsWith('/dashboard')) {
    ElMessage.error('您没有权限访问该页面')
    return getDefaultRoute(userLevel, userRole)
  }

  return true
})

export default router
