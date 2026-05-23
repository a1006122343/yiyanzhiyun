<template>
  <el-container style="height: 100vh">
    <Sidebar :collapse="isCollapse" />
    <el-container>
      <el-header height="60px">
        <div class="header-left">
          <el-icon class="collapse-btn" :size="20" @click="ToggleSidebar">
            <Fold v-if="!isCollapse" />
            <Expand v-else />
          </el-icon>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: '/' }">
              首页
            </el-breadcrumb-item>
            <template
              v-for="(item, index) in displayBreadcrumbItems"
              :key="item.path"
            >
              <el-breadcrumb-item
                v-if="index < displayBreadcrumbItems.length - 1"
                :to="{ path: item.path }"
              >
                {{ item.title }}
              </el-breadcrumb-item>
              <el-breadcrumb-item v-else>
                {{ item.title }}
              </el-breadcrumb-item>
            </template>
          </el-breadcrumb>
        </div>
        <div class="header-right">
          <el-badge :value="unreadCount" :hidden="unreadCount === 0" class="header-badge">
            <el-icon :size="20"><Bell /></el-icon>
          </el-badge>
          <el-dropdown @command="HandleCommand">
            <span class="user-info">
              {{ userStore.userInfo?.name || '未登录' }}
              <el-icon><ArrowDown /></el-icon>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="logout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>
      <el-main>
        <router-view />
      </el-main>
    </el-container>
  </el-container>
</template>

<script setup lang="ts">
/**
 * Layout — 主布局组件
 *
 * 功能描述：提供侧边栏 + 顶栏 + 内容区的整体布局框架，
 *          支持侧边栏折叠/展开、面包屑导航、响应式自动折叠及小屏面包屑简化
 */
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Bell, ArrowDown, Fold, Expand } from '@element-plus/icons-vue'
import { useUserStore } from '@/store/user'
import Sidebar from './Sidebar.vue'

/** 移动端响应式断点（像素），窗口宽度低于此值时自动折叠侧边栏并简化面包屑 */
const MOBILE_BREAKPOINT = 768

/** 面包屑项接口 */
interface BreadcrumbItem {
  /** 导航路径（绝对路径，以 / 开头） */
  path: string
  /** 面包屑显示标题 */
  title: string
}

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()

/** 消息未读数 */
const unreadCount = ref<number>(0)

/** 侧边栏折叠状态：true 表示折叠（宽度 64px），false 表示展开（宽度 220px） */
const isCollapse = ref<boolean>(false)

/** 当前窗口宽度，用于响应式布局计算 */
const windowWidth = ref<number>(window.innerWidth)

/**
 * 面包屑项列表
 *
 * 功能描述：基于 route.matched 动态生成面包屑数据，
 *          自动过滤无 meta.title 的路由层级（含 Layout 自身层），
 *          将子路由相对路径转换为以 / 开头的绝对路径
 */
const breadcrumbItems = computed<BreadcrumbItem[]>(() => {
  return route.matched
    .filter((record) => record.meta?.title)
    .map((record) => ({
      path: record.path.startsWith('/') ? record.path : '/' + record.path,
      title: record.meta.title as string,
    }))
})

/**
 * 当前应显示的面包屑项
 *
 * 功能描述：小屏（窗口宽度 < 768px）时仅保留最后一级（当前页）以节省空间，
 *          正常屏时显示完整的面包屑层级
 */
const displayBreadcrumbItems = computed<BreadcrumbItem[]>(() => {
  if (windowWidth.value < MOBILE_BREAKPOINT) {
    const last = breadcrumbItems.value[breadcrumbItems.value.length - 1]
    return last ? [last] : []
  }
  return breadcrumbItems.value
})

/**
 * 切换侧边栏折叠状态
 *
 * 功能描述：点击折叠/展开按钮时反转 isCollapse，实现侧边栏的手动展开与折叠
 */
function ToggleSidebar(): void {
  isCollapse.value = !isCollapse.value
}

/**
 * 处理顶栏下拉菜单命令
 *
 * @param command - 命令标识，当前仅支持 'logout'
 */
function HandleCommand(command: string): void {
  if (command === 'logout') {
    userStore.logout()
    router.push('/login')
  }
}

/**
 * 窗口尺寸变化处理（防抖）
 *
 * 功能描述：更新窗口宽度 ref 并根据当前宽度自动调整侧边栏折叠状态；
 *          窗口宽度 < 768px 时自动折叠侧边栏，>= 768px 时恢复展开。
 *          使用 setTimeout 防抖避免高频 resize 事件导致频繁重渲染。
 */
let resizeTimer: ReturnType<typeof setTimeout> | null = null

function HandleResize(): void {
  if (resizeTimer) return
  resizeTimer = setTimeout(() => {
    windowWidth.value = window.innerWidth
    isCollapse.value = window.innerWidth < MOBILE_BREAKPOINT
    resizeTimer = null
  }, 100)
}

onMounted(() => {
  window.addEventListener('resize', HandleResize)
  // 组件挂载时直接执行一次初始状态设置（无需防抖）
  windowWidth.value = window.innerWidth
  isCollapse.value = window.innerWidth < MOBILE_BREAKPOINT
})

onUnmounted(() => {
  if (resizeTimer) clearTimeout(resizeTimer)
  window.removeEventListener('resize', HandleResize)
})
</script>

<style scoped>
/** 顶栏：左右两端分布，左侧折叠按钮+面包屑，右侧消息铃铛+用户下拉菜单 */
.el-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid #dcdfe6;
  background: #fff;
}

/** 顶栏左侧区域：折叠按钮 + 面包屑 */
.header-left {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

/** 折叠/展开按钮：鼠标悬停时变为主题色 */
.collapse-btn {
  cursor: pointer;
  color: #606266;
  flex-shrink: 0;
}

.collapse-btn:hover {
  color: #409eff;
}

/** 面包屑容器：允许在小屏下收缩省略 */
.el-breadcrumb {
  flex: 1;
  min-width: 0;
}

/** 顶栏右侧区域：消息铃铛 + 用户下拉菜单 */
.header-right {
  display: flex;
  align-items: center;
  gap: 16px;
  flex-shrink: 0;
}

.header-badge :deep(.el-badge__content) {
  top: 8px;
  right: 4px;
}

.user-info {
  cursor: pointer;
  display: flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}

/** 小屏（窗口宽度 < 768px）时限制面包屑最大宽度，防止撑破布局 */
@media (max-width: 767px) {
  .el-breadcrumb {
    max-width: 160px;
  }
}
</style>
