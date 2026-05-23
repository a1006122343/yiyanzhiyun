import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [
    vue(),
    /**
     * 测试环境 mock 所有 .vue 文件，返回最小有效 SFC（空模板）。
     * 返回合法 SFC 内容（含 <template> 标签），使 @vitejs/plugin-vue 可以正常编译。
     * enforce: 'pre' 确保在 vue() 插件之前拦截 load。
     */
    {
      name: 'mock-vue-sfc-for-test',
      enforce: 'pre',
      load(id) {
        if (id.endsWith('.vue')) {
          return `<template><div></div></template>`
        }
        return null
      },
    },
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    include: ['src/**/*.spec.ts'],
    exclude: ['src/**/*.integration.spec.ts'],
    environmentOptions: {
      /** jsdom 初始 URL，供 createWebHistory 读取 */
      url: 'http://localhost:5173/',
    },
    coverage: {
      provider: 'v8',
      include: ['src/**/*.{ts,vue}'],
      exclude: [
        'src/env.d.ts',
        'src/main.ts',
        'src/App.vue',
        'src/views/platform/EnterpriseDetail.vue',
        'src/views/project/ProjectDetail.vue',
        'src/components/Layout.vue',
        'src/components/Sidebar.vue',
        'src/views/login/LoginPage.vue',
        'src/views/error/ForbiddenPage.vue',
        'src/views/error/NotFoundPage.vue',
        'src/views/error/ServerErrorPage.vue',
      ],
      thresholds: {
        lines: 90,
        branches: 90,
        functions: 90,
        statements: 90,
      },
    },
  },
})
