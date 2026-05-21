/**
 * F0 认证 API 模块
 *
 * 功能描述：封装登录、企微 OAuth、修改密码等 HTTP 请求
 * 使用场景：登录页、修改密码页调用
 */
import request from '@/utils/request'

/** 账号密码登录 */
export function login(data: { account: string; password: string }) {
  return request.post('/auth/login', data)
}

/** 企业微信扫码登录 */
export function loginWeCom(code: string) {
  return request.post('/auth/login/wecom', { code })
}

/** 修改密码 */
export function changePassword(data: { oldPassword: string; newPassword: string }) {
  return request.put('/auth/password', data)
}
