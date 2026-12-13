<template>
  <div class="lm-page">
    <!-- 面包屑 -->
    <nav class="mb-4 flex items-center gap-1.5 text-sm text-ink-muted">
      <RouterLink to="/" class="transition-colors hover:text-brand">首页</RouterLink>
      <el-icon :size="11"><ArrowRight /></el-icon>
      <RouterLink to="/shops" class="transition-colors hover:text-brand">商户列表</RouterLink>
      <el-icon :size="11"><ArrowRight /></el-icon>
      <span class="max-w-[240px] truncate text-ink">{{ shop?.name || '商户详情' }}</span>
      <RouterLink to="/shops" class="ml-auto flex shrink-0 items-center gap-1 text-xs transition-colors hover:text-brand">
        <el-icon :size="12"><ArrowLeft /></el-icon>
        返回商户列表
      </RouterLink>
    </nav>

    <!-- 首屏骨架屏 -->
    <div v-if="loading && !shop" class="grid gap-6 lg:grid-cols-12">
      <div class="space-y-6 lg:col-span-8">
        <div class="lm-card p-3">
          <el-skeleton animated>
            <template #template>
              <el-skeleton-item variant="image" class="aspect-[16/9] w-full rounded-lg" />
            </template>
          </el-skeleton>
        </div>
        <div class="lm-card p-6">
          <el-skeleton animated :rows="4" />
        </div>
        <div class="lm-card p-6">
          <el-skeleton animated :rows="3" />
        </div>
      </div>
      <div class="lg:col-span-4">
        <div class="lm-card p-6">
          <el-skeleton animated :rows="6" />
        </div>
      </div>
    </div>

    <!-- 商户不存在 -->
    <div v-else-if="!shop" class="lm-card px-6 py-16">
      <el-empty description="没有找到这家商户，可能已下架或链接有误" :image-size="120">
        <el-button type="primary" round @click="goShopList">返回商户列表</el-button>
      </el-empty>
    </div>

    <!-- 左 8 右 4 -->
    <div v-else class="grid gap-6 lg:grid-cols-12">
      <div class="min-w-0 space-y-6 lg:col-span-8">
        <!-- 门店图集 -->
        <section class="lm-card overflow-hidden p-3">
          <div class="relative overflow-hidden rounded-lg bg-canvas">
            <el-image
              v-if="activeImage"
              :src="activeImage"
              :alt="shop.name"
              fit="cover"
              class="aspect-[16/9] w-full"
              :preview-src-list="galleryImages"
              :initial-index="activeImageIndex"
              preview-teleported
              hide-on-click-modal
            >
              <template #placeholder>
                <div class="flex h-full w-full items-center justify-center bg-canvas text-ink-muted">
                  <el-icon :size="28" class="animate-pulse"><Picture /></el-icon>
                </div>
              </template>
              <template #error>
                <div class="flex h-full w-full flex-col items-center justify-center gap-2 bg-canvas text-ink-muted">
                  <el-icon :size="36"><Picture /></el-icon>
                  <span class="text-xs">图片加载失败</span>
                </div>
              </template>
            </el-image>
            <div v-else class="flex aspect-[16/9] w-full flex-col items-center justify-center gap-2 bg-canvas text-ink-muted">
              <el-icon :size="40"><Picture /></el-icon>
              <span class="text-sm">商家暂未上传门店图片</span>
            </div>

            <span
              v-if="galleryImages.length > 1"
              class="absolute bottom-3 right-3 rounded-full bg-black/55 px-2.5 py-0.5 text-xs text-white"
            >
              {{ activeImageIndex + 1 }} / {{ galleryImages.length }}
            </span>
          </div>

          <div v-if="galleryImages.length > 1" class="mt-2 flex gap-2 overflow-x-auto pb-1">
            <button
              v-for="(image, index) in galleryImages"
              :key="image + index"
              type="button"
              class="h-14 w-20 shrink-0 overflow-hidden rounded-md border-2 bg-canvas transition-opacity"
              :class="index === activeImageIndex ? 'border-brand' : 'border-transparent opacity-75 hover:opacity-100'"
              @click="activeImageIndex = index"
            >
              <img :src="image" :alt="`门店图片 ${index + 1}`" class="h-full w-full object-cover" loading="lazy" />
            </button>
          </div>
        </section>

        <!-- 商户信息卡 -->
        <section class="lm-card p-6">
          <div class="flex flex-col gap-5 sm:flex-row sm:items-start sm:justify-between">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-2">
                <h1 class="text-2xl font-bold text-ink">{{ shop.name }}</h1>
                <el-tag v-if="shopTypeName" size="small" effect="plain">{{ shopTypeName }}</el-tag>
              </div>

              <div class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-ink-secondary">
                <span class="flex items-center gap-1.5">
                  <el-rate
                    :model-value="shop.score / 10"
                    disabled
                    allow-half
                    :colors="['#FF6633', '#FF6633', '#FF6633']"
                  />
                  <span class="font-semibold text-brand">{{ formatScore(shop.score) }}</span>
                  <span class="text-ink-muted">分</span>
                </span>
                <span>{{ formatCount(shop.comments) }} 条评价</span>
                <span>已售 {{ formatCount(shop.sold) }}</span>
              </div>

              <div class="mt-4 space-y-2 text-sm text-ink-secondary">
                <p class="flex items-start gap-2">
                  <el-icon class="mt-0.5 shrink-0 text-ink-muted"><Location /></el-icon>
                  <span>{{ shop.area ? `${shop.area} · ` : '' }}{{ shop.address }}</span>
                </p>
                <p class="flex items-center gap-2">
                  <el-icon class="shrink-0 text-ink-muted"><Clock /></el-icon>
                  <span>营业时间：{{ shop.openHours || '商家暂未提供' }}</span>
                </p>
              </div>
            </div>

            <div class="shrink-0 rounded-xl bg-brand-light px-6 py-4 text-center">
              <div class="text-xs text-ink-muted">人均消费</div>
              <div class="mt-1 text-2xl font-bold text-brand">{{ avgPriceText }}</div>
              <div class="mt-1 text-xs text-ink-muted">{{ distanceText }}</div>
            </div>
          </div>
        </section>

        <!-- 限时优惠 / 秒杀券 -->
        <section class="lm-card p-6">
          <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <h2 class="flex items-center gap-2 text-[18px] font-semibold text-ink">
              <el-icon class="text-brand"><Ticket /></el-icon>
              限时优惠
            </h2>
            <span class="text-xs text-ink-muted">秒杀券库存有限，先到先得</span>
          </div>

          <div v-if="vouchersLoading" class="space-y-3">
            <el-skeleton v-for="i in 2" :key="i" animated :rows="2" />
          </div>
          <el-empty v-else-if="sortedVouchers.length === 0" description="商家暂未上架优惠券，敬请期待" :image-size="90" />
          <div v-else class="space-y-3">
            <VoucherCard
              v-for="voucher in sortedVouchers"
              :key="voucher.id"
              :voucher="voucher"
              :shop-id="shop.id"
              @refresh="loadVouchers"
            />
          </div>
        </section>

        <!-- 探店笔记 -->
        <section class="lm-card p-6">
          <div class="mb-4 flex flex-wrap items-center justify-between gap-2">
            <h2 class="flex items-center gap-2 text-[18px] font-semibold text-ink">
              <el-icon class="text-brand"><EditPen /></el-icon>
              探店笔记
            </h2>
            <el-button type="primary" plain round size="small" @click="goCreateBlog">
              <el-icon class="mr-1"><EditPen /></el-icon>
              写一条该店探店笔记
            </el-button>
          </div>

          <div v-if="blogsLoading && blogs.length === 0" class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <div v-for="i in 4" :key="i" class="overflow-hidden rounded-card border border-line bg-white">
              <el-skeleton animated>
                <template #template>
                  <el-skeleton-item variant="image" class="aspect-[4/3] w-full" />
                  <div class="space-y-2 p-3">
                    <el-skeleton-item variant="h3" class="w-full" />
                    <el-skeleton-item variant="text" class="w-2/3" />
                  </div>
                </template>
              </el-skeleton>
            </div>
          </div>

          <template v-else>
            <el-empty
              v-if="blogs.length === 0"
              description="还没有这家店的探店笔记，来写第一条吧"
              :image-size="90"
            >
              <el-button round @click="goCreateBlog">写探店笔记</el-button>
            </el-empty>

            <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
              <BlogCard v-for="blog in blogs" :key="blog.id" :blog="blog" @like="onBlogLike" />
            </div>

            <div v-if="blogs.length > 0" class="mt-5 flex flex-col items-center gap-2">
              <span v-if="blogsNoMore" class="text-sm text-ink-muted">— 已加载全部探店笔记 —</span>
              <el-button v-else text type="primary" :loading="blogsLoadingMore" @click="loadMoreBlogs">
                加载更多
              </el-button>
              <div ref="blogsSentinel" class="h-1 w-full"></div>
            </div>
          </template>
        </section>
      </div>

      <!-- 右栏 -->
      <aside class="space-y-4 lg:col-span-4 lg:sticky lg:top-24 lg:self-start">
        <div class="space-y-4">
          <section class="lm-card p-5">
            <h2 class="mb-4 text-[18px] font-semibold text-ink">商户概览</h2>
            <dl class="space-y-3.5 text-sm">
              <div class="flex items-center justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">综合评分</dt>
                <dd class="flex items-center gap-1.5">
                  <el-rate
                    :model-value="shop.score / 10"
                    disabled
                    allow-half
                    size="small"
                    :colors="['#FF6633', '#FF6633', '#FF6633']"
                  />
                  <span class="font-medium text-brand">{{ formatScore(shop.score) }} 分</span>
                </dd>
              </div>
              <div class="flex items-center justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">人均消费</dt>
                <dd class="font-medium text-ink">{{ avgPriceText }}</dd>
              </div>
              <div class="flex items-center justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">距离你</dt>
                <dd class="font-medium text-ink">{{ distanceText }}</dd>
              </div>
              <div class="flex items-start justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">联系电话</dt>
                <dd class="text-right text-ink-secondary">商家暂未提供，可到店咨询</dd>
              </div>
              <div class="flex items-start justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">营业时间</dt>
                <dd class="text-right text-ink-secondary">{{ shop.openHours || '商家暂未提供' }}</dd>
              </div>
              <div class="flex items-start justify-between gap-3">
                <dt class="shrink-0 text-ink-muted">门店地址</dt>
                <dd class="text-right text-ink-secondary">{{ shop.address }}</dd>
              </div>
            </dl>
          </section>

          <section class="lm-card p-5">
            <h3 class="flex items-center gap-2 text-base font-semibold text-ink">
              <el-icon class="text-brand"><Promotion /></el-icon>
              到店提示
            </h3>
            <ul class="mt-3 space-y-2 text-sm leading-6 text-ink-secondary">
              <li>秒杀成功后可到「个人中心 - 我的优惠券订单」查看订单号与订单状态。</li>
              <li>到店出示订单号即可核销，具体使用规则以券面说明为准。</li>
              <li>商家信息仍在持续完善中，建议出行前先确认营业时间。</li>
            </ul>
            <el-button round class="mt-4 w-full" @click="goShopList">
              <el-icon class="mr-1"><ArrowLeft /></el-icon>
              返回商户列表
            </el-button>
          </section>
        </div>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ArrowLeft,
  ArrowRight,
  Clock,
  EditPen,
  Location,
  Picture,
  Promotion,
  Ticket,
} from '@element-plus/icons-vue'
import { useIntersectionObserver } from '@vueuse/core'

