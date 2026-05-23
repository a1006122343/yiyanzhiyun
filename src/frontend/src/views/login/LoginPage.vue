<template>
  <div class="login-page">
    <el-card class="login-card">
      <h2 class="login-title">易研智云</h2>
      <el-form :model="form" :rules="rules" ref="formRef" label-width="0" @keyup.enter="handleLogin">
        <el-form-item prop="account">
          <el-input v-model="form.account" placeholder="账号" />
        </el-form-item>
        <el-form-item prop="password">
          <el-input v-model="form.password" type="password" placeholder="密码" show-password />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" style="width: 100%" @click="handleLogin">
            登 录
          </el-button>
        </el-form-item>
      </el-form>
      <el-divider>或</el-divider>
      <el-button style="width: 100%" :disabled="loading" @click="handleWeComLogin">企业微信登录</el-button>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/store/user'
import { login } from '@/api/auth'
import type { FormInstance } from 'element-plus'

const router = useRouter()
const userStore = useUserStore()
const formRef = ref<FormInstance>()
const loading = ref(false)

/**
 * 登录表单数据
 *
 * account - 用户账号
 * password - 登录密码
 */
const form = reactive({ account: '', password: '' })

/** 登录表单校验规则 */
const rules = {
  account: [{ required: true, message: '请输入账号', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
}

/**
 * 处理账号密码登录
 *
 * 表单校验通过后调用 /auth/login 接口，成功后将 token 写入 store
 * 并根据 needChangePassword 标记决定跳转到修改密码页或首页
 * loading 期间重复触发会被忽略
 */
async function handleLogin() {
  if (loading.value) return
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return
  loading.value = true
  try {
    const res = await login(form)
    // 响应已由拦截器解包，直接使用业务字段
    userStore.setToken(res.token)
    const { token: _token, ...userInfo } = res
    userStore.setUserInfo(userInfo)
    if (res.needChangePassword) {
      router.push('/change-password')
    } else {
      router.push('/')
    }
  } catch {
    // 拦截器已统一处理错误提示，此处无需额外处理
  } finally {
    loading.value = false
  }
}

/**
 * 处理企业微信登录
 *
 * 跳转企业微信 OAuth 授权页面完成扫码登录（待对接企微 OAuth 后实现）
 */
function handleWeComLogin() {
  // TODO: 企微 OAuth 跳转
}
</script>

<style scoped>
.login-page {
  display: flex;
  justify-content: center;
  align-items: center;
  height: 100vh;
  background: #f0f2f5;
}
.login-card {
  width: 400px;
}
.login-title {
  text-align: center;
  margin-bottom: 24px;
}
</style>
