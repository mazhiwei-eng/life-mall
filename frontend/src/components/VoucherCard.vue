<template>
  <div class="lm-card flex overflow-hidden">
    <!-- 左侧价格区 -->
    <div
      class="relative flex w-[112px] shrink-0 flex-col items-center justify-center gap-1 bg-brand-light px-2 py-4 text-center sm:w-[128px]"
    >
      <p class="text-xl font-bold leading-none text-brand sm:text-2xl">{{ payPriceText }}</p>
      <p
        v-if="discountText"
        class="rounded-full bg-brand/10 px-2 py-0.5 text-[11px] font-medium text-brand"
      >
        {{ discountText }}
      </p>
      <p class="text-[11px] text-ink-muted line-through">门市价 {{ actualPriceText }}</p>
      <!-- 票券虚线分隔 -->
      <span class="absolute inset-y-2 right-0 border-l border-dashed border-brand/40"></span>
    </div>

    <!-- 右侧内容区 -->
    <div class="flex min-w-0 flex-1 flex-col p-3 sm:p-4">
      <div class="min-w-0">
        <div class="flex items-center gap-1.5">
          <span
            class="shrink-0 rounded-full px-2 py-0.5 text-[11px] font-medium"
            :class="isSeckill ? 'bg-brand text-white' : 'bg-canvas text-ink-secondary'"
          >
            {{ isSeckill ? '限时秒杀' : '到店核销' }}
          </span>
          <h3 class="lm-ellipsis min-w-0 text-sm font-semibold text-ink">{{ titleText }}</h3>
        </div>

        <p v-if="subtitleText" class="lm-ellipsis mt-1 text-xs text-ink-muted">
          {{ subtitleText }}
        </p>
        <p v-if="rulesText" class="lm-clamp-2 mt-1 break-words text-[11px] leading-4 text-ink-muted">
          {{ rulesText }}
        </p>
        <p v-if="validityText" class="mt-1 flex items-center gap-1 text-[11px] text-ink-muted">
          <el-icon :size="12" class="shrink-0"><Clock /></el-icon>
          <span>{{ validityText }}</span>
        </p>
      </div>

      <div class="mt-3 flex flex-wrap items-end justify-between gap-2">
        <div class="min-w-[150px] flex-1 space-y-1.5">
          <p v-if="countdown" class="flex items-center gap-1 text-xs text-ink-secondary">
            <el-icon :size="13" class="shrink-0 text-brand"><Timer /></el-icon>
            <span>{{ countdown.label }}</span>
            <span class="font-mono text-[13px] font-semibold text-brand">
              {{ countdown.text }}
            </span>
          </p>
          <p v-else-if="isSeckill" class="text-xs" :class="statusTextClass">
            {{ statusText }}
          </p>
          <p v-else class="text-xs text-ink-muted">到店出示券码核销 · 暂不支持在线购买</p>

          <div v-if="isSeckill" class="flex items-center gap-2">
            <div class="h-1.5 min-w-[60px] flex-1 overflow-hidden rounded-full bg-brand-light">
              <div
                class="h-full rounded-full bg-brand transition-all duration-300"
                :style="{ width: `${stockPercent}%` }"
              ></div>
            </div>
            <span class="shrink-0 text-[11px] text-ink-muted">{{ stockText }}</span>
          </div>
        </div>

        <el-button
          type="primary"
          round
          class="shrink-0"
          :plain="!isSeckill || phase !== 'active'"
          :loading="loading"
          :aria-disabled="seckillDisabled ? 'true' : 'false'"
          :title="seckillDisabled ? seckillHint : ''"
          @click="handleBuy"
        >
          {{ actionText }}
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, h, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Clock, Timer } from '@element-plus/icons-vue'

import { seckillVoucher } from '@/api/voucher'
import { useAuthStore } from '@/stores/auth'
import type { Voucher } from '@/types/api'
import { calcDiscount, formatPriceFromFen } from '@/utils/price'
import { stripHtml } from '@/utils/sanitize'
import { formatDateTime, formatSeckillCountdown, remainingMs } from '@/utils/time'

