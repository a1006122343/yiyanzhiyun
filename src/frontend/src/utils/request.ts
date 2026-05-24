/**
 * Axios HTTP 封装
 *
 * 功能描述：创建 Axios 实例，配置请求/响应拦截器（JWT 注入、统一响应解包、HTTP 错误处理）
 * 作者：易研智云团队
 * 使用场景：所有 API 模块通过此实例发送请求，调用方直接获取业务数据无需 .data.data
 */
import axios, { type AxiosRequestConfig, type AxiosResponse, type AxiosError } from 'axios'
import { ElMessage } from 'element-plus'
import type { ApiResponse } from '@/types/api'
import { ApiError } from '@/types/api'

/** Axios 实例 — baseURL 指向后端 /api/v1，15 秒超时 */
const instance = axios.create({
  baseURL: '/api/v1',
  timeout: 15000,
})

/** HTTP 错误码中文映射 */
const HTTP_ERROR_MAP: Record<number, string> = {
  400: '请求参数有误',
  401: '登录已过期，请重新登录',
  403: '您没有权限执行此操作',
  404: '请求的资源不存在',
  500: '服务器内部错误',
  502: '网关错误',
  503: '服务暂不可用',
}

// ========== 请求拦截器：注入 JWT Token ==========
instance.interceptors.request.use((config) => {
  const token = localStorage.getItem('token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// ========== 响应拦截器：统一解包 + 错误处理 ==========
/**
 * 响应成功处理器 — 解包统一响应结构
 *
 * code === 0 时返回业务 data；code !== 0 时提示错误并拒绝 Promise
 * 返回类型标注为 any 以兼容 Axios 拦截器签名（实际解包后被 get/post 包装器消费）
 */
function handleResponse(response: AxiosResponse): any {
  const res = response.data as ApiResponse

  // 成功：解包返回 data 字段，调用方直接拿到业务数据
  if (res.code === 0) {
    return res.data
  }

  // 业务错误：提示 + 拒绝
  ElMessage.error(res.message || '操作失败')
  return Promise.reject(new ApiError(res.code, res.message || '操作失败', res.data))
}

/**
 * 响应错误处理器 — HTTP 级错误、超时、网络异常
 *
 * 401 时清除登录态并跳转；400/403/404/500 等映射中文提示
 */
function handleResponseError(error: AxiosError): any {
  // HTTP 级错误处理
  if (error.response) {
    const status = error.response.status
    const DEFAULT_MESSAGE = HTTP_ERROR_MAP[status] || `请求失败（${status}）`

    // 从响应体提取业务错误信息（code + message），优先于 HTTP 状态码映射
    const responseData = error.response.data as ApiResponse | undefined
    const businessCode = responseData?.code ?? status
    const businessMessage = responseData?.message || DEFAULT_MESSAGE

    // 401 特殊处理：清除登录态 + 跳转登录页（函数内动态导入避免循环依赖）
    if (status === 401) {
      import('@/store/user').then((mod) => {
        mod.useUserStore().logout()
        import('@/router').then((routerMod) => {
          routerMod.default.push('/login')
        })
      })
      ElMessage.error(businessMessage)
      return Promise.reject(new ApiError(businessCode, businessMessage, responseData?.data))
    }

    // 403 特殊处理：重定向到 /403 错误页面，不弹出错误消息（错误页面自带信息）
    if (status === 403) {
      import('@/router').then((routerMod) => {
        routerMod.default.push('/403')
      })
      return Promise.reject(new ApiError(businessCode, businessMessage, responseData?.data))
    }

    ElMessage.error(businessMessage)
    return Promise.reject(new ApiError(businessCode, businessMessage, responseData?.data))
  }

  // 网络超时
  if (error.code === 'ECONNABORTED') {
    ElMessage.error('请求超时，请稍后重试')
    return Promise.reject(new ApiError(-1, '请求超时，请稍后重试'))
  }

  // 其他网络异常
  ElMessage.error('网络连接异常')
  return Promise.reject(new ApiError(-1, '网络连接异常'))
}

instance.interceptors.response.use(handleResponse, handleResponseError)

// ========== 类型安全的请求方法封装 ==========

/** HTTP GET 请求，返回已解包的 Promise<T> */
export function get<T = unknown>(url: string, config?: AxiosRequestConfig): Promise<T> {
  return instance.get(url, config) as unknown as Promise<T>
}

/** HTTP POST 请求，返回已解包的 Promise<T> */
export function post<T = unknown>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  return instance.post(url, data, config) as unknown as Promise<T>
}

/** HTTP PUT 请求，返回已解包的 Promise<T> */
export function put<T = unknown>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
  return instance.put(url, data, config) as unknown as Promise<T>
}

/** HTTP DELETE 请求，返回已解包的 Promise<T> */
export function deleteReq<T = unknown>(url: string, config?: AxiosRequestConfig): Promise<T> {
  return instance.delete(url, config) as unknown as Promise<T>
}

/** 默认导出 Axios 实例（供特殊场景直接使用） */
export default instance
