<template>
  <section
    class="lm-card p-4"
    :class="isBanner ? 'flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between' : ''"
  >
    <!-- 标题与连续签到天数 -->
    <div
      class="flex items-start justify-between gap-3"
      :class="isBanner ? 'sm:min-w-[180px] sm:flex-1' : ''"
    >
      <div class="min-w-0">
        <h3 class="flex items-center gap-1.5 text-base font-semibold text-ink">
          <el-icon :size="18" class="text-brand"><Calendar /></el-icon>
          每日签到
        </h3>
        <p v-if="authStore.isLogin" class="mt-1 text-xs text-ink-secondary">
          已连续签到
          <span class="mx-0.5 text-sm font-semibold text-brand">{{ authStore.signCount }}</span>
          天
        </p>
        <p v-else class="mt-1 text-xs text-ink-muted">登录后开启签到，连续 7 天解锁好礼</p>
      </div>

      <el-tag
        v-if="isBanner && authStore.isLogin && authStore.signCount > 0"
        type="warning"
        effect="plain"
        round
        size="small"
        class="shrink-0"
      >
        连续 {{ authStore.signCount }} 天
      </el-tag>
    </div>

    <!-- 7 天格子装饰：已签到天高亮 -->
    <div
      class="grid grid-cols-7 gap-1.5"
      :class="isBanner ? 'w-full sm:w-[260px] sm:shrink-0' : 'mt-3'"
    >
      <div
        v-for="day in 7"
        :key="day"
        class="flex aspect-square items-center justify-center rounded-lg text-[11px] font-medium transition-colors"
        :class="
          day <= activeDays
            ? 'bg-brand text-white shadow-sm'
            : 'bg-brand-light text-ink-muted'
        "
        :title="`第 ${day} 天`"
      >
        <el-icon v-if="day <= activeDays" :size="14"><Check /></el-icon>
        <template v-else>{{ day }}</template>
      </div>
    </div>

    <!-- 签到按钮 -->
    <div :class="isBanner ? 'w-full shrink-0 sm:w-[132px]' : 'mt-3'">
      <el-button
        type="primary"
        round
        class="w-full"
        :loading="signing"
        :disabled="signButtonDisabled"
        @click="handleSign"
      >
        {{ signButtonText }}
      </el-button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Calendar, Check } from '@element-plus/icons-vue'

import { useAuthStore } from '@/stores/auth'
import { formatDate } from '@/utils/time'

const props = withDefaults(defineProps<{ variant?: 'sidebar' | 'banner' }>(), {
  variant: 'sidebar',
})

const authStore = useAuthStore()

const isBanner = computed(() => props.variant === 'banner')
const signing = ref(false)
/** 今日是否已签到：localStorage 按用户记录，刷新页面后按钮状态保持一致 */
const signedToday = ref(false)

const SIGN_DATE_PREFIX = 'lifemall_sign_date'

function signDateKey(): string {
  return `${SIGN_DATE_PREFIX}:${authStore.userId ?? 'guest'}`
}

function todayText(): string {
  return formatDate(Date.now())
}

function syncSignedState(): void {
  if (!authStore.isLogin) {
    signedToday.value = false
    return
  }
  signedToday.value = localStorage.getItem(signDateKey()) === todayText()
}

watch(() => [authStore.isLogin, authStore.userId], syncSignedState, { immediate: true })

// 通过顶栏等其他入口签到成功后，连续天数会增加，这里同步「今日已签到」状态
watch(
  () => authStore.signCount,
  (count, previous) => {
    if (!authStore.isLogin || previous === undefined) {
      return
    }
    if (count > previous && previous > 0) {
      signedToday.value = true
      localStorage.setItem(signDateKey(), todayText())
    }
  },
)

/** 高亮天数：最多 7 格；今日已签到但连续天数尚未刷新时至少高亮 1 格 */
const activeDays = computed(() => {
  if (!authStore.isLogin) {
    return 0
  }
  const count = Math.max(0, authStore.signCount)
  const highlighted = Math.min(count, 7)
  return signedToday.value ? Math.max(highlighted, 1) : highlighted
})

const signButtonDisabled = computed(() => authStore.isLogin && signedToday.value)

const signButtonText = computed(() => {
  if (!authStore.isLogin) {
    return '登录后签到'
  }
  if (signedToday.value) {
    return '今日已签到'
  }
  return '立即签到'
})

async function handleSign(): Promise<void> {
  if (!authStore.isLogin) {
    authStore.openLoginModal()
    return
  }
  if (signedToday.value || signing.value) {
    return
  }
  signing.value = true
  try {
    const success = await authStore.signIn()
    if (success) {
      signedToday.value = true
      localStorage.setItem(signDateKey(), todayText())
    }
  } finally {
    signing.value = false
  }
}
</script>
