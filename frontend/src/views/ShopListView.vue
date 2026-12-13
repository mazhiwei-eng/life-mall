<template>
  <div class="lm-page space-y-5">
    <!-- 筛选区 -->
    <section class="lm-card p-5">
      <div class="flex flex-col gap-4">
        <div class="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-xs text-ink-muted">
              <RouterLink to="/" class="transition-colors hover:text-brand">首页</RouterLink>
              <el-icon :size="11"><ArrowRight /></el-icon>
              <span>商户列表</span>
            </div>
            <h1 class="mt-2 truncate text-2xl font-bold text-ink">{{ pageTitle }}</h1>
            <p class="mt-1 text-sm text-ink-muted">{{ resultTip }}</p>
          </div>

          <div
            v-if="isKeywordMode"
            class="flex shrink-0 items-center gap-1.5 self-start rounded-full bg-brand-light px-3 py-1.5 text-sm text-brand"
          >
            <el-icon :size="14"><Search /></el-icon>
            <span class="max-w-[220px] truncate">{{ keyword }}</span>
            <el-button link type="primary" size="small" @click="clearKeyword">清除</el-button>
          </div>
        </div>

        <!-- 分类筛选条 -->
        <div class="flex items-center gap-2 overflow-x-auto pb-1">
          <button
            type="button"
            class="shrink-0 rounded-full border px-4 py-1.5 text-sm transition-colors"
            :class="
              isAllMode
                ? 'border-brand bg-brand font-medium text-white'
                : 'border-line bg-white text-ink-secondary hover:border-brand hover:text-brand'
            "
            @click="goAll"
          >
            全部
          </button>
          <button
            v-for="type in categoryStore.shopTypes"
            :key="type.id"
            type="button"
            class="flex shrink-0 items-center gap-1.5 rounded-full border px-4 py-1.5 text-sm transition-colors"
            :class="
              isTypeActive(type.id)
                ? 'border-brand bg-brand font-medium text-white'
                : 'border-line bg-white text-ink-secondary hover:border-brand hover:text-brand'
            "
            @click="goType(type)"
          >
            <img
              v-if="type.icon"
              :src="resolveMediaUrl(type.icon)"
              :alt="type.name || '分类'"
              class="h-4 w-4 object-contain"
              loading="lazy"
            />
            {{ type.name || '未命名分类' }}
          </button>
          <el-skeleton
            v-if="categoryStore.loading && categoryStore.shopTypes.length === 0"
            :rows="1"
            animated
            class="w-40 shrink-0"
          />
        </div>

        <!-- 排序 -->
        <div class="flex flex-col gap-3 border-t border-line pt-4 sm:flex-row sm:items-center sm:justify-between">
          <div class="flex items-center gap-1.5 text-sm text-ink-muted">
            <el-icon :size="14"><Sort /></el-icon>
            <span v-if="canSort">排序方式</span>
            <span v-else-if="isKeywordMode">搜索结果按名称匹配展示</span>
            <span v-else>全部分类按默认顺序展示</span>
          </div>
          <el-radio-group v-if="canSort" :model-value="sortBy" @change="handleSortChange">
            <el-radio-button value="distance">综合排序</el-radio-button>
            <el-radio-button value="comments">人气最高</el-radio-button>
            <el-radio-button value="score">评分最高</el-radio-button>
          </el-radio-group>
          <el-button v-else-if="categoryStore.shopTypes.length === 0" link type="primary" size="small" @click="retryCategories">
            重新加载分类
          </el-button>
        </div>
      </div>
    </section>

    <!-- 首屏骨架屏 -->
    <div v-if="loading && shops.length === 0" class="grid grid-cols-1 gap-4 xl:grid-cols-2">
      <div v-for="i in 6" :key="i" class="lm-card p-4">
        <el-skeleton animated>
          <template #template>
            <div class="flex gap-4">
              <el-skeleton-item variant="image" class="h-[126px] w-[168px] shrink-0 rounded-lg" />
              <div class="flex-1 space-y-3 py-1">
                <el-skeleton-item variant="h3" class="w-2/3" />
                <el-skeleton-item variant="text" class="w-1/2" />
                <el-skeleton-item variant="text" class="w-3/4" />
                <el-skeleton-item variant="text" class="w-1/3" />
              </div>
            </div>
          </template>
        </el-skeleton>
      </div>
    </div>

    <!-- 空状态 -->
    <div v-else-if="shops.length === 0" class="lm-card px-6 py-12">
      <el-empty :description="emptyText" :image-size="120">
        <el-button v-if="isKeywordMode" round @click="clearKeyword">清除搜索条件</el-button>
        <el-button v-else round @click="goAll">查看全部商户</el-button>
      </el-empty>
    </div>

    <!-- 商户列表 -->
    <template v-else>
      <div class="grid grid-cols-1 gap-4 xl:grid-cols-2">
        <ShopCard v-for="shop in shops" :key="shop.id" :shop="shop" show-type-tag />
      </div>

      <div class="flex flex-col items-center gap-2 py-3">
        <span v-if="noMore" class="text-sm text-ink-muted">— 已加载全部商户 —</span>
        <el-button v-else text type="primary" :loading="loadingMore" @click="loadMore">加载更多</el-button>
        <div ref="sentinel" class="h-1 w-full"></div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowRight, Search, Sort } from '@element-plus/icons-vue'
