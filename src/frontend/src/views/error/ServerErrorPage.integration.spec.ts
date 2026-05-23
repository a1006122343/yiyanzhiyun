/**
 * ServerErrorPage.integration.spec.ts — ServerErrorPage 500 错误页集成测试
 *
 * 功能描述：测试 500 服务器错误页的渲染内容和导航行为
 * 作者：易研智云团队
 * 测试方法：白盒路径覆盖 + 黑盒等价类划分（三明治集成）
 *
 * 桩模块：vue-router（useRouter → push）
 * 驱动模块：@vue/test-utils mount + 全局 ElementPlus 插件
 */
import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import ServerErrorPage from '@/views/error/ServerErrorPage.vue'

// ========== vi.hoisted: 创建 mock 状态容器 ==========
const { mockPush } = vi.hoisted(() => {
  const _mockPush = vi.fn()
  return {
    mockPush: _mockPush,
  }
})

// ========== 模块级 mock：替换 vue-router 的 useRouter ==========
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/500' }),
  useRouter: () => ({
    push: mockPush,
  }),
}))

describe('ServerErrorPage 500 错误页集成测试', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  /**
   * 驱动模块：挂载 ServerErrorPage 并注入 ElementPlus
   */
  function mountServerErrorPage() {
    return mount(ServerErrorPage, {
      global: {
        plugins: [ElementPlus],
      },
    })
  }

  // ==================== 渲染内容验证 ====================
  describe('渲染内容', () => {
    /**
     * TC01 渲染包含 "500" 和 "服务器"
     * 覆盖路径：P1 — 组件正确渲染 500 错误信息（服务器内部错误）
     */
    it('TC01 渲染包含500和服务器', () => {
      const wrapper = mountServerErrorPage()

      const html = wrapper.html()
      expect(html).toContain('500')
      expect(html).toContain('服务器')
    })
  })

  // ==================== 导航行为验证 ====================
  describe('导航行为', () => {
    /**
     * TC02 点击返回首页按钮触发 router.push('/')
     * 覆盖路径：P1 — 按钮点击触发导航
     */
    it("TC02 点击返回首页按钮触发 router.push('/')", async () => {
      const wrapper = mountServerErrorPage()

      const button = wrapper.find('.el-button')
      expect(button.exists()).toBe(true)
      await button.trigger('click')

      expect(mockPush).toHaveBeenCalledWith('/')
    })
  })
})
