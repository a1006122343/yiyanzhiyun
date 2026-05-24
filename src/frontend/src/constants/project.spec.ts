/**
 * project.ts 项目管理常量单元测试
 *
 * 功能描述：测试 BUDGET_CATEGORY_MAP（预算科目映射）和 BUDGET_CATEGORY_ORDER（预算科目排序）常量
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分 + 边界值分析
 */
import { describe, it, expect } from 'vitest'
import { BUDGET_CATEGORY_MAP, BUDGET_CATEGORY_ORDER } from '@/constants/project'

describe('constants/project 项目管理常量', () => {
  describe('BUDGET_CATEGORY_MAP — 预算科目编码到中文名称映射', () => {
    /**
     * TC-CT-01 BUDGET_CATEGORY_MAP 包含全部8个标准科目编码，且键集与 ORDER 一致
     * 覆盖：P1 主路径 — Map 键集完整性与 ORDER 一致性
     * 等价类/边界值：8 个科目编码，与标准排序数组完全匹配
     */
    it('TC-CT-01 包含全部8个标准科目编码', () => {
      const keys = Object.keys(BUDGET_CATEGORY_MAP)
      expect(keys).toHaveLength(8)
      expect(keys).toEqual(BUDGET_CATEGORY_ORDER)
    })

    /**
     * TC-CT-02 每个科目编码对应非空中文字符串
     * 覆盖：P1 主路径 — Map 每个值的有效性验证
     * 等价类：非空字符串、8 个科目逐一验证
     */
    it('TC-CT-02 每个科目编码对应非空中文字符串', () => {
      for (const key of BUDGET_CATEGORY_ORDER) {
        const name = BUDGET_CATEGORY_MAP[key]
        expect(name).toBeDefined()
        expect(typeof name).toBe('string')
        expect(name.length).toBeGreaterThan(0)
      }
    })

    /**
     * TC-CT-03 映射值不应包含英文或编码字符
     * 覆盖：P1 主路径 — 值内容语义验证（应为中文业务名称）
     * 等价类：纯英文字符串（无效等价类）、中文字符串（有效等价类）
     */
    it('TC-CT-03 映射值不应包含英文或编码字符', () => {
      for (const key of BUDGET_CATEGORY_ORDER) {
        const name = BUDGET_CATEGORY_MAP[key]
        // 中文字符应占主导（不含英文关键词）
        expect(name).not.toMatch(/^[a-zA-Z_]+$/)
      }
    })
  })

  describe('BUDGET_CATEGORY_ORDER — 预算科目固定排序', () => {
    /**
     * TC-CT-04 BUDGET_CATEGORY_ORDER 长度应为 8
     * 覆盖：P1 主路径 — 数组长度验证
     * 边界值：固定长度 8
     */
    it('TC-CT-04 长度应为8', () => {
      expect(BUDGET_CATEGORY_ORDER).toHaveLength(8)
    })

    /**
     * TC-CT-05 首个科目为 personnel（人员人工费用）
     * 覆盖：P1 主路径 — 边界位置值验证（首元素）
     * 边界值：数组索引 0
     */
    it('TC-CT-05 首个科目为 personnel（人员人工费用）', () => {
      expect(BUDGET_CATEGORY_ORDER[0]).toBe('personnel')
    })

    /**
     * TC-CT-06 末个科目为 other（其他相关费用）
     * 覆盖：P1 主路径 — 边界位置值验证（末元素）
     * 边界值：数组索引 7
     */
    it('TC-CT-06 末个科目为 other（其他相关费用）', () => {
      expect(BUDGET_CATEGORY_ORDER[7]).toBe('other')
    })

    /**
     * TC-CT-07 不包含重复编码
     * 覆盖：P1 主路径 — 数组元素唯一性验证
     * 等价类：无重复元素的数组（有效等价类）
     */
    it('TC-CT-07 不包含重复编码', () => {
      const uniqueSet = new Set(BUDGET_CATEGORY_ORDER)
      expect(uniqueSet.size).toBe(BUDGET_CATEGORY_ORDER.length)
    })
  })
})