import BlogCard from '@/components/BlogCard.vue'
import VoucherCard from '@/components/VoucherCard.vue'
import { getBlogById, getBlogsByShop, likeBlog } from '@/api/blog'
import { getShopById } from '@/api/shop'
import { getVouchersByShop } from '@/api/voucher'
import { useAuthStore } from '@/stores/auth'
import { useCategoryStore } from '@/stores/category'
import { useLocationStore } from '@/stores/location'
import { formatDistance, formatCount, formatScore } from '@/utils/price'
import { splitImages } from '@/utils/media'
import type { Blog, Shop, Voucher } from '@/types/api'

/** 商户笔记后端分页大小（constants.MaxPageSize = 10） */
const BLOG_PAGE_SIZE = 10
/** 地球平均半径（米），与后端 Haversine 距离计算口径保持一致 */
const EARTH_RADIUS_METERS = 6371000

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const categoryStore = useCategoryStore()
const locationStore = useLocationStore()

const shopIdNumber = computed(() => {
  const value = route.params.id
  const parsed = typeof value === 'string' ? Number(value) : Number.NaN
  return Number.isInteger(parsed) && parsed > 0 ? parsed : 0
})

const shop = ref<Shop | null>(null)
const loading = ref(true)
let shopSeq = 0

const galleryImages = computed(() => (shop.value ? splitImages(shop.value.images) : []))
const activeImageIndex = ref(0)
const activeImage = computed(() => galleryImages.value[activeImageIndex.value] ?? '')
const shopTypeName = computed(() => (shop.value ? categoryStore.getTypeName(shop.value.typeId) : ''))

