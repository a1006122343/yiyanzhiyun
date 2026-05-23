/**
 * ForbiddenPage.integration.spec.ts — ForbiddenPage 403 错误页集成测试
 *
 * 功能描述：测试 403 无权限错误页的渲染内容和导航行为
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分（三明治集成）
 *
 * 桩模块：vue-router（useRouter → push）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import ForbiddenPage from '@/views/error/ForbiddenPage.vue'

// ========== vi.hoisted: 创建 mock 状态容器 ==========
const { mockPush } = vi.hoisted(() => {
  const _mockPush = vi.fn()
  return {
    mockPush: _mockPush,
  }
})

// ========== 模块级 mock：替换 vue-router 的 useRouter ==========
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/403' }),
  useRouter: () => ({
    push: mockPush,
  }),
}))

describe('ForbiddenPage 403 错误页集成测试', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  /**
   * 驱动模块：挂载 ForbiddenPage 并注入 ElementPlus
   */
  function mountForbiddenPage() {
    return mount(ForbiddenPage, {
      global: {
        plugins: [ElementPlus],
      },
    })
  }

  // ==================== 渲染内容验证 ====================
  describe('渲染内容', () => {
    /**
     * TC01 渲染包含 "403" 和 "抱歉" 和 "无权限"
     * 覆盖路径：P1 — 组件正确渲染 403 错误信息
     */
    it('TC01 渲染包含403和抱歉和无权限', () => {
      const wrapper = mountForbiddenPage()

      const html = wrapper.html()
      expect(html).toContain('403')
      expect(html).toContain('抱歉')
      expect(html).toContain('没有权限')
    })
  })

  // ==================== 导航行为验证 ====================
  describe('导航行为', () => {
    /**
     * TC02 点击返回首页按钮触发 router.push('/')
     * 覆盖路径：P1 — 按钮点击触发导航
     */
    it("TC02 点击返回首页按钮触发 router.push('/')", async () => {
      const wrapper = mountForbiddenPage()

      const button = wrapper.find('.el-button')
      expect(button.exists()).toBe(true)
      await button.trigger('click')

      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })
})
