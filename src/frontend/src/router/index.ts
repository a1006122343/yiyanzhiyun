/**
 * 易研智云 — 路由配置
 *
 * 功能描述：按模块分组注册路由，配置 beforeEach 守卫（无Token跳转登录、level分流）
 * 作者：易研智云团队
 * 使用场景：main.ts 注册时调用
 */
import { createRouter, createWebHistory } from 'vue-router'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/login/LoginPage.vue'),
    },
    {
      path: '/change-password',
      name: 'ChangePassword',
      component: () => import('@/views/change-password/ChangePasswordPage.vue'),
    },
    {
      path: '/',
      component: () => import('@/components/Layout.vue'),
      children: [
        // 平台管理（仅 R0）
        { path: 'platform', name: 'PlatformDashboard', component: () => import('@/views/platform/PlatformDashboard.vue') },
        { path: 'platform/enterprises', name: 'EnterpriseList', component: () => import('@/views/platform/EnterpriseList.vue') },
        { path: 'platform/enterprises/:id', name: 'EnterpriseDetail', component: () => import('@/views/platform/EnterpriseDetail.vue') },

        // 消息通知
        { path: 'notifications', name: 'Notifications', component: () => import('@/views/notifications/NotificationCenter.vue') },

        // F1 项目管理
        { path: 'projects', name: 'ProjectList', component: () => import('@/views/project/ProjectList.vue') },
        { path: 'projects/:code', name: 'ProjectDetail', component: () => import('@/views/project/ProjectDetail.vue') },

        // F2 工时管理
        { path: 'timesheet', name: 'TimesheetFill', component: () => import('@/views/timesheet/TimesheetFill.vue') },
        { path: 'timesheet/approval', name: 'TimesheetApproval', component: () => import('@/views/timesheet/TimesheetApproval.vue') },

        // F3 费用归集
        { path: 'expenses', name: 'ExpenseCenter', component: () => import('@/views/expense/ExpenseCenter.vue') },
        { path: 'expenses/monthly-salary', name: 'MonthlySalary', component: () => import('@/views/expense/MonthlySalary.vue') },

        // F4 辅助账
        { path: 'ledger', name: 'LedgerGenerate', component: () => import('@/views/ledger/LedgerGenerate.vue') },

        // F5 物料资产
        { path: 'material/catalog', name: 'MaterialCatalog', component: () => import('@/views/material/MaterialCatalog.vue') },
        { path: 'material', name: 'MaterialRequisition', component: () => import('@/views/material/MaterialRequisition.vue') },
        { path: 'material/assets', name: 'AssetManage', component: () => import('@/views/material/AssetManage.vue') },
        { path: 'material/intangible', name: 'IntangibleAsset', component: () => import('@/views/material/IntangibleAsset.vue') },
        { path: 'material/equipment-usage', name: 'EquipmentUsage', component: () => import('@/views/material/EquipmentUsage.vue') },

        // F6 驾驶舱
        { path: 'dashboard', name: 'Dashboard', component: () => import('@/views/dashboard/DashboardMain.vue') },

        // F7 系统管理
        { path: 'admin/users', name: 'UserManage', component: () => import('@/views/admin/UserManage.vue') },
        { path: 'admin/roles', name: 'RoleManage', component: () => import('@/views/admin/RoleManage.vue') },
        { path: 'admin/config', name: 'ConfigManage', component: () => import('@/views/admin/ConfigManage.vue') },
        { path: 'admin/audit-logs', name: 'AuditLogs', component: () => import('@/views/admin/AuditLogs.vue') },

        // F8 托管模式
        { path: 'hosted', name: 'HostedMode', component: () => import('@/views/hosted/HostedMode.vue') },
      ],
    },
  ],
})

// 路由守卫：无 Token 跳转登录
router.beforeEach((to, _from) => {
  const token = localStorage.getItem('token')
  if (!token && to.name !== 'Login' && to.name !== 'ChangePassword') {
    return { name: 'Login' }
  }
})

export default router
