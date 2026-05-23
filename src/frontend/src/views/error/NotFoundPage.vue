<!--
  NotFoundPage.vue — 404 页面不存在错误页

  功能描述：使用 Element Plus el-result 展示页面不存在错误，
           提供"返回首页"按钮导航到首页
  使用场景：用户访问不存在的路由时显示
-->
<template>
  <div class="error-page">
    <el-result
      icon="warning"
      title="404"
      sub-title="抱歉，您访问的页面不存在"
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
 * NotFoundPage — 404 页面不存在组件
 *
 * 功能描述：展示页面不存在错误提示，提供返回首页导航
 * 使用场景：路由匹配失败时跳转至此页面
 */
const router = useRouter()

/**
 * 导航到首页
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
