<!--
  ServerErrorPage.vue — 500 服务器内部错误页

  功能描述：使用 Element Plus el-result 展示服务器内部错误，
           提供"返回首页"按钮导航到首页
  使用场景：后端服务异常时显示
-->
<template>
  <div class="error-page">
    <el-result
      icon="error"
      title="500"
      sub-title="抱歉，服务器内部错误，请稍后重试"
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
 * ServerErrorPage — 500 服务器内部错误组件
 *
 * 功能描述：展示服务器内部错误提示，提供返回首页导航
 * 使用场景：后端服务返回 500 错误时跳转至此页面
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
