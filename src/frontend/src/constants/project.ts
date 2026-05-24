/**
 * 项目管理公用常量
 *
 * 功能描述：统一维护项目管理模块中复用的预算科目映射和排序常量，
 *          避免在多个 Vue 文件中重复定义
 * 作者：易研智云团队
 * 使用场景：项目列表页、项目详情页等需要展示预算科目的页面
 */

/** 预算科目编码到中文名称的映射 */
export const BUDGET_CATEGORY_MAP: Record<string, string> = {
  personnel: '人员人工费用',
  direct_input: '直接投入费用',
  depreciation: '折旧费用与长期待摊费用',
  intangible_amortization: '无形资产摊销费用',
  design: '设计费用',
  equipment_trial: '装备调试费用与试验费用',
  outsourced_rd: '委托外部研究开发费用',
  other: '其他相关费用',
}

/** 预算科目顺序（按标准排列） */
export const BUDGET_CATEGORY_ORDER = [
  'personnel',
  'direct_input',
  'depreciation',
  'intangible_amortization',
  'design',
  'equipment_trial',
  'outsourced_rd',
  'other',
] as const
