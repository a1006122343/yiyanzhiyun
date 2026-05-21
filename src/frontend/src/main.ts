/**
 * 易研智云 — 前端入口
 *
 * 功能描述：初始化 Vue 应用，注册 Router、Pinia、Element Plus
 * 作者：易研智云团队
 * 使用场景：index.html 加载时启动
 */
import { createApp } from 'vue'
import { createPinia } from 'pinia'
import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import App from './App.vue'
import router from './router'

const app = createApp(App)
app.use(createPinia())
app.use(router)
app.use(ElementPlus)
app.mount('#app')
