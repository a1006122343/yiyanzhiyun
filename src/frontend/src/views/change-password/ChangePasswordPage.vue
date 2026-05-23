<template>
  <div class="change-pwd-page">
    <el-card class="change-pwd-card">
      <h2>修改密码</h2>
      <el-form :model="form" :rules="rules" ref="formRef" label-width="100px" @keyup.enter="handleSubmit">
        <el-form-item v-if="!isFirstLogin" label="原密码" prop="oldPassword">
          <el-input v-model="form.oldPassword" type="password" show-password placeholder="请输入原密码" />
        </el-form-item>
        <el-form-item label="新密码" prop="newPassword">
          <el-input v-model="form.newPassword" type="password" show-password placeholder="至少8位，含大小写字母+数字中至少2种" />
        </el-form-item>
        <el-form-item label="确认密码" prop="confirmPassword">
          <el-input v-model="form.confirmPassword" type="password" show-password placeholder="请再次输入新密码" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" style="width: 100%" @click="handleSubmit">确认修改</el-button>
        </el-form-item>
      </el-form>
    </el-card>
  </div>
</template>

<script setup lang="ts">
/**
 * ChangePasswordPage — 修改密码页面
 *
 * 功能描述：首次登录强制改密或用户主动改密，校验密码复杂度（至少8位，含大小写字母+数字中至少2种），
 *          改密成功后清除 needChangePassword 标记并跳转首页
 * 使用场景：路由守卫强制跳转（needChangePassword=true）或用户从侧边栏入口主动进入
 */
import { reactive, ref, computed } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/store/user'
import { changePassword } from '@/api/auth'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'

const router = useRouter()
const userStore = useUserStore()
const formRef = ref<FormInstance>()
const loading = ref(false)

/**
 * 是否首次登录强制改密
 *
 * store 优先（内存中的登录态），localStorage 兜底（页面刷新后还原）
 */
const isFirstLogin = computed(() => {
  return userStore.userInfo?.needChangePassword ?? (localStorage.getItem('needChangePassword') === 'true')
})

/**
 * 修改密码表单数据
 *
 * oldPassword 仅在非首次登录时必填（首次登录允许跳过旧密码校验）
 */
const form = reactive({
  oldPassword: '',
  newPassword: '',
  confirmPassword: '',
})

/**
 * 校验密码复杂度：必须包含大写字母、小写字母、数字中至少 2 种
 * @param value 待校验的密码字符串
 * @returns 满足复杂度要求时返回 true，否则返回 false
 */
function ValidatePasswordComplexity(value: string): boolean {
  let count = 0
  if (/[A-Z]/.test(value)) count++
  if (/[a-z]/.test(value)) count++
  if (/\d/.test(value)) count++
  return count >= 2
}

/**
 * 表单校验规则
 *
 * oldPassword：非首次登录时必填
 * newPassword：必填 + 最小长度8 + 复杂度校验（含大小写字母+数字中至少2种）
 * confirmPassword：必填 + 必须与 newPassword 一致
 */
const rules = computed<FormRules>(() => {
  const baseRules: FormRules = {
    newPassword: [
      { required: true, message: '请输入新密码', trigger: 'blur' },
      { min: 8, message: '密码长度至少8位', trigger: 'blur' },
      {
        validator: (_rule, value: string, callback) => {
          if (!value) {
            callback()
          } else if (!ValidatePasswordComplexity(value)) {
            callback(new Error('密码需包含大写字母、小写字母、数字中至少2种'))
          } else {
            callback()
          }
        },
        trigger: 'blur',
      },
    ],
    confirmPassword: [
      { required: true, message: '请再次输入新密码', trigger: 'blur' },
      {
        validator: (_rule, value: string, callback) => {
          if (!value) {
            callback()
          } else if (value !== form.newPassword) {
            callback(new Error('两次输入的密码不一致'))
          } else {
            callback()
          }
        },
        trigger: 'blur',
      },
    ],
  }

  // 非首次登录时要求填写原密码
  if (!isFirstLogin.value) {
    baseRules.oldPassword = [{ required: true, message: '请输入原密码', trigger: 'blur' }]
  }

  return baseRules
})

/**
 * 提交修改密码请求
 *
 * 表单校验通过后调用 /auth/password（PUT），首次登录时 oldPassword 传空串
 * 成功：清除 needChangePassword 标记 + 提示 + 跳转首页
 * 失败：拦截器统一提示，仅重置 loading
 */
async function handleSubmit() {
  if (loading.value) return
  if (!formRef.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  loading.value = true
  try {
    const params = {
      oldPassword: isFirstLogin.value ? '' : form.oldPassword,
      newPassword: form.newPassword,
    }
    await changePassword(params)
    userStore.clearNeedChangePassword()
    ElMessage.success('密码修改成功')
    router.push('/')
  } catch {
    // 拦截器已统一处理错误提示，此处仅重置 loading
  } finally {
    loading.value = false
  }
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
.change-pwd-card h2 {
  text-align: center;
  margin-bottom: 24px;
}
</style>
