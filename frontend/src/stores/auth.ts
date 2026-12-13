import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { ElMessage } from 'element-plus'

import * as userApi from '@/api/user'
import { clearToken, getToken, setToken } from '@/api/request'
import type { LoginRespData, SimpleUser, UserInfo } from '@/types/api'

const DEMO_FLAG_KEY = 'lifemall_is_demo'

/**
 * 登录态 Store：token 持久化在 localStorage，用户信息 / 签到天数 / 登录弹窗统一维护。
 */
export const useAuthStore = defineStore('auth', () => {
  const token = ref<string>(getToken())
  const user = ref<SimpleUser | null>(null)
  const userInfo = ref<UserInfo | null>(null)
  const signCount = ref(0)
  const isDemo = ref<boolean>(localStorage.getItem(DEMO_FLAG_KEY) === '1')
  const loginModalVisible = ref(false)
  const loginRedirect = ref('')
  const initialized = ref(false)

  const isLogin = computed(() => Boolean(token.value))
  const userId = computed<number | null>(() => user.value?.id ?? null)
  const nickname = computed(() => user.value?.nickName || '体验访客')
  const avatar = computed(() => user.value?.icon || '')

  /** 应用启动时恢复登录态 */
  async function init(): Promise<void> {
    try {
      if (token.value) {
        user.value = await userApi.getMe()
        await Promise.all([fetchSignCount(), fetchUserInfo(user.value.id)])
      }
    } catch {
      // 401 由请求层清理；断网或 503 时保留会话，恢复后可重试。
    } finally {
      initialized.value = true
    }
  }

  function applyLogin(data: LoginRespData): void {
    token.value = data.token
    setToken(data.token)
    user.value = data.user ?? null
    isDemo.value = Boolean(data.isDemo)
    localStorage.setItem(DEMO_FLAG_KEY, data.isDemo ? '1' : '0')
  }

  /** 登录成功后的统一收尾：刷新用户/签到数据、关闭弹窗 */
  async function afterLogin(data: LoginRespData): Promise<void> {
    applyLogin(data)
    try {
      const me = await userApi.getMe()
      if (me) {
        user.value = me
      }
    } catch {
      // 忽略：以登录接口返回的 user 兜底
    }
    await Promise.all([fetchSignCount(), fetchUserInfo(user.value?.id)])
    closeLoginModal()
  }

  async function fetchSignCount(): Promise<void> {
    if (!token.value) {
      signCount.value = 0
      return
    }
    try {
      signCount.value = await userApi.getSignCount()
    } catch {
      signCount.value = 0
    }
  }

  async function fetchUserInfo(id?: number | null): Promise<void> {
    const targetId = id ?? userId.value
    if (!targetId) {
      userInfo.value = null
      return
    }
    try {
      userInfo.value = await userApi.getUserInfoById(targetId)
    } catch {
      userInfo.value = null
    }
  }

  /** 每日签到 */
  async function signIn(): Promise<boolean> {
    if (!isLogin.value) {
      openLoginModal()
      return false
    }
    try {
      await userApi.signIn()
      await fetchSignCount()
      ElMessage.success('签到成功，明天再来哦～')
      return true
    } catch {
      return false
    }
  }

  /** 退出登录 */
  async function logout(): Promise<void> {
    try {
      await userApi.logout()
    } catch {
      return // 服务端未确认撤销时不宣称退出成功，保留重试入口。
    }
    clearSession()
    ElMessage.success('已退出登录')
  }

  function clearSession(): void {
    token.value = ''
    clearToken()
    user.value = null
    userInfo.value = null
    signCount.value = 0
    isDemo.value = false
    localStorage.removeItem(DEMO_FLAG_KEY)
  }

  function openLoginModal(redirect = ''): void {
    loginRedirect.value = redirect
    loginModalVisible.value = true
  }

  function closeLoginModal(): void {
    loginModalVisible.value = false
    loginRedirect.value = ''
  }

  return {
    token,
    user,
    userInfo,
    signCount,
    isDemo,
    loginModalVisible,
    loginRedirect,
    initialized,
    isLogin,
    userId,
    nickname,
    avatar,
    init,
    applyLogin,
    afterLogin,
    fetchSignCount,
    fetchUserInfo,
    signIn,
    logout,
    clearSession,
    openLoginModal,
    closeLoginModal,
  }
})