import { useIntersectionObserver } from '@vueuse/core'

import ShopCard from '@/components/ShopCard.vue'
import { searchShops, getShopsByType } from '@/api/shop'
import { useCategoryStore } from '@/stores/category'
import { useLocationStore } from '@/stores/location'
import { resolveMediaUrl } from '@/utils/media'
import type { Shop, ShopSortBy, ShopType } from '@/types/api'

/** 后端分页大小：关键词搜索/全部商户为 10 条，按分类查询为 5 条 */
const SEARCH_PAGE_SIZE = 10
const TYPE_PAGE_SIZE = 5

const route = useRoute()
const router = useRouter()
const categoryStore = useCategoryStore()
const locationStore = useLocationStore()

const keyword = computed(() => {
  const value = route.query.keyword
  return typeof value === 'string' ? value.trim() : ''
})

const typeId = computed<number | null>(() => {
  const value = route.query.typeId
  const parsed = typeof value === 'string' ? Number(value) : Number.NaN
  return Number.isInteger(parsed) && parsed > 0 ? parsed : null
})

const typeName = computed(() => {
  const value = route.query.typeName
  return typeof value === 'string' ? value : ''
})

const isKeywordMode = computed(() => keyword.value.length > 0)
const isAllMode = computed(() => !isKeywordMode.value && typeId.value === null)
const canSort = computed(() => !isKeywordMode.value && !isAllMode.value)

const pageTitle = computed(() => {
  if (isKeywordMode.value) {
    return `搜索「${keyword.value}」`
  }
  if (typeId.value !== null) {
    return typeName.value || categoryStore.getTypeName(typeId.value) || '分类商户'
  }
  return '全部商户'
})

const emptyText = computed(() => {
  if (isKeywordMode.value) {
    return `没有找到与「${keyword.value}」相关的商户，换个关键词试试吧`
  }
  if (isAllMode.value) {
    return '暂时还没有上架的商户'
  }
  return '该分类下暂时还没有商户'
})

const sortBy = ref<string>('distance')
const shops = ref<Shop[]>([])
const current = ref(1)
const loading = ref(true)
const loadingMore = ref(false)
const noMore = ref(false)
const loaded = ref(false)
const sentinel = ref<HTMLElement | null>(null)
let loadSeq = 0

const resultTip = computed(() => {
  if (loading.value && shops.value.length === 0) {
    return '正在为你寻找附近的好店…'
  }
  if (shops.value.length === 0) {
    return '换个筛选条件看看吧'
  }
  return noMore.value
    ? `共为你找到 ${shops.value.length} 家好店`
    : `已为你找到 ${shops.value.length} 家好店，继续下滑查看更多`
})

function normalizeSortBy(value: string): ShopSortBy {
  if (value === 'distance' || value === 'comments' || value === 'score') {
    return value
  }
  return ''
}

