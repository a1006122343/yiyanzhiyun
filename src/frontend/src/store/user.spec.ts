/**
 * user.ts Pinia Store 单元测试
 *
 * 功能描述：测试用户状态管理的 setToken、setUserInfo、logout 及 localStorage 持久化
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect, beforeEach } from 'vitest'
import { setActivePinia, createPinia } from 'pinia'
import { useUserStore } from '@/store/user'
import type { UserInfo } from '@/store/user'

describe('userStore — 用户状态管理', () => {
  /** 每个测试用例前：清空 localStorage 并创建全新 Pinia 实例，确保测试隔离 */
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
  })

  // ==================== setToken 测试 ====================
  describe('setToken — 写入 Token', () => {
    /**
     * TC01 setToken 写入 token 到 state 和 localStorage
     * 覆盖：P1 主路径 — 同时更新 ref 状态和 localStorage
     */
    it('TC01 setToken写入token到state和localStorage', () => {
      const store = useUserStore()

      store.setToken('test-token-abc')

      expect(store.token).toBe('test-token-abc')
      expect(localStorage.getItem('token')).toBe('test-token-abc')
    })

    /**
     * TC08 多次 setToken 覆盖之前的值
     * 覆盖：P1 覆盖路径 — 连续两次调用 setToken，验证最终值
     */
    it('TC08 多次setToken覆盖之前的值', () => {
      const store = useUserStore()

      store.setToken('first-token')
      store.setToken('second-token')

      expect(store.token).toBe('second-token')
      expect(localStorage.getItem('token')).toBe('second-token')
    })
  })

  // ==================== setUserInfo 测试 ====================
  describe('setUserInfo — 写入用户信息', () => {
    /**
     * TC02 setUserInfo 写入 userInfo 到 state 和 localStorage
     * 覆盖：P1 主路径 — 同时更新 ref 状态和 localStorage 持久化字段
     */
    it('TC02 setUserInfo写入userInfo到state和localStorage', () => {
      const store = useUserStore()
      const userInfo: UserInfo = {
        userId: 'user-001',
        name: '测试用户',
        role: 'admin',
        level: 'platform',
        enterpriseId: 'ent-001',
        needChangePassword: false,
      }

      store.setUserInfo(userInfo)

      expect(store.userInfo).toEqual(userInfo)
      expect(localStorage.getItem('userLevel')).toBe('platform')
      expect(localStorage.getItem('needChangePassword')).toBe('false')
    })

    /**
     * TC05 needChangePassword=true 写入 localStorage 为 "true"
     * 覆盖：边界值 — needChangePassword=true 字符串化结果
     */
    it('TC05 needChangePassword=true写入localStorage为"true"', () => {
      const store = useUserStore()
      const userInfo: UserInfo = {
        userId: 'user-005',
        name: '需改密用户',
        role: 'user',
        level: 'tenant',
        enterpriseId: 'ent-005',
        needChangePassword: true,
      }

      store.setUserInfo(userInfo)

      expect(localStorage.getItem('needChangePassword')).toBe('true')
      expect(store.userInfo?.needChangePassword).toBe(true)
    })

    /**
     * TC06 needChangePassword=false 写入 localStorage 为 "false"
     * 覆盖：边界值 — needChangePassword=false 字符串化结果
     */
    it('TC06 needChangePassword=false写入localStorage为"false"', () => {
      const store = useUserStore()
      const userInfo: UserInfo = {
        userId: 'user-006',
        name: '无需改密用户',
        role: 'user',
        level: 'tenant',
        enterpriseId: 'ent-006',
        needChangePassword: false,
      }

      store.setUserInfo(userInfo)

      expect(localStorage.getItem('needChangePassword')).toBe('false')
      expect(store.userInfo?.needChangePassword).toBe(false)
    })

    /**
     * TC07 enterpriseId 为 null 时 setUserInfo 正常工作
     * 覆盖：边界值 — enterpriseId=null 的边界情况
     */
    it('TC07 enterpriseId为null时setUserInfo正常工作', () => {
      const store = useUserStore()
      const userInfo: UserInfo = {
        userId: 'user-007',
        name: '平台管理员',
        role: 'admin',
        level: 'platform',
        enterpriseId: null,
        needChangePassword: false,
      }

      store.setUserInfo(userInfo)

      expect(store.userInfo).toEqual(userInfo)
      expect(store.userInfo?.enterpriseId).toBeNull()
      expect(localStorage.getItem('userLevel')).toBe('platform')
    })
  })

  // ==================== logout 测试 ====================
  describe('logout — 退出登录', () => {
    /**
     * TC03 logout 清除所有 state 和 localStorage
     * 覆盖：P1 主路径 — 清除 token、userInfo、localStorage 所有相关项
     */
    it('TC03 logout清除所有state和localStorage', () => {
      // 先填充状态
      const store = useUserStore()
      store.setToken('logout-test-token')
      store.setUserInfo({
        userId: 'user-logout',
        name: '待登出用户',
        role: 'user',
        level: 'tenant',
        enterpriseId: 'ent-logout',
        needChangePassword: false,
      })

      // 确认状态已写入
      expect(store.token).toBe('logout-test-token')
      expect(store.userInfo).not.toBeNull()
      expect(localStorage.getItem('token')).toBe('logout-test-token')
      expect(localStorage.getItem('userLevel')).toBe('tenant')
      expect(localStorage.getItem('needChangePassword')).toBe('false')

      // 执行退出
      store.logout()

      // 验证所有状态已清除
      expect(store.token).toBe('')
      expect(store.userInfo).toBeNull()
      expect(localStorage.getItem('token')).toBeNull()
      expect(localStorage.getItem('userLevel')).toBeNull()
      expect(localStorage.getItem('needChangePassword')).toBeNull()
    })
  })

  // ==================== 初始化测试 ====================
  describe('初始化 — localStorage 恢复', () => {
    /**
     * TC04 初始化时从 localStorage 恢复 token
     * 覆盖：P1 构造函数路径 — localStorage 中存在 token 时恢复
     */
    it('TC04 初始化时从localStorage恢复token', () => {
      // 在创建 store 之前预设 localStorage（模拟页面刷新后恢复）
      localStorage.setItem('token', 'persisted-jwt-token')

      // 创建新的 Pinia 实例和 store
      setActivePinia(createPinia())
      const store = useUserStore()

      expect(store.token).toBe('persisted-jwt-token')
    })

    /**
     * TC04b 初始化时 localStorage 无 token，默认值为空字符串
     * 覆盖：P2 构造函数路径 — localStorage 无 token 时使用 fallback 空字符串
     * 等价类/边界值：空 localStorage
     */
    it('TC04b 初始化时localStorage无token默认为空字符串', () => {
      const store = useUserStore()

      expect(store.token).toBe('')
    })

    /**
     * TC04c 初始化时 userInfo 为 null
     * 覆盖：P3 构造函数路径 — userInfo 初始值始终为 null
     */
    it('TC04c 初始化时userInfo为null', () => {
      const store = useUserStore()

      expect(store.userInfo).toBeNull()
    })
  })
})
