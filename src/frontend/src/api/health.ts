/**
 * 健康检查 API 模块
 *
 * 功能描述：封装服务健康检查 HTTP 请求，用于监控系统状态
 * 作者：易研智云团队
 * 使用场景：服务可用性检查、部署后验证
 */
import { get } from '@/utils/request'

/** 健康检查返回结构 */
export interface HealthResponse {
  status: string
  service: string
}

/**
 * 检查后端服务健康状态
 * @returns 服务状态信息（status + service）
 */
export function checkHealth(): Promise<HealthResponse> {
  return get<HealthResponse>('/health')
}
