/**
 * 平台管理 API 模块
 *
 * 功能描述：封装平台监控、企业入驻、企业状态管理、平台配置等 HTTP 请求
 * 作者：易研智云团队
 * 使用场景：平台仪表盘页、企业列表页、企业详情页调用
 */
import { get, post, put } from '@/utils/request'
import type { PageData } from '@/types/api'

/** 平台监控数据 */
export interface PlatformMonitor {
  totalEnterprises: number
  activeEnterprises: number
  totalUsers: number
  apiCallsToday: number
  avgResponseMs: number
}

/** 企业信息（列表项） */
export interface Enterprise {
  enterpriseId: string
  name: string
  taxId: string
  industry: string
  status: string
  hostedConsultantId: string | null
  createdAt: string
  expiredAt: string | null
}

/** 企业详情（含运营数据） */
export interface EnterpriseDetail {
  enterpriseId: string
  name: string
  taxId: string
  industry: string
  status: string
  createdAt: string
  expiredAt?: string
  activeUsers: number
  dataRows: number
  apiCalls30d: number
}

/** 入驻企业请求体 */
export interface OnboardRequest {
  name: string
  taxId: string
  industry: string
  expiredAt?: string
}

/** 入驻企业响应体 */
export interface OnboardResponse {
  enterpriseId: string
  adminAccount: string
  adminPassword: string
}

/** 企业状态变更请求体 */
export interface UpdateStatusRequest {
  status: string
  reason?: string
}

/** 平台配置 */
export interface PlatformConfig {
  logLevel: string
}

/** 企业列表查询参数 */
export interface EnterpriseListParams {
  page: number
  page_size: number
  status?: string
  keyword?: string
}

/** 企业列表分页响应 */
export type EnterpriseListResponse = PageData<Enterprise>

/**
 * 查询平台监控数据
 * @returns 平台实时监控指标（企业总数、活跃企业、用户总数、API 调用量、平均响应时间）
 */
export function GetPlatformMonitor(): Promise<PlatformMonitor> {
  return get<PlatformMonitor>('/platform/monitor')
}

/**
 * 分页查询企业列表
 * @param params - 分页及筛选参数（page、pageSize、status、keyword）
 * @returns 企业列表分页数据
 */
export function GetEnterprises(params: EnterpriseListParams): Promise<EnterpriseListResponse> {
  return get<EnterpriseListResponse>('/platform/enterprises', { params })
}

/**
 * 查询企业详情
 * @param id - 企业 ID
 * @returns 企业详细信息（含运营数据）
 */
export function GetEnterprise(id: string): Promise<EnterpriseDetail> {
  return get<EnterpriseDetail>(`/platform/enterprises/${id}`)
}

/**
 * 入驻新企业
 * @param data - 企业名称、税号、行业、到期时间（可选）
 * @returns 生成的管理员账号密码凭证
 */
export function CreateEnterprise(data: OnboardRequest): Promise<OnboardResponse> {
  return post<OnboardResponse>('/platform/enterprises', data)
}

/**
 * 变更企业状态
 * @param id - 企业 ID
 * @param data - 目标状态及变更原因（可选）
 */
export function UpdateEnterpriseStatus(id: string, data: UpdateStatusRequest): Promise<null> {
  return put<null>(`/platform/enterprises/${id}/status`, data)
}

/**
 * 更新平台配置
 * @param data - 日志级别等配置项
 * @returns 当前生效的配置
 */
export function UpdatePlatformConfig(data: { logLevel?: string }): Promise<PlatformConfig> {
  return put<PlatformConfig>('/platform/config', data)
}
