import { createApp } from 'vue'
import { createPinia } from 'pinia'
import * as ElementPlusIconsVue from '@element-plus/icons-vue'

import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler, setTokenUpdatedHandler } from './api/request'
import { useAuthStore } from './stores/auth'
import { useLocationStore } from './stores/location'

import './styles/variables.css'
import './styles/main.css'
// 编程式组件（ElMessage / ElMessageBox）的样式需显式引入，其余组件由 unplugin 按需加载
import 'element-plus/es/components/message/style/css'
import 'element-plus/es/components/message-box/style/css'

const app = createApp(App)
const pinia = createPinia()
app.use(pinia)
app.use(router)

// 全局注册 Element Plus 图标，模板中可直接使用 <Search /> <Location /> 等
for (const [key, component] of Object.entries(ElementPlusIconsVue)) {
  app.component(key, component)
}

// 401 统一处理：清除会话；需登录页面跳登录页，否则弹出全局登录框
let appReady = false
setTokenUpdatedHandler((token) => {
  const auth = useAuthStore()
  auth.token = token
  if (!token) auth.clearSession()
})
setUnauthorizedHandler(() => {
  const auth = useAuthStore()
  auth.clearSession()
  if (!appReady) {
    return
  }
  const current = router.currentRoute.value
  if (current.meta.requiresAuth) {
    void router.replace({ path: '/login', query: { redirect: current.fullPath } })
  } else {
    auth.openLoginModal()
  }
})

async function bootstrap() {
  const auth = useAuthStore()
  const location = useLocationStore()
  location.init()
  await auth.init()
  appReady = true
  app.mount('#app')
}

void bootstrap()
