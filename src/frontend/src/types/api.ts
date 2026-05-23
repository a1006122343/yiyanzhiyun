/**
 * API 通用类型定义
 *
 * 功能描述：定义与后端统一响应格式对齐的接口类型和错误类
 * 作者：易研智云团队
 * 使用场景：所有 API 调用、响应处理、分页列表
 */

/** 统一响应结构 — 与后端 model.Response 对应 */
export interface ApiResponse<T = unknown> {
  code: number
  message: string
  data: T
}

/** 分页响应结构 — 与后端 model.PageResponse 对应 */
export interface PageData<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

/** API 业务错误类 */
export class ApiError extends Error {
  code: number
  constructor(code: number, message: string) {
    super(message)
    this.code = code
    this.name = 'ApiError'
  }
}
