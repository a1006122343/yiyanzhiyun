<template>
  <div class="change-pwd-page">
    <el-card class="change-pwd-card">
      <h2>修改密码</h2>
      <el-form :model="form" label-width="100px">
        <el-form-item label="新密码">
          <el-input v-model="form.newPassword" type="password" show-password />
        </el-form-item>
        <el-form-item label="确认密码">
          <el-input v-model="form.confirmPassword" type="password" show-password />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="handleSubmit">提交</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { reactive } from 'vue'
import { useRouter } from 'vue-router'

const router = useRouter()
const form = reactive({ newPassword: '', confirmPassword: '' })

function handleSubmit() {
  // TODO: 调用修改密码 API
  router.push('/')
}
</script>

<style scoped>
.change-pwd-page {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100vh;
  background: #f0f2f5;
}
.change-pwd-card {
  width: 480px;
}
</style>