const props = defineProps<{ voucher: Voucher; shopId?: number | string }>()

const emit = defineEmits<{
  'seckill-success': [orderId: string]
  refresh: []
}>()

const authStore = useAuthStore()
const router = useRouter()

type SeckillPhase = 'not-start' | 'active' | 'ended' | 'sold-out' | 'offline'

const now = ref(Date.now())
const loading = ref(false)

// 后端 Voucher 只返回剩余库存（无初始库存字段），以组件挂载时的库存为基数绘制库存条
const stockBase = ref(1)

let tickTimer: ReturnType<typeof setInterval> | null = null

/** 后端零值时间（0001-01-01）视为未设置 */
function normalizeTimeValue(value?: string | null): string {
  if (!value) {
    return ''
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 2000) {
    return ''
  }
  return value
}

function toTimestamp(value?: string | null): number | null {
  const normalized = normalizeTimeValue(value)
  if (!normalized) {
    return null
  }
  const timestamp = new Date(normalized).getTime()
  return Number.isFinite(timestamp) ? timestamp : null
}

const isSeckill = computed(() => props.voucher.type === 1)
const beginTs = computed(() => toTimestamp(props.voucher.beginTime))
const endTs = computed(() => toTimestamp(props.voucher.endTime))

const beginRemainMs = computed(() =>
  beginTs.value === null ? 0 : remainingMs(beginTs.value, now.value),
)
const endRemainMs = computed(() => (endTs.value === null ? 0 : remainingMs(endTs.value, now.value)))

const stockRemaining = computed(() => {
  const raw = Number(props.voucher.stock)
  return Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 0
})

watch(
  () => props.voucher.id,
  () => {
    stockBase.value = Math.max(1, stockRemaining.value)
  },
  { immediate: true },
)

const stockPercent = computed(() => {
  const base = Math.max(1, stockBase.value)
  return Math.min(100, Math.max(0, Math.round((stockRemaining.value / base) * 100)))
})

/** 秒杀阶段：每秒 tick 驱动重新计算，跨过开抢/结束时间点自动切换 */
const phase = computed<SeckillPhase>(() => {
  const voucher = props.voucher
  if (voucher.status === 2 || voucher.status === 3) {
    return 'offline'
  }
  if (beginTs.value !== null && now.value < beginTs.value) {
    return 'not-start'
  }
  if (endTs.value !== null && now.value >= endTs.value) {
    return 'ended'
  }
  if (stockRemaining.value <= 0) {
    return 'sold-out'
  }
  return 'active'
})

const countdown = computed<{ label: string; text: string } | null>(() => {
  if (!isSeckill.value) {
    return null
  }
  if (phase.value === 'not-start') {
    return { label: '距开抢', text: formatSeckillCountdown(beginRemainMs.value) }
  }
  if (phase.value === 'active') {
    if (endTs.value === null) {
      return { label: '限时抢购', text: '进行中' }
    }
    return { label: '距结束', text: formatSeckillCountdown(endRemainMs.value) }
  }
  return null
})

const statusText = computed(() => {
  switch (phase.value) {
    case 'not-start':
      return '即将开抢'
    case 'active':
      return '限时秒杀进行中'
    case 'sold-out':
      return '库存已抢光'
    case 'offline':
      return props.voucher.status === 3 ? '优惠券已过期' : '优惠券已下架'
    default:
      return '活动已结束'
  }
})

const statusTextClass = computed(() =>
  phase.value === 'active' ? 'text-ink-secondary' : 'text-ink-muted',
)

const seckillDisabled = computed(() => isSeckill.value && phase.value !== 'active')

