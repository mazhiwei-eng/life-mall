<template>
  <el-dialog
    v-model="dialogVisible"
    width="min(440px, 92vw)"
    append-to-body
    destroy-on-close
    align-center
    :close-on-click-modal="false"
    @closed="handleClosed"
  >
    <template #header>
      <div class="flex items-center gap-3 pr-6">
        <span
          class="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-brand text-lg font-bold text-white shadow-sm"
        >
          L
        </span>
        <div class="min-w-0">
          <h2 class="text-lg font-semibold text-ink">欢迎来到 LifeMall</h2>
          <p class="mt-0.5 text-xs text-ink-muted">登录后即可点赞、收藏、发布探店笔记</p>
        </div>
      </div>
    </template>

    <LoginForm :redirect="authStore.loginRedirect" @success="handleSuccess" />
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import LoginForm from '@/components/LoginForm.vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

/**
 * 打开弹窗时暂存 redirect：authStore.afterLogin() 内部会 closeLoginModal() 清空 loginRedirect，
 * 因此必须在打开瞬间就把目标地址记下来，登录成功后由弹窗统一跳转。
 */
const pendingRedirect = ref('')

/** 双向绑定 authStore.loginModalVisible，关闭时统一走 closeLoginModal 清理 redirect */
const dialogVisible = computed<boolean>({
  get: () => authStore.loginModalVisible,
  set: (visible: boolean) => {
    if (visible) {
      authStore.loginModalVisible = true
    } else {
      authStore.closeLoginModal()
    }
  },
})

watch(
  () => authStore.loginModalVisible,
  (visible) => {
    if (!visible) {
      return
    }
    // 已登录时无需再次登录，直接关闭弹窗
    if (authStore.isLogin) {
      authStore.closeLoginModal()
      return
    }
    pendingRedirect.value = authStore.loginRedirect
  },
  { immediate: true },
)

// 弹窗已打开时若再次调用 openLoginModal(newRedirect)，同步更新待回跳地址
watch(
  () => authStore.loginRedirect,
  (redirect) => {
    if (authStore.loginModalVisible) {
      pendingRedirect.value = redirect
    }
  },
)

function handleSuccess(): void {
  const redirect = pendingRedirect.value || authStore.loginRedirect
  pendingRedirect.value = ''
  authStore.closeLoginModal()
  if (redirect.startsWith('/') && !redirect.startsWith('//')) {
    void router.push(redirect)
  }
}

function handleClosed(): void {
  pendingRedirect.value = ''
  if (!authStore.loginModalVisible && authStore.loginRedirect) {
    authStore.closeLoginModal()
  }
}
</script>
