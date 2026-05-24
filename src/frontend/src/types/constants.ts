/**
 * 前端常量定义
 *
 * 功能描述：定义与后端取值对齐的常量对象，避免硬编码字符串导致的静默退化风险
 * 作者：易研智云团队
 * 使用场景：路由跳转、权限判断、角色/层级比较
 */

/** 用户层级常量 — 与后端 role.level 字段取值对齐 */
export const USER_LEVEL = {
  /** 平台级管理员 */
  PLATFORM: 'platform',
  /** 租户级用户 */
  TENANT: 'tenant',
} as const