/** 不可抢购时的具体原因：点击按钮时提示，避免"按钮点不动又不知道为什么" */
const seckillHint = computed<string>(() => {
  switch (phase.value) {
    case 'not-start': {
      const begin = formatDateTime(normalizeTimeValue(props.voucher.beginTime))
      return begin ? `活动将于 ${begin} 开抢，敬请期待` : '活动尚未开始，敬请期待'
    }
    case 'ended':
      return '活动已结束，下次早点来哦'
    case 'sold-out':
      return '手慢了，库存已被抢光'
    case 'offline':
      return props.voucher.status === 3 ? '优惠券已过期' : '优惠券已下架'
    default:
      return ''
  }
})

const actionText = computed(() => {
  if (!isSeckill.value) {
    return '立即领取'
  }
  switch (phase.value) {
    case 'not-start':
      return '即将开抢'
    case 'active':
      return '立即抢购'
    case 'sold-out':
      return '已抢光'
    case 'offline':
      return props.voucher.status === 3 ? '已过期' : '已下架'
    default:
      return '已结束'
  }
})

const titleText = computed(() => props.voucher.title?.trim() || '优惠代金券')
const subtitleText = computed(() => props.voucher.subTitle?.trim() || '')
const rulesText = computed(() => stripHtml(props.voucher.rules))
const payPriceText = computed(() => formatPriceFromFen(props.voucher.payValue))
const actualPriceText = computed(() => formatPriceFromFen(props.voucher.actualValue))
const discountText = computed(() => calcDiscount(props.voucher.actualValue, props.voucher.payValue))
const stockText = computed(() =>
  stockRemaining.value > 0 ? `剩余 ${stockRemaining.value} 张` : '库存已抢光',
)

const validityText = computed(() => {
  const begin = formatDateTime(normalizeTimeValue(props.voucher.beginTime))
  const end = formatDateTime(normalizeTimeValue(props.voucher.endTime))
  if (begin && end) {
    return `${begin} 至 ${end}`
  }
  if (end) {
    return `有效期至 ${end}`
  }
  if (begin) {
    return `${begin} 起可用`
  }
  return ''
})

/** 抢购成功弹窗：订单号按字符串完整展示，等宽字体 + 跳转我的订单 */
function showSuccessDialog(orderId: string): void {
  const content = h('div', { class: 'space-y-2 text-left' }, [
    h('p', { class: 'text-sm text-ink-secondary' }, '抢购成功，订单已进入排队出单流程。'),
    h('p', { class: 'rounded-lg bg-canvas px-3 py-2 text-xs text-ink-secondary' }, [
      '订单号：',
      h('span', { class: 'break-all font-mono font-semibold text-ink' }, orderId),
    ]),
    h('p', { class: 'text-xs text-ink-muted' }, '可在「我的优惠券订单」中查看出单进度。'),
  ])

  void ElMessageBox.alert(content, '抢购成功', {
    confirmButtonText: '查看我的订单',
    type: 'success',
  })
    .then(() => {
      void router.push({ path: '/me', query: { tab: 'orders' } })
    })
    .catch(() => {
      // 用户直接关闭弹窗，无需处理
    })
}

async function handleBuy(): Promise<void> {
  if (loading.value) {
    return
  }
  if (!isSeckill.value) {
    ElMessage.info('普通代金券暂不支持在线购买，请到店咨询商家领取')
    return
  }
  // 不可抢购时不用禁用按钮，点击后直接告诉用户原因（未开始 / 已结束 / 已抢光）
  if (phase.value !== 'active') {
    ElMessage.warning(seckillHint.value || statusText.value || '当前不可抢购')
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal()
    return
  }
  loading.value = true
  try {
    const orderId = await seckillVoucher(props.voucher.id)
    emit('seckill-success', orderId)
    emit('refresh')
    showSuccessDialog(orderId)
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  // 秒杀券才需要每秒刷新倒计时 / 阶段
  if (!isSeckill.value) {
    return
  }
  tickTimer = setInterval(() => {
    now.value = Date.now()
  }, 1000)
})

onBeforeUnmount(() => {
  if (tickTimer !== null) {
    clearInterval(tickTimer)
    tickTimer = null
  }
})
</script>
