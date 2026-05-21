<template>
  <el-menu
    :default-active="route.path"
    :collapse="false"
    :router="true"
    class="sidebar"
    background-color="#304156"
    text-color="#bfcbd9"
    active-text-color="#409eff"
  >
    <div class="sidebar-title">易研智云</div>

    <!-- 平台管理（仅 R0） -->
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

    <!-- 租户路由（R1-R9） -->
    <template v-if="userStore.userInfo?.level === 'tenant'">
      <el-menu-item index="/projects">
        <el-icon><Folder /></el-icon>
        <span>项目管理</span>
      </el-menu-item>
      <el-menu-item index="/timesheet">
        <el-icon><Clock /></el-icon>
        <span>工时管理</span>
      </el-menu-item>
      <el-menu-item index="/expenses">
        <el-icon><Money /></el-icon>
        <span>费用归集</span>
      </el-menu-item>
      <el-menu-item index="/ledger">
        <el-icon><Document /></el-icon>
        <span>辅助账</span>
      </el-menu-item>
      <el-menu-item index="/material">
        <el-icon><Box /></el-icon>
        <span>物料资产</span>
      </el-menu-item>
      <el-menu-item index="/dashboard">
        <el-icon><DataAnalysis /></el-icon>
        <span>风控驾驶舱</span>
      </el-menu-item>
      <el-menu-item index="/admin/users">
        <el-icon><Setting /></el-icon>
        <span>系统管理</span>
      </el-menu-item>
      <el-menu-item index="/hosted">
        <el-icon><Connection /></el-icon>
        <span>托管模式</span>
      </el-menu-item>
    </template>
  </el-menu>
</template>

<script setup lang="ts">
import { useRoute } from 'vue-router'
import { useUserStore } from '@/store/user'
import {
  Monitor, OfficeBuilding, Folder, Clock, Money,
  Document, Box, DataAnalysis, Setting, Connection,
} from '@element-plus/icons-vue'

const route = useRoute()
const userStore = useUserStore()
</script>

<style scoped>
.sidebar {
  width: 220px;
  height: 100vh;
  overflow-y: auto;
  border-right: none;
}
.sidebar-title {
  height: 60px;
  line-height: 60px;
  text-align: center;
  color: #fff;
  font-size: 18px;
  font-weight: bold;
  border-bottom: 1px solid rgba(255, 255, 255, 0.1);
}
</style>
