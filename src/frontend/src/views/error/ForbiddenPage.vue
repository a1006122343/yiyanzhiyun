<!--
  ForbiddenPage.vue — 403 无权限错误页

  功能描述：使用 Element Plus el-result 展示无权限错误，
           提供"返回首页"按钮导航到首页
  使用场景：用户无权限访问某页面时显示
-->
<template>
  <div class="error-page">
    <el-result
      icon="warning"
      title="403"
      sub-title="抱歉，您没有权限访问此页面"
    >
      <template #extra>
        <el-button type="primary" @click="GoHome">返回首页</el-button>
      </template>
    </el-result>
  </div>
</template>

<script setup lang="ts">
import { useRouter } from 'vue-router'

/**
 * ForbiddenPage — 403 无权限页面组件
 *
 * 功能描述：展示无权限访问错误提示，提供返回首页导航
 * 使用场景：路由守卫发现用户无权限时跳转至此页面
 */
const router = useRouter()

/**
 * 导航到首页
 * 根据当前登录用户的 level 确定首页路由
 */
function GoHome(): void {
  router.push('/')
}
</script>

<style scoped>
.error-page {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100vh;
}
</style>
