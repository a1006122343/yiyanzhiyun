/**
 * NotFoundPage.integration.spec.ts — NotFoundPage 404 错误页集成测试
 *
 * 功能描述：测试 404 页面不存在错误页的渲染内容和导航行为
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分（三明治集成）
 *
 * 桩模块：vue-router（useRouter → push）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import NotFoundPage from '@/views/error/NotFoundPage.vue'

// ========== vi.hoisted: 创建 mock 状态容器 ==========
const { mockPush } = vi.hoisted(() => {
  const _mockPush = vi.fn()
  return {
    mockPush: _mockPush,
  }
})

// ========== 模块级 mock：替换 vue-router 的 useRouter ==========
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/404' }),
  useRouter: () => ({
    push: mockPush,
  }),
}))

describe('NotFoundPage 404 错误页集成测试', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  /**
   * 驱动模块：挂载 NotFoundPage 并注入 ElementPlus
   */
  function mountNotFoundPage() {
    return mount(NotFoundPage, {
      global: {
        plugins: [ElementPlus],
      },
    })
  }

  // ==================== 渲染内容验证 ====================
  describe('渲染内容', () => {
    /**
     * TC01 渲染包含 "404" 和 "不存在"
     * 覆盖路径：P1 — 组件正确渲染 404 错误信息
     */
    it('TC01 渲染包含404和不存在', () => {
      const wrapper = mountNotFoundPage()

      const html = wrapper.html()
      expect(html).toContain('404')
      expect(html).toContain('不存在')
    })
  })

  // ==================== 导航行为验证 ====================
  describe('导航行为', () => {
    /**
     * TC02 点击返回首页按钮触发 router.push('/')
     * 覆盖路径：P1 — 按钮点击触发导航
     */
    it("TC02 点击返回首页按钮触发 router.push('/')", async () => {
      const wrapper = mountNotFoundPage()

      const button = wrapper.find('.el-button')
      expect(button.exists()).toBe(true)
      await button.trigger('click')

      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })
})
