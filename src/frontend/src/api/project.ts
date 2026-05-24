/**
 * 项目管理 API 模块
 *
 * 功能描述：封装项目 CRUD、状态操作、附件上传等 HTTP 请求
 * 作者：易研智云团队
 * 使用场景：项目列表页、项目详情页、创建/编辑表单、附件上传组件调用
 */
import { get, post, put } from '@/utils/request'
import type { PageData } from '@/types/api'
import axiosInstance from '@/utils/request'

/** 预算科目 */
export interface BudgetItem {
  /** 科目编码（personnel / direct_input / depreciation 等） */
  category: string
  /** 预算金额 */
  amount: number
  /** 测算依据 */
  basis: string
}

/** 项目列表项 */
export interface ProjectListItem {
  /** 项目主键 ID */
  projectId: number
  /** 项目编号 */
  projectCode: string
  /** 项目名称 */
  name: string
  /** 项目类型（self_developed / commissioned / cooperative） */
  type: string
  /** 开始日期 */
  startDate: string
  /** 结束日期 */
  endDate: string
  /** 项目状态（pending_approval / active / suspended / pending_acceptance / completed） */
  status: string
  /** 预算总额（元） */
  totalBudget: number
  /** 已用预算（元） */
  usedBudget: number
  /** 创建时间 */
  createdAt: string
}

/** 项目详情（含预算明细和附件列表） */
export interface ProjectDetail {
  /** 项目主键 ID */
  projectId: number
  /** 项目编号 */
  projectCode: string
  /** 项目名称 */
  name: string
  /** 项目类型（self_developed / commissioned / cooperative） */
  type: string
  /** 开始日期 */
  startDate: string
  /** 结束日期 */
  endDate: string
  /** 项目状态 */
  status: string
  /** 预算总额（元） */
  totalBudget: number
  /** 已用预算（元） */
  usedBudget: number
  /** 预算科目明细列表 */
  budgetItems: BudgetItem[]
  /** 附件列表 */
  attachments: ProjectAttachment[]
  /** 创建时间 */
  createdAt: string
}

/** 项目列表查询参数 */
export interface ProjectListParams {
  /** 页码（从 1 开始） */
  page: number
  /** 每页条数 */
  pageSize: number
  /** 状态下拉筛选 */
  status?: string
  /** 类型下拉筛选 */
  type?: string
  /** 关键词搜索（项目编号/名称模糊匹配） */
  keyword?: string
}

/** 项目列表分页响应 */
export type ProjectListResponse = PageData<ProjectListItem>

/** 创建项目请求体 */
export interface CreateProjectRequest {
  /** 项目编号 */
  projectCode: string
  /** 项目名称 */
  name: string
  /** 项目类型 */
  type: string
  /** 开始日期（YYYY-MM-DD） */
  startDate: string
  /** 结束日期（YYYY-MM-DD） */
  endDate: string
  /** 预算科目明细（仅需提交 amount > 0 的项） */
  budgetItems: BudgetItem[]
}

/** 更新项目请求体（所有字段可选） */
export interface UpdateProjectRequest {
  /** 项目名称 */
  name?: string
  /** 项目类型 */
  type?: string
  /** 开始日期 */
  startDate?: string
  /** 结束日期 */
  endDate?: string
  /** 预算科目明细 */
  budgetItems?: BudgetItem[]
}

/** 项目附件 */
export interface ProjectAttachment {
  /** 附件 ID */
  id: number
  /** 所属项目 ID */
  projectId: number
  /** 原始文件名 */
  originalName: string
  /** 存储路径 */
  filePath: string
  /** 文件大小（字节） */
  fileSize: number
  /** MIME 类型 */
  mimeType: string
  /** 上传时间 */
  createdAt: string
}

/**
 * 分页查询项目列表
 * @param params - 分页及筛选参数（page、pageSize、status、type、keyword）
 * @returns 项目列表分页数据
 */
export function GetProjects(params: ProjectListParams): Promise<ProjectListResponse> {
  return get<ProjectListResponse>('/projects', { params })
}

/**
 * 查询项目详情（含预算明细和附件列表）
 * @param projectId - 项目主键 ID
 * @returns 项目完整信息
 */
export function GetProject(projectId: number): Promise<ProjectDetail> {
  return get<ProjectDetail>(`/projects/${projectId}`)
}

/**
 * 创建新项目
 * @param data - 项目编号、名称、类型、日期、预算科目
 * @returns 创建成功后的项目详情
 */
export function CreateProject(data: CreateProjectRequest): Promise<ProjectDetail> {
  return post<ProjectDetail>('/projects', data)
}

/**
 * 编辑项目信息
 * @param projectId - 项目主键 ID
 * @param data - 待更新的字段（均可选）
 * @returns 更新后的项目详情
 */
export function UpdateProject(projectId: number, data: UpdateProjectRequest): Promise<ProjectDetail> {
  return put<ProjectDetail>(`/projects/${projectId}`, data)
}

/**
 * 暂停项目
 * @param projectId - 项目主键 ID
 * @returns 更新后的项目详情
 */
export function SuspendProject(projectId: number): Promise<ProjectDetail> {
  return put<ProjectDetail>(`/projects/${projectId}/suspend`)
}

/**
 * 恢复项目
 * @param projectId - 项目主键 ID
 * @returns 更新后的项目详情
 */
export function ResumeProject(projectId: number): Promise<ProjectDetail> {
  return put<ProjectDetail>(`/projects/${projectId}/resume`)
}

/**
 * 申请结项
 * @param projectId - 项目主键 ID
 * @returns 更新后的项目详情
 */
export function CompleteProject(projectId: number): Promise<ProjectDetail> {
  return put<ProjectDetail>(`/projects/${projectId}/complete`)
}

/**
 * 验收通过
 * @param projectId - 项目主键 ID
 * @returns 更新后的项目详情
 */
export function AcceptProject(projectId: number): Promise<ProjectDetail> {
  return put<ProjectDetail>(`/projects/${projectId}/accept`)
}

/**
 * 上传项目附件
 *
 * 使用 FormData 直接通过 axios 实例发送 multipart/form-data 请求，
 * 不走 request.ts 封装的 JSON 方式
 * @param projectId - 项目主键 ID
 * @param file - 待上传的文件对象
 * @returns 附件元数据
 */
export function UploadAttachment(projectId: number, file: File): Promise<ProjectAttachment> {
  const formData = new FormData()
  formData.append('file', file)
  return axiosInstance.post(`/projects/${projectId}/attachment`, formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
  }) as unknown as Promise<ProjectAttachment>
}

/**
 * 下载项目附件
 *
 * 通过 axiosInstance 发送 GET 请求获取附件 Blob 数据，
 * 利用响应拦截器中已配置的 Authorization header 完成认证
 * @param projectId - 项目主键 ID
 * @param attachmentId - 附件 ID
 * @returns 附件 Blob 数据
 */
export function DownloadAttachment(projectId: number, attachmentId: number): Promise<Blob> {
  return axiosInstance.get(`/projects/${projectId}/attachments/${attachmentId}/download`, {
    responseType: 'blob',
  }) as unknown as Promise<Blob>
}
