/**
 * Axios HTTP 封装
 *
 * 功能描述：创建 Axios 实例，配置请求/响应拦截器（JWT 注入、401 跳转登录）
 * 作者：易研智云团队
 * 使用场景：所有 API 模块通过此实例发送请求
 */
import axios from 'axios'
import router from '@/router'

const request = axios.create({
  baseURL: '/api/v1',
  timeout: 15000,
})

// 请求拦截器：注入 JWT Token
request.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// 响应拦截器：401 跳转登录
request.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response?.status === 401) {
      localStorage.removeItem('token')
      router.push('/login')
    }
    return Promise.reject(error)
  },
)

export default request
