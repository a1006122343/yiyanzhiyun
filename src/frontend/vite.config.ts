import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { fileURLToPath, URL } from 'node:url'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'fix-vueuse-pure-annotations',
      transform(code, id) {
        // 修正 @vueuse/core 中 Rollup 无法解析的 __PURE__ 注释位置
        if (id.includes('@vueuse/core/dist/index.js')) {
          return code
            // #__PURE__ 不能放在 const 声明前，删除即可（下行已有正确注释）
            .replace('/* #__PURE__ */\nconst events', 'const events')
            // #__PURE__ 放在对象字面量前无意义，删除
            .replace('(/* #__PURE__ */ {', '({')
        }
      },
    },
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  build: {
    chunkSizeWarningLimit: 1000,
  },
})
