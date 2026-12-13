<template>
  <div class="lm-page flex justify-center">
    <div class="w-full max-w-[460px] pb-6 pt-2 sm:pt-6">
      <!-- 品牌区 -->
      <div class="mb-6 flex flex-col items-center text-center">
        <RouterLink to="/" class="flex items-center gap-2.5">
          <span class="flex h-12 w-12 items-center justify-center rounded-2xl bg-brand text-xl font-bold text-white shadow-card">
            L
          </span>
          <span class="flex flex-col items-start leading-tight">
            <span class="text-lg font-semibold text-ink">LifeMall</span>
            <span class="text-[11px] text-ink-muted">生活商城 · 本地生活精选</span>
          </span>
        </RouterLink>

        <h1 class="mt-6 text-2xl font-bold text-ink">登录 LifeMall</h1>
        <p class="mt-2 text-sm text-ink-muted">登录后即可点赞收藏、每日签到、抢限时秒杀券</p>
      </div>

      <!-- 登录表单 -->
      <div class="lm-card p-6 shadow-card sm:p-8">
        <LoginForm :redirect="redirect" @success="onSuccess" />
      </div>

      <div class="mt-5 flex items-center justify-center">
        <RouterLink to="/" class="flex items-center gap-1 text-xs text-ink-muted transition-colors hover:text-brand">
          先随便逛逛
          <el-icon :size="11"><ArrowRight /></el-icon>
        </RouterLink>
      </div>

      <p class="mt-3 text-center text-[11px] leading-5 text-ink-muted">
        LifeMall · 本地生活探店与优惠券秒杀演示项目
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight } from '@element-plus/icons-vue'

import LoginForm from '@/components/LoginForm.vue'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const redirect = computed(() => {
  const value = route.query.redirect
  return typeof value === 'string' ? value : ''
})

/** 只允许站内路径回跳，避免开放重定向 */
function safeRedirect(target: string): string {
  if (!target || !target.startsWith('/') || target.startsWith('//')) {
    return '/'
  }
  return target
}

onMounted(() => {
  // 已登录用户直接回首页
  if (authStore.isLogin) {
    void router.replace('/')
  }
})

function onSuccess(): void {
  // 登录成功：有 redirect 则回跳，否则回首页
  void router.replace(safeRedirect(redirect.value))
}
</script>
