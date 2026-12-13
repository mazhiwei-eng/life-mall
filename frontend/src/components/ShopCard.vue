<template>
  <div ref="rootRef" class="w-full">
    <RouterLink
      :to="`/shops/${props.shop.id}`"
      class="lm-card lm-card-hover group flex overflow-hidden"
      :aria-label="`查看商户：${shopName}`"
    >
      <!-- 左图：宽卡片 168×126；窄容器（如首页侧边栏）自动缩小 -->
      <div
        class="relative shrink-0 self-stretch overflow-hidden bg-canvas"
        :class="isCompact ? 'min-h-[84px] w-[84px]' : 'min-h-[104px] w-[128px] sm:min-h-[126px] sm:w-[168px]'"
      >
        <img
          v-if="hasImage && !imageError"
          :src="coverUrl"
          :alt="shopName"
          class="h-full w-full object-cover transition-transform duration-300 ease-out group-hover:scale-105"
          loading="lazy"
          @error="imageError = true"
        />
        <div v-else class="flex h-full w-full items-center justify-center text-ink-muted">
          <el-icon :size="isCompact ? 22 : 30"><Shop /></el-icon>
        </div>
      </div>

      <div
        class="flex min-w-0 flex-1 items-stretch justify-between gap-2"
        :class="isCompact ? 'p-2.5' : 'p-3 sm:p-4'"
      >
        <!-- 中部：名称 / 评分 / 商圈地址 / 营业时间 -->
        <div class="flex min-w-0 flex-1 flex-col">
          <div class="flex min-w-0 items-center gap-2">
            <h3
              class="lm-ellipsis min-w-0 font-semibold text-ink"
              :class="isCompact ? 'text-sm' : 'text-[15px] sm:text-base'"
            >
              {{ shopName }}
            </h3>
            <el-tag v-if="typeName" size="small" effect="plain" round class="shrink-0">
              {{ typeName }}
            </el-tag>
          </div>

          <div class="mt-1.5 flex flex-wrap items-center gap-x-1.5 gap-y-1">
            <span class="text-sm font-semibold leading-none text-brand">{{ scoreText }}</span>
            <el-rate
              :model-value="scoreValue"
              :colors="rateColors"
              size="small"
              disabled
              allow-half
              style="height: 20px; --el-rate-icon-margin: 2px"
            />
          </div>

          <p class="lm-ellipsis mt-1.5 flex items-center gap-1 text-xs text-ink-secondary">
            <el-icon :size="13" class="shrink-0"><Location /></el-icon>
            <span class="lm-ellipsis">{{ areaText }}</span>
          </p>

          <p class="lm-ellipsis mt-1 flex items-center gap-1 text-xs text-ink-muted">
            <el-icon :size="13" class="shrink-0"><Clock /></el-icon>
            <span class="lm-ellipsis">{{ openHoursText }}</span>
          </p>

          <!-- 窄容器下折叠展示人均 / 距离 / 评论 -->
          <p
            v-if="isCompact"
            class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-ink-muted"
          >
            <span v-if="avgPriceText">{{ avgPriceText }}/人</span>
            <span v-if="distanceText">{{ distanceText }}</span>
            <span>评论 {{ commentsText }}</span>
          </p>
        </div>

        <!-- 右侧：人均 / 距离 / 评论数（宽卡片显示） -->
        <div
          v-if="!isCompact"
          class="flex w-[92px] shrink-0 flex-col items-end justify-between text-right sm:w-[104px]"
        >
          <div class="w-full">
            <p v-if="avgPriceText" class="text-sm font-semibold text-ink">
              {{ avgPriceText }}<span class="text-xs font-normal text-ink-muted">/人</span>
            </p>
            <p v-else class="text-xs text-ink-muted">人均待完善</p>

            <p
              v-if="distanceText"
              class="mt-1 flex items-center justify-end gap-0.5 text-xs text-ink-secondary"
            >
              <el-icon :size="12"><Location /></el-icon>
              <span>{{ distanceText }}</span>
            </p>
          </div>

          <p class="text-xs text-ink-muted">评论 {{ commentsText }}</p>
        </div>
      </div>
    </RouterLink>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { Clock, Location, Shop } from '@element-plus/icons-vue'

import { useCategoryStore } from '@/stores/category'
import type { Shop as ShopModel } from '@/types/api'
import { firstImage, splitImages } from '@/utils/media'
import { formatCount, formatDistance, formatScore } from '@/utils/price'

const props = withDefaults(defineProps<{ shop: ShopModel; showTypeTag?: boolean }>(), {
  showTypeTag: false,
})

const categoryStore = useCategoryStore()

const rootRef = ref<HTMLDivElement | null>(null)
/** 容器宽度不足时切换紧凑布局（如首页 280px 侧边栏），避免卡片内容被挤压溢出 */
const isCompact = ref(false)
const imageError = ref(false)

let resizeObserver: ResizeObserver | null = null

const shopImages = computed(() => splitImages(props.shop.images))
const hasImage = computed(() => shopImages.value.length > 0)
const coverUrl = computed(() => firstImage(props.shop.images))

const shopName = computed(() => props.shop.name?.trim() || '未命名商户')
const scoreText = computed(() => formatScore(props.shop.score))
/** 数据库评分 ×10 保存，el-rate 需要 0~5 */
const scoreValue = computed(() => {
  const raw = Number(props.shop.score)
  if (!Number.isFinite(raw) || raw <= 0) {
    return 0
  }
  return Math.min(5, raw / 10)
})
const rateColors: string[] = ['#FF6633', '#FF6633', '#FF6633']

const commentsText = computed(() => formatCount(props.shop.comments))
const distanceText = computed(() => formatDistance(props.shop.distance))
const avgPriceText = computed(() => {
  // 注意：tb_shop.avg_price 语义为「整数元」（model 注释：均价，取整数；旧版页面直接 ￥{{avgPrice}}/人），
  // 与 Voucher 的 payValue/actualValue（分）不同，这里不能再除以 100。
  const price = Number(props.shop.avgPrice)
  if (!Number.isFinite(price) || price <= 0) {
    return ''
  }
  return `¥${Math.round(price)}`
})
const openHoursText = computed(() => props.shop.openHours?.trim() || '营业时间待更新')

const areaText = computed(() => {
  const parts = [props.shop.area, props.shop.address]
    .map((item) => (typeof item === 'string' ? item.trim() : ''))
    .filter(Boolean)
  return parts.length > 0 ? parts.join(' · ') : '地址待完善'
})

const typeName = computed(() =>
  props.showTypeTag ? categoryStore.getTypeName(props.shop.typeId) : '',
)

watch(
  () => [props.shop.id, props.shop.images],
  () => {
    imageError.value = false
  },
)

onMounted(() => {
  // 仅在需要展示分类标签时懒加载分类字典，store 内部已做缓存与并发去重
  if (props.showTypeTag) {
    void categoryStore.fetchShopTypes()
  }
  if (typeof ResizeObserver === 'function' && rootRef.value) {
    resizeObserver = new ResizeObserver((entries) => {
      const width = entries[0]?.contentRect.width ?? 0
      if (width > 0) {
        isCompact.value = width < 420
      }
    })
    resizeObserver.observe(rootRef.value)
  }
})

onBeforeUnmount(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
})
</script>
