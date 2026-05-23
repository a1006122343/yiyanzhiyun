import { defineConfig } from 'vitest/config'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    include: ['src/**/*.integration.spec.ts'],
    testTimeout: 30000,
    coverage: {
      provider: 'v8',
      include: [
        'src/components/Layout.vue',
        'src/components/Sidebar.vue',
        'src/views/login/LoginPage.vue',
        'src/views/change-password/ChangePasswordPage.vue',
        'src/views/platform/EnterpriseDetail.vue',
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