/**
 * 人均消费：后端 tb_shop.avg_price 注释为「均价，取整数」，实际接口返回 80/290 等
 * 整数元值（已用线上接口核验），因此直接展示，不能再按「分」换算。
 */
const avgPriceText = computed(() => {
  const price = Number(shop.value?.avgPrice ?? 0)
  if (!Number.isFinite(price) || price <= 0) {
    return '暂无'
  }
  return `¥${price}/人`
})

/** 经纬度 Haversine 距离（商户详情接口不返回 distance 时的前端兜底） */
function haversineMeters(lng1: number, lat1: number, lng2: number, lat2: number): number {
  const toRad = (value: number): number => (value * Math.PI) / 180
  const dLat = toRad(lat2 - lat1)
  const dLng = toRad(lng2 - lng1)
  const a =
    Math.sin(dLat / 2) ** 2 +
    Math.cos(toRad(lat1)) * Math.cos(toRad(lat2)) * Math.sin(dLng / 2) ** 2
  return 2 * EARTH_RADIUS_METERS * Math.asin(Math.sqrt(a))
}

const distanceText = computed(() => {
  const current = shop.value
  if (!current) {
    return ''
  }
  if (current.distance && current.distance > 0) {
    return formatDistance(current.distance)
  }
  if (Number.isFinite(current.x) && Number.isFinite(current.y)) {
    const meters = haversineMeters(locationStore.x, locationStore.y, current.x, current.y)
    return formatDistance(meters) || '距离未知'
  }
  return '距离未知'
})

