/**
 * F0 认证 API 模块
 *
 * 功能描述：封装登录、企微 OAuth、修改密码等 HTTP 请求
 * 作者：易研智云团队
 * 使用场景：登录页、修改密码页调用
 */
import { post, put } from '@/utils/request'

/** 登录/企微登录返回结构 */
export interface LoginResponse {
  token: string
  userId: string
  name: string
  role: string
  level: 'platform' | 'tenant'
  enterpriseId: string | null
  needChangePassword: boolean
}

/**
 * 账号密码登录
 * @param data 包含账号、密码、企业ID
 * @returns 登录响应（token + 用户信息）
 */
export function login(data: { account: string; password: string; enterpriseId: string }): Promise<LoginResponse> {
  return post<LoginResponse>('/auth/login', data)
}

/**
 * 企业微信扫码登录
 * @param code 企微授权 code
 * @returns 登录响应（token + 用户信息）
 */
export function loginWeCom(code: string): Promise<LoginResponse> {
  return post<LoginResponse>('/auth/login/wecom', { code })
}

/**
 * 修改密码
 * @param data 旧密码 + 新密码
 */
export function changePassword(data: { oldPassword: string; newPassword: string }): Promise<void> {
  return put<void>('/auth/password', data)
}
