/**
 * 用户状态管理
 *
 * 功能描述：管理用户信息、JWT Token、角色菜单加载等全局状态
 * 作者：易研智云团队
 * 使用场景：登录后保存用户信息，路由守卫检查角色菜单
 */
import { defineStore } from 'pinia'
import { ref } from 'vue'

/** 用户信息接口 */
export interface UserInfo {
  userId: string
  name: string
  role: string
  level: 'platform' | 'tenant'
  enterpriseId: string | null
  needChangePassword: boolean
}

export const useUserStore = defineStore('user', () => {
  const token = ref(localStorage.getItem('token') || '')
  const userInfo = ref<UserInfo | null>(null)

  function setToken(newToken: string) {
    token.value = newToken
    localStorage.setItem('token', newToken)
  }

  function setUserInfo(info: UserInfo) {
    userInfo.value = info
    localStorage.setItem('userLevel', info.level)
    localStorage.setItem('userRole', info.role)
    localStorage.setItem('needChangePassword', String(info.needChangePassword))
  }

  /**
   * 清除"需要修改密码"标记
   *
   * 用于改密成功后调用，同步清除 store 和 localStorage 中的标记
   */
  function clearNeedChangePassword() {
    if (userInfo.value) {
      userInfo.value.needChangePassword = false
    }
    localStorage.setItem('needChangePassword', 'false')
  }

  function logout() {
    token.value = ''
    userInfo.value = null
    localStorage.removeItem('token')
    localStorage.removeItem('userLevel')
    localStorage.removeItem('userRole')
    localStorage.removeItem('needChangePassword')
  }

  return { token, userInfo, setToken, setUserInfo, clearNeedChangePassword, logout }
})