const vouchers = ref<Voucher[]>([])
const vouchersLoading = ref(false)
let voucherSeq = 0

const sortedVouchers = computed(() => {
  // 秒杀券优先展示，其余保持接口返回顺序
  return [...vouchers.value].sort((a, b) => Number(b.type === 1) - Number(a.type === 1))
})

/* ------------------------- 数据加载 ------------------------- */
async function loadShop(): Promise<void> {
  const id = shopIdNumber.value
  if (id <= 0) {
    shop.value = null
    loading.value = false
    return
  }
  const seq = ++shopSeq
  loading.value = true
  try {
    const data = await getShopById(id)
    if (seq !== shopSeq) {
      return
    }
    shop.value = data
    activeImageIndex.value = 0
  } catch {
    // 错误提示已由 axios 拦截器统一处理
    if (seq === shopSeq) {
      shop.value = null
    }
  } finally {
    if (seq === shopSeq) {
      loading.value = false
    }
  }
}

async function loadVouchers(): Promise<void> {
  const id = shopIdNumber.value
  if (id <= 0) {
    vouchers.value = []
    vouchersLoading.value = false
    return
  }
  const seq = ++voucherSeq
  vouchers.value = []
  vouchersLoading.value = true
  try {
    const list = await getVouchersByShop(id)
    if (seq !== voucherSeq) {
      return
    }
    vouchers.value = list
  } catch {
    if (seq === voucherSeq) {
      vouchers.value = []
    }
  } finally {
    if (seq === voucherSeq) {
      vouchersLoading.value = false
    }
  }
}

