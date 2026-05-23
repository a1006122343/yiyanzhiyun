<template>
  <el-menu
    :default-active="route.path"
    :default-openeds="defaultOpeneds"
    :collapse="collapse"
    :router="true"
    class="sidebar"
    background-color="#304156"
    text-color="#bfcbd9"
    active-text-color="#409eff"
  >
    <div class="sidebar-title">{{ collapse ? APP_TITLE_SHORT : APP_TITLE_FULL }}</div>

    <!-- 平台管理（仅 platform 级用户） -->
    <template v-if="userStore.userInfo?.level === 'platform'">
      <el-menu-item index="/platform">
        <el-icon><Monitor /></el-icon>
        <span>平台管理</span>
      </el-menu-item>
      <el-menu-item index="/platform/enterprises">
        <el-icon><OfficeBuilding /></el-icon>
        <span>企业管理</span>
      </el-menu-item>
    </template>

    <!-- 租户菜单（R1-R9） -->
    <template v-if="userStore.userInfo?.level === 'tenant'">
      <template v-for="group in filteredTenantMenus" :key="group.index">
        <!-- 有子菜单 → el-sub-menu -->
        <el-sub-menu v-if="group.children" :index="group.index">
          <template #title>
            <el-icon><component :is="group.icon" /></el-icon>
            <span>{{ group.title }}</span>
          </template>
          <el-menu-item
            v-for="child in group.children"
            :key="child.index"
            :index="child.index"
          >
            <el-icon><component :is="child.icon" /></el-icon>
            <span>{{ child.title }}</span>
          </el-menu-item>
        </el-sub-menu>
        <!-- 无子菜单 → el-menu-item -->
        <el-menu-item v-else :index="group.index">
          <el-icon><component :is="group.icon" /></el-icon>
          <span>{{ group.title }}</span>
        </el-menu-item>
      </template>
    </template>
  </el-menu>
</template>

<script setup lang="ts">
/**
 * Sidebar — 侧边栏导航组件
 *
 * 功能描述：根据用户级别渲染平台/租户菜单，物料资产与系统管理使用 el-sub-menu 分组展示，
 *          子菜单根据当前路由自动展开，支持 collapse prop 控制折叠状态
 */
import { computed, type Component } from 'vue'
import { useRoute } from 'vue-router'
import { useUserStore } from '@/store/user'
import {
  Monitor, OfficeBuilding, Folder, Clock, Money,
  Document, Box, DataAnalysis, Connection,
  List, Goods, Tools, MagicStick, VideoCamera,
  UserFilled, Avatar, Setting, DocumentChecked,
} from '@element-plus/icons-vue'

/**
 * 子菜单项配置接口
 */
interface SubMenuItem {
  /** 路由路径（作为 el-menu-item 的 index） */
  index: string
  /** Element Plus 图标组件 */
  icon: Component
  /** 中文标题 */
  title: string
}

/**
 * 菜单组配置接口
 *
 * children 为可选字段：有 children → 渲染 el-sub-menu；无 children → 渲染 el-menu-item
 */
interface MenuGroup {
  /** 路由路径（作为 el-menu-item 或 el-sub-menu 的 index） */
  index: string
  /** Element Plus 图标组件 */
  icon: Component
  /** 中文标题 */
  title: string
  /** 子菜单项数组，存在时渲染为 el-sub-menu */
  children?: SubMenuItem[]
}

/** 应用品牌名称（完整版） */
const APP_TITLE_FULL = '易研智云'

/** 应用品牌名称（折叠时的缩写） */
const APP_TITLE_SHORT = '易'

/**
 * 租户菜单组配置数组
 *
 * 物料资产和系统管理包含子菜单，其他模块为独立菜单项
 */
const TENANT_MENU_GROUPS: MenuGroup[] = [
  { index: '/projects', icon: Folder, title: '项目管理' },
  { index: '/timesheet', icon: Clock, title: '工时管理' },
  { index: '/expenses', icon: Money, title: '费用归集' },
  { index: '/ledger', icon: Document, title: '辅助账' },
  {
    index: '/material',
    icon: Box,
    title: '物料资产',
    children: [
      { index: '/material/catalog', icon: List, title: '物料目录' },
      { index: '/material', icon: Goods, title: '物料领用' },
      { index: '/material/assets', icon: Tools, title: '资产管理' },
      { index: '/material/intangible', icon: MagicStick, title: '无形资产' },
      { index: '/material/equipment-usage', icon: VideoCamera, title: '设备使用' },
    ],
  },
  { index: '/dashboard', icon: DataAnalysis, title: '风控驾驶舱' },
  {
    index: '/admin',
    icon: Setting,
    title: '系统管理',
    children: [
      { index: '/admin/users', icon: UserFilled, title: '用户管理' },
      { index: '/admin/roles', icon: Avatar, title: '角色管理' },
      { index: '/admin/config', icon: Setting, title: '配置管理' },
      { index: '/admin/audit-logs', icon: DocumentChecked, title: '操作日志' },
    ],
  },
  { index: '/hosted', icon: Connection, title: '托管模式' },
]

/**
 * Sidebar 组件 Props 接口
 */
interface SidebarProps {
  /** 侧边栏折叠状态，true 表示折叠（宽度 64px），false 表示展开（宽度 220px） */
  collapse: boolean
}

defineProps<SidebarProps>()

const route = useRoute()
const userStore = useUserStore()

/** 用户角色 — store 优先，localStorage 兜底（页面刷新后还原） */
const userRole = computed(() => userStore.userInfo?.role || localStorage.getItem('userRole') || '')

/**
 * 按角色过滤后的租户菜单
 *
 * 普通员工隐藏"风控驾驶舱"菜单项
 */
const filteredTenantMenus = computed(() => {
  if (userRole.value === '普通员工') {
    return TENANT_MENU_GROUPS.filter(g => g.index !== '/dashboard')
  }
  return TENANT_MENU_GROUPS
})

/** 需要作为 el-sub-menu 的父级路由前缀集合，用于判断 defaultOpeneds */
const PARENT_ROUTES = new Set(['/material', '/admin'])

/**
 * 当前需要展开的父菜单 index 数组
 *
 * 从 route.path 提取一级路径前缀（如 /material/catalog → /material），
 * 仅当该前缀属于已知父级路由时才纳入数组，确保子菜单自动展开
 */
const defaultOpeneds = computed<string[]>(() => {
  // 尝试匹配 /xxx/yyy 格式，提取 /xxx 作为父级前缀
  const secondSlash = route.path.indexOf('/', 1)
  const parentPath = secondSlash > 0 ? route.path.slice(0, secondSlash) : route.path
  return PARENT_ROUTES.has(parentPath) ? [parentPath] : []
})
</script>

<style scoped>
.sidebar {
  --sidebar-width: 220px;
  width: var(--sidebar-width);
  height: 100vh;
  overflow-y: auto;
  border-right: none;
  transition: width 0.3s;
}

/* 折叠状态下由 el-menu 自动收缩宽度，此处覆盖确保过渡动画一致 */
.sidebar.el-menu--collapse {
  --sidebar-width: 64px;
  width: var(--sidebar-width);
}

.sidebar-title {
  width: var(--sidebar-width);
  height: 60px;
  line-height: 60px;
  text-align: center;
  color: #fff;
  font-size: 18px;
  font-weight: bold;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
  overflow: hidden;
  white-space: nowrap;
  transition: width 0.3s;
}
</style>