function currentPageSize(): number {
  return isKeywordMode.value || isAllMode.value ? SEARCH_PAGE_SIZE : TYPE_PAGE_SIZE
}

/** 按当前路由条件取一页数据 */
async function fetchPage(page: number): Promise<Shop[]> {
  if (isKeywordMode.value) {
    return searchShops({ name: keyword.value, current: page })
  }
  const id = typeId.value
  if (id !== null) {
    return getShopsByType({
      typeId: id,
      current: page,
      sortBy: normalizeSortBy(sortBy.value),
      x: locationStore.x,
      y: locationStore.y,
    })
  }
  // 「全部」模式：后端 /shop/of/name 在 name 为空时返回全部商户
  return searchShops({ name: '', current: page })
}

/** 重新加载第一页：先重置 current / list / noMore，再发起请求 */
async function reload(): Promise<void> {
  current.value = 1
  shops.value = []
  noMore.value = false
  loaded.value = false

  const seq = ++loadSeq
  loading.value = true
  loadingMore.value = false

  try {
    const page = await fetchPage(1)
    if (seq !== loadSeq) {
      return
    }
    shops.value = page
    loaded.value = true
    current.value = 2
    if (page.length < currentPageSize()) {
      noMore.value = true
    }
    scheduleAutoFill()
  } catch {
    // 错误提示已由 axios 拦截器统一处理，这里只复位 loading
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

async function loadMore(): Promise<void> {
  if (loading.value || loadingMore.value || noMore.value || !loaded.value) {
    return
  }
  const seq = loadSeq
  loadingMore.value = true
  try {
    const page = await fetchPage(current.value)
    if (seq !== loadSeq) {
      return
    }
    if (page.length === 0) {
      noMore.value = true
      return
    }
    shops.value = shops.value.concat(page)
    current.value += 1
    if (page.length < currentPageSize()) {
      noMore.value = true
    }
    scheduleAutoFill()
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    if (seq === loadSeq) {
      loadingMore.value = false
    }
  }
}

function handleSortChange(value: string | number | boolean | undefined): void {
  sortBy.value = typeof value === 'string' ? value : 'distance'
  void reload()
}

/**
 * 首屏内容不足以撑满视口时自动补拉下一页，
 * 避免 IntersectionObserver 因哨兵一直可见而不再触发回调。
 */
function scheduleAutoFill(): void {
  void nextTick(() => {
    const el = sentinel.value
    if (!el || !loaded.value || noMore.value) {
      return
    }
    if (el.getBoundingClientRect().top <= window.innerHeight + 240) {
      void loadMore()
    }
  })
}

/* ------------------------- 筛选交互 ------------------------- */
function isTypeActive(id: number): boolean {
  return !isKeywordMode.value && typeId.value === id
}

function goAll(): void {
  if (isAllMode.value && !isKeywordMode.value) {
    return
  }
  void router.push({ path: '/shops' })
}

function goType(type: ShopType): void {
  if (!isKeywordMode.value && typeId.value === type.id) {
    return
  }
  const query: Record<string, string> = { typeId: String(type.id) }
  if (type.name) {
    query.typeName = type.name
  }
  void router.push({ path: '/shops', query })
}

function clearKeyword(): void {
  void router.push({ path: '/shops' })
}

function retryCategories(): void {
  void categoryStore.fetchShopTypes(true)
}

/* ------------------------- 无限滚动 ------------------------- */
const { stop } = useIntersectionObserver(
  sentinel,
  (entries) => {
    if (entries[0]?.isIntersecting) {
      void loadMore()
    }
  },
  { rootMargin: '240px' },
)

onBeforeUnmount(stop)

/* ------------------------- 生命周期与路由联动 ------------------------- */
onMounted(() => {
  void categoryStore.fetchShopTypes()
  void reload()
})

// 同一路由复用组件时，query 变化需要重新加载
watch(
  () => [route.query.keyword, route.query.typeId, route.query.typeName],
  () => {
    void reload()
  },
)

// 定位变化会影响距离排序结果
watch([() => locationStore.x, () => locationStore.y], () => {
  if (canSort.value && normalizeSortBy(sortBy.value) === 'distance') {
    void reload()
  }
})
</script>
