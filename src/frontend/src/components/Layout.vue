<template>
  <el-container style="height: 100vh">
    <Sidebar />
    <el-container>
      <el-header height="60px">
        <div class="header-right">
          <el-badge :value="unreadCount" :hidden="unreadCount === 0" class="header-badge">
            <el-icon :size="20"><Bell /></el-icon>
          </el-badge>
          <el-dropdown @command="handleCommand">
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
import { Bell, ArrowDown } from '@element-plus/icons-vue'
import { useUserStore } from '@/store/user'
import { useRouter } from 'vue-router'
import { ref } from 'vue'
import Sidebar from './Sidebar.vue'

const userStore = useUserStore()
const router = useRouter()
const unreadCount = ref(0)

function handleCommand(command: string) {
  if (command === 'logout') {
    userStore.logout()
    router.push('/login')
  }
}
</script>

<style scoped>
.el-header {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  border-bottom: 1px solid #dcdfe6;
  background: #fff;
}
.header-right {
  display: flex;
  align-items: center;
  gap: 16px;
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
}
</style>