/* ------------------------- 探店笔记（无限滚动） ------------------------- */
const blogs = ref<Blog[]>([])
const blogsCurrent = ref(1)
const blogsLoading = ref(false)
const blogsLoadingMore = ref(false)
const blogsNoMore = ref(false)
const blogsLoaded = ref(false)
const blogsSentinel = ref<HTMLElement | null>(null)
let blogsSeq = 0

async function fetchBlogs(reset: boolean): Promise<void> {
  const id = shopIdNumber.value
  if (id <= 0) {
    return
  }
  if (!reset && (blogsLoading.value || blogsLoadingMore.value || blogsNoMore.value || !blogsLoaded.value)) {
    return
  }
  const seq = reset ? ++blogsSeq : blogsSeq
  if (reset) {
    blogsCurrent.value = 1
    blogs.value = []
    blogsNoMore.value = false
    blogsLoaded.value = false
    blogsLoading.value = true
    blogsLoadingMore.value = false
  } else {
    blogsLoadingMore.value = true
  }
  try {
    const page = await getBlogsByShop({ shopId: id, current: blogsCurrent.value })
    if (seq !== blogsSeq) {
      return
    }
    blogs.value = blogs.value.concat(page)
    blogsLoaded.value = true
    if (page.length < BLOG_PAGE_SIZE) {
      blogsNoMore.value = true
    } else {
      blogsCurrent.value += 1
    }
    scheduleAutoFill()
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    if (seq === blogsSeq) {
      blogsLoading.value = false
      blogsLoadingMore.value = false
    }
  }
}

function loadMoreBlogs(): void {
  void fetchBlogs(false)
}

/** 内容不足以撑满视口时自动补拉下一页，避免哨兵持续可见导致无限滚动停摆 */
function scheduleAutoFill(): void {
  void nextTick(() => {
    const el = blogsSentinel.value
    if (!el || !blogsLoaded.value || blogsNoMore.value) {
      return
    }
    if (el.getBoundingClientRect().top <= window.innerHeight + 240) {
      loadMoreBlogs()
    }
  })
}

/* ------------------------- 交互 ------------------------- */
const likePendingIds = ref<number[]>([])
async function handleBlogLike(blog: Blog): Promise<void> {
  if (!authStore.isLogin) {
    authStore.openLoginModal()
    return
  }
  if (likePendingIds.value.includes(blog.id)) {
    return
  }
  likePendingIds.value.push(blog.id)
  try {
    await likeBlog(blog.id)
    const fresh = await getBlogById(blog.id)
    Object.assign(blog, fresh)
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    likePendingIds.value = likePendingIds.value.filter((id) => id !== blog.id)
  }
}

function onBlogLike(blog: Blog): void {
  void handleBlogLike(blog)
}

function goCreateBlog(): void {
  const currentShop = shop.value
  const query: Record<string, string> = { shopId: String(shopIdNumber.value) }
  if (currentShop?.name) {
    query.shopName = currentShop.name
  }
  void router.push({ path: '/blogs/new', query })
}

function goShopList(): void {
  void router.push('/shops')
}

/* ------------------------- 无限滚动 ------------------------- */
const { stop } = useIntersectionObserver(
  blogsSentinel,
  (entries) => {
    if (entries[0]?.isIntersecting) {
      loadMoreBlogs()
    }
  },
  { rootMargin: '240px' },
)

onBeforeUnmount(stop)

/* ------------------------- 生命周期与路由联动 ------------------------- */
function reloadAll(): void {
  activeImageIndex.value = 0
  shop.value = null
  vouchers.value = []
  if (shopIdNumber.value <= 0) {
    loading.value = false
    vouchersLoading.value = false
    blogs.value = []
    blogsLoading.value = false
    blogsLoadingMore.value = false
    return
  }
  void loadShop()
  void loadVouchers()
  void fetchBlogs(true)
}

onMounted(() => {
  void categoryStore.fetchShopTypes()
  reloadAll()
})

// 同一路由复用组件时（/shops/1 -> /shops/2），参数变化需重新加载
watch(
  () => route.params.id,
  (value, oldValue) => {
    if (value !== oldValue) {
      reloadAll()
    }
  },
)
</script>
