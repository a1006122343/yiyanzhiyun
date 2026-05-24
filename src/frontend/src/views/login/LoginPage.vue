<template>
  <div class="login-page">
    <el-card class="login-card">
      <h2 class="login-title">易研智云</h2>
      <el-form :model="form" :rules="rules" ref="formRef" label-width="0" @keyup.enter="handleLogin">
        <el-form-item prop="enterpriseId">
          <el-input v-model="form.enterpriseId" placeholder="企业ID" />
        </el-form-item>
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
import { ApiError } from '@/types/api'
import { USER_LEVEL } from '@/types/constants'
import { ElMessage } from 'element-plus'

const router = useRouter()
const userStore = useUserStore()
const formRef = ref<FormInstance>()
const loading = ref(false)

/**
 * 登录表单数据
 *
 * enterpriseId - 企业ID（后端必填）
 * account - 用户账号
 * password - 登录密码
 */
const form = reactive({ enterpriseId: '', account: '', password: '' })

/** 登录表单校验规则 */
const rules = {
  enterpriseId: [{ required: true, message: '请输入企业ID', trigger: 'blur' }],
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
      // 根据用户 level 分流跳转，避免 platform 用户触发路由守卫 level 不匹配警告
      if (res.level === USER_LEVEL.PLATFORM) {
        router.push({ name: 'PlatformDashboard' })
      } else {
        router.push('/')
      }
    }
  } catch (err: unknown) {
    // 拦截器已统一处理错误提示，此处处理需要友好提示的特殊业务错误码
    if (err instanceof ApiError) {
      if (err.code === 2002) {
        const lockData = err.data as { remainingSeconds?: number; lockedUntil?: string } | undefined
        if (lockData?.remainingSeconds !== undefined) {
          ElMessage.warning(`账号已被锁定，剩余 ${Math.ceil(lockData.remainingSeconds / 60)} 分钟后解锁`)
        }
      } else if (err.code === 3007) {
        ElMessage.error('该企业已暂停服务，请联系服务商恢复')
      } else if (err.code === 3008) {
        ElMessage.error('该企业已归档，如需继续使用请联系服务商')
      }
    }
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
