<template>
  <div class="lm-page space-y-6">
    <!-- 顶部 Hero -->
    <section class="relative overflow-hidden rounded-card border border-line bg-gradient-to-br from-brand-light via-white to-white">
      <div class="pointer-events-none absolute -right-20 -top-24 h-64 w-64 rounded-full bg-brand/10 blur-2xl"></div>
      <div class="pointer-events-none absolute -bottom-28 left-1/3 h-56 w-56 rounded-full bg-brand/5 blur-2xl"></div>

      <div class="relative flex flex-col gap-8 px-6 py-8 sm:px-10 sm:py-10 lg:flex-row lg:items-center lg:justify-between">
        <div class="min-w-0 max-w-xl">
          <span class="inline-flex items-center gap-1.5 rounded-full bg-white px-3 py-1 text-xs font-medium text-brand shadow-sm">
            <el-icon :size="13"><Location /></el-icon>
            {{ locationStore.city }} · 本地生活精选
          </span>
          <h1 class="mt-4 text-[26px] font-bold leading-tight text-ink sm:text-[34px]">
            发现城市里的好店与好笔记
          </h1>
          <p class="mt-3 text-sm leading-6 text-ink-secondary sm:text-base">
            跟着探店达人打卡本地好店，限时代金券秒杀、每日签到福利一站直达。
          </p>

          <div class="mt-6 flex items-center gap-2 rounded-full border border-line bg-white p-1.5 shadow-sm sm:max-w-md">
            <el-input
              v-model="searchKeyword"
              placeholder="搜索商户名、地点，如：火锅、茶餐厅"
              clearable
              size="large"
              class="min-w-0 flex-1"
              @keyup.enter="handleSearch"
            >
              <template #prefix>
                <el-icon><Search /></el-icon>
              </template>
            </el-input>
            <el-button type="primary" round size="large" @click="handleSearch">搜索</el-button>
          </div>
        </div>

        <div class="grid shrink-0 grid-cols-3 gap-3">
          <div class="flex w-[88px] flex-col items-center gap-2 rounded-xl bg-white/90 px-2 py-4 shadow-sm">
            <span class="flex h-9 w-9 items-center justify-center rounded-full bg-brand-light text-brand">
              <el-icon :size="18"><Shop /></el-icon>
            </span>
            <span class="text-xs text-ink-secondary">精选好店</span>
          </div>
          <div class="flex w-[88px] flex-col items-center gap-2 rounded-xl bg-white/90 px-2 py-4 shadow-sm">
            <span class="flex h-9 w-9 items-center justify-center rounded-full bg-brand-light text-brand">
              <el-icon :size="18"><EditPen /></el-icon>
            </span>
            <span class="text-xs text-ink-secondary">真实探店</span>
          </div>
          <div class="flex w-[88px] flex-col items-center gap-2 rounded-xl bg-white/90 px-2 py-4 shadow-sm">
            <span class="flex h-9 w-9 items-center justify-center rounded-full bg-brand-light text-brand">
              <el-icon :size="18"><Promotion /></el-icon>
            </span>
            <span class="text-xs text-ink-secondary">限时秒杀</span>
          </div>
        </div>
      </div>
    </section>

    <!-- 分类导航 -->
    <section class="lm-card p-5">
      <div class="mb-4 flex items-center justify-between">
        <h2 class="lm-section-title">精选分类</h2>
        <RouterLink to="/shops" class="flex items-center gap-0.5 text-sm text-ink-muted transition-colors hover:text-brand">
          全部商户
          <el-icon :size="12"><ArrowRight /></el-icon>
        </RouterLink>
      </div>

      <div v-if="categoryStore.loading && categoryStore.shopTypes.length === 0" class="grid grid-cols-5 gap-3 sm:grid-cols-10">
        <el-skeleton v-for="i in 10" :key="i" animated class="flex flex-col items-center">
          <template #template>
            <el-skeleton-item variant="circle" class="h-12 w-12" />
            <el-skeleton-item variant="text" class="mt-2 w-12" />
          </template>
        </el-skeleton>
      </div>

      <div v-else-if="categoryStore.shopTypes.length > 0" class="grid grid-cols-5 gap-3 sm:grid-cols-10">
        <button
          v-for="type in categoryStore.shopTypes"
          :key="type.id"
          type="button"
          class="group flex flex-col items-center gap-2 rounded-xl px-1 py-2 transition-colors hover:bg-brand-light"
          @click="goCategory(type)"
        >
          <span class="flex h-12 w-12 items-center justify-center overflow-hidden rounded-full bg-brand-light transition-transform duration-200 group-hover:-translate-y-0.5">
            <img
              :src="resolveMediaUrl(type.icon)"
              :alt="type.name || '商户分类'"
              class="h-7 w-7 object-contain"
              loading="lazy"
            />
          </span>
          <span class="w-full truncate text-center text-xs text-ink-secondary transition-colors group-hover:text-brand">
            {{ type.name || '未命名分类' }}
          </span>
        </button>
      </div>

      <div v-else class="py-4">
        <el-empty description="分类加载失败，请稍后重试" :image-size="80">
          <el-button round @click="retryCategories">重新加载分类</el-button>
        </el-empty>
      </div>
    </section>

    <!-- 主体：笔记流 + 侧边栏 -->
    <div class="grid grid-cols-1 gap-6 xl:grid-cols-[minmax(0,1fr)_280px]">
      <section class="lm-card min-w-0 overflow-hidden px-4 pb-6 pt-2 sm:px-5">
        <el-tabs
          :model-value="activeTab"
          class="home-tabs"
          @update:model-value="handleTabChange"
        >
          <!-- 热门探店 -->
          <el-tab-pane name="hot">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-icon><TrendCharts /></el-icon>
                热门探店
              </span>
            </template>

            <div class="min-h-[200px]">
              <!-- 首屏骨架屏 -->
              <div
                v-if="hotLoading && hotBlogs.length === 0"
                class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
              >
                <div v-for="i in 8" :key="i" class="overflow-hidden rounded-card border border-line bg-white">
                  <el-skeleton animated>
                    <template #template>
                      <el-skeleton-item variant="image" class="aspect-[4/3] w-full" />
                      <div class="space-y-2 p-3">
                        <el-skeleton-item variant="h3" class="w-full" />
                        <el-skeleton-item variant="text" class="w-2/3" />
                        <el-skeleton-item variant="text" class="w-1/3" />
                      </div>
                    </template>
                  </el-skeleton>
                </div>
              </div>

              <template v-else>
                <el-empty v-if="hotBlogs.length === 0" description="暂时没有热门笔记，去发布你的第一篇探店笔记吧" :image-size="100">
                  <el-button type="primary" round @click="goCreateBlog">写一篇探店笔记</el-button>
                </el-empty>

                <div v-else class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  <BlogCard
                    v-for="blog in hotBlogs"
                    :key="blog.id"
                    :blog="blog"
                    @like="onBlogLike"
                  />
                </div>

                <div v-if="hotBlogs.length > 0" class="mt-6 flex flex-col items-center gap-2 py-1">
                  <span v-if="hotNoMore" class="text-sm text-ink-muted">— 已加载全部热门笔记 —</span>
                  <el-button v-else text type="primary" :loading="hotLoadingMore" @click="loadMoreHot">
                    加载更多
                  </el-button>
                  <div ref="hotSentinel" class="h-1 w-full"></div>
                </div>
              </template>
            </div>
          </el-tab-pane>

          <!-- 关注动态 -->
          <el-tab-pane name="feed">
            <template #label>
              <span class="inline-flex items-center gap-1">
                <el-icon><Bell /></el-icon>
                关注动态
              </span>
            </template>

            <div class="min-h-[200px]">
              <!-- 未登录引导 -->
              <template v-if="!authStore.isLogin">
                <el-empty description="登录后查看你关注的探店达人动态" :image-size="100">
                  <template #image>
                    <el-icon :size="64" class="text-brand/60"><Bell /></el-icon>
                  </template>
                  <el-button type="primary" round size="large" @click="authStore.openLoginModal()">
                    🚀 一键体验登录
                  </el-button>
                  <p class="mt-3 text-xs text-ink-muted">访客体验无需注册，登录后自动关注官方探店达人</p>
                </el-empty>
              </template>

              <template v-else>
                <!-- 首屏骨架屏 -->
                <div
                  v-if="feedLoading && feedBlogs.length === 0"
                  class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
                >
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
                    v-if="feedBlogs.length === 0"
                    description="关注的达人还没有发布新笔记，先去关注几位探店达人吧"
                    :image-size="100"
                  >
                    <el-button round @click="goShops">去逛逛商户</el-button>
                  </el-empty>

                  <div v-else class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                    <BlogCard
                      v-for="blog in feedBlogs"
                      :key="blog.id"
                      :blog="blog"
                      @like="onBlogLike"
                    />
                  </div>

                  <div v-if="feedBlogs.length > 0" class="mt-6 flex flex-col items-center gap-2 py-1">
                    <span v-if="feedNoMore" class="text-sm text-ink-muted">— 已加载全部关注动态 —</span>
                    <el-button v-else text type="primary" :loading="feedLoadingMore" @click="loadMoreFeed">
                      加载更多
                    </el-button>
                    <div ref="feedSentinel" class="h-1 w-full"></div>
                  </div>
                </template>
              </template>
            </div>
          </el-tab-pane>
        </el-tabs>
      </section>

      <!-- 侧边栏 -->
      <aside class="space-y-4 xl:sticky xl:top-24 xl:self-start">
        <SignInCard />

        <section class="lm-card p-4">
          <div class="mb-3 flex items-center justify-between">
            <h2 class="flex items-center gap-1.5 text-base font-semibold text-ink">
              <el-icon class="text-brand"><Shop /></el-icon>
              热门商户
            </h2>
            <RouterLink to="/shops" class="flex items-center gap-0.5 text-xs text-ink-muted transition-colors hover:text-brand">
              全部
              <el-icon :size="11"><ArrowRight /></el-icon>
            </RouterLink>
          </div>

          <div v-if="hotShopsLoading" class="space-y-4">
            <el-skeleton v-for="i in 3" :key="i" animated>
              <template #template>
                <div class="flex gap-3">
                  <el-skeleton-item variant="image" class="h-[84px] w-[112px] rounded-lg" />
                  <div class="flex-1 space-y-2 py-1">
                    <el-skeleton-item variant="h3" class="w-3/4" />
                    <el-skeleton-item variant="text" class="w-1/2" />
                    <el-skeleton-item variant="text" class="w-2/3" />
                  </div>
                </div>
              </template>
            </el-skeleton>
          </div>

          <div v-else-if="hotShops.length === 0" class="py-6 text-center text-xs text-ink-muted">
            <p>附近暂无热门商户</p>
            <el-button link type="primary" size="small" class="mt-1" @click="loadHotShops">刷新看看</el-button>
          </div>

          <div v-else class="space-y-3">
            <ShopCard v-for="shop in hotShops" :key="shop.id" :shop="shop" />
          </div>
        </section>
      </aside>
    </div>
  </div>
</template>

<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowRight, Bell, EditPen, Location, Promotion, Search, Shop, TrendCharts } from '@element-plus/icons-vue'
import { useIntersectionObserver } from '@vueuse/core'

import BlogCard from '@/components/BlogCard.vue'
import ShopCard from '@/components/ShopCard.vue'
import SignInCard from '@/components/SignInCard.vue'
import { getBlogById, getFollowFeed, getHotBlogs, likeBlog, type FollowFeedCursor } from '@/api/blog'
import { getShopsByType } from '@/api/shop'
import { useAuthStore } from '@/stores/auth'
import { useCategoryStore } from '@/stores/category'
import { useLocationStore } from '@/stores/location'
import { resolveMediaUrl } from '@/utils/media'
import type { Blog, Shop as ShopModel, ShopType } from '@/types/api'

/** 热门笔记后端固定分页大小（constants.MaxPageSize = 10） */
const HOT_BLOG_PAGE_SIZE = 10
/** 侧边栏「热门商户」取美食分类（typeId = 1）按人气排序 */
const HOT_SHOP_TYPE_ID = 1
const HOT_SHOP_LIMIT = 5

const router = useRouter()
const authStore = useAuthStore()
const categoryStore = useCategoryStore()
const locationStore = useLocationStore()

const searchKeyword = ref('')
const activeTab = ref<string>('hot')

/* ------------------------- 热门探店 ------------------------- */
const hotBlogs = ref<Blog[]>([])
const hotCurrent = ref(1)
const hotLoading = ref(true)
const hotLoadingMore = ref(false)
const hotNoMore = ref(false)
const hotLoaded = ref(false)
const hotSentinel = ref<HTMLElement | null>(null)
let hotSeq = 0

async function fetchHot(reset: boolean): Promise<void> {
  if (!reset && (hotLoading.value || hotLoadingMore.value || hotNoMore.value || !hotLoaded.value)) {
    return
  }
  const seq = reset ? ++hotSeq : hotSeq
  if (reset) {
    hotCurrent.value = 1
    hotBlogs.value = []
    hotNoMore.value = false
    hotLoaded.value = false
    hotLoading.value = true
    hotLoadingMore.value = false
  } else {
    hotLoadingMore.value = true
  }
  try {
    const page = await getHotBlogs(hotCurrent.value)
    if (seq !== hotSeq) {
      return
    }
    hotBlogs.value = hotBlogs.value.concat(page)
    hotLoaded.value = true
    if (page.length < HOT_BLOG_PAGE_SIZE) {
      hotNoMore.value = true
    } else {
      hotCurrent.value += 1
    }
    scheduleAutoFill(
      () => hotSentinel.value,
      () => hotLoaded.value && !hotNoMore.value,
      loadMoreHot,
    )
  } catch {
    // 错误提示已由 axios 拦截器统一处理，这里只复位 loading
  } finally {
    if (seq === hotSeq) {
      hotLoading.value = false
      hotLoadingMore.value = false
    }
  }
}

function loadMoreHot(): void {
  void fetchHot(false)
}

/**
 * 内容不足以撑满视口时自动继续加载下一页，
 * 避免 IntersectionObserver 因哨兵一直处于可视区而不再触发回调。
 */
function scheduleAutoFill(
  getSentinel: () => HTMLElement | null,
  hasMore: () => boolean,
  load: () => void,
): void {
  void nextTick(() => {
    const sentinel = getSentinel()
    if (!sentinel || !hasMore()) {
      return
    }
    if (sentinel.getBoundingClientRect().top <= window.innerHeight + 240) {
      load()
    }
  })
}

/* ------------------------- 关注动态 Feed ------------------------- */
const feedBlogs = ref<Blog[]>([])
const feedCursor = ref<FollowFeedCursor>({ lastId: Date.now(), offset: 0, cursorId: 0 })
const feedLoading = ref(false)
const feedLoadingMore = ref(false)
const feedNoMore = ref(false)
const feedLoaded = ref(false)
const feedSentinel = ref<HTMLElement | null>(null)
let feedSeq = 0

function resetFeedState(): void {
  feedSeq += 1
  feedBlogs.value = []
  feedCursor.value = { lastId: Date.now(), offset: 0, cursorId: 0 }
  feedNoMore.value = false
  feedLoaded.value = false
  feedLoading.value = false
  feedLoadingMore.value = false
}

async function fetchFeed(reset: boolean): Promise<void> {
  if (!authStore.isLogin) {
    return
  }
  if (!reset && (feedLoading.value || feedLoadingMore.value || feedNoMore.value || !feedLoaded.value)) {
    return
  }
  const seq = reset ? ++feedSeq : feedSeq
  if (reset) {
    feedBlogs.value = []
    feedCursor.value = { lastId: Date.now(), offset: 0, cursorId: 0 }
    feedNoMore.value = false
    feedLoaded.value = false
    feedLoading.value = true
    feedLoadingMore.value = false
  } else {
    feedLoadingMore.value = true
  }
  try {
    // 复合游标：首次 (now, 0, 0)，之后 (minTime, offset, lastId)
    const result = await getFollowFeed({ ...feedCursor.value })
    if (seq !== feedSeq) {
      return
    }
    feedLoaded.value = true
    if (!result || result.list.length === 0) {
      feedNoMore.value = true
      return
    }
    feedBlogs.value = feedBlogs.value.concat(result.list)
    feedCursor.value = {
      lastId: result.minTime,
      offset: result.offset,
      cursorId: result.lastId,
    }
    scheduleAutoFill(
      () => feedSentinel.value,
      () => feedLoaded.value && !feedNoMore.value && authStore.isLogin,
      loadMoreFeed,
    )
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    if (seq === feedSeq) {
      feedLoading.value = false
      feedLoadingMore.value = false
    }
  }
}

function loadMoreFeed(): void {
  void fetchFeed(false)
}

/* ------------------------- 热门商户 ------------------------- */
const hotShops = ref<ShopModel[]>([])
const hotShopsLoading = ref(false)
let hotShopSeq = 0

async function loadHotShops(): Promise<void> {
  const seq = ++hotShopSeq
  hotShopsLoading.value = true
  try {
    const list = await getShopsByType({
      typeId: HOT_SHOP_TYPE_ID,
      current: 1,
      sortBy: 'comments',
      x: locationStore.x,
      y: locationStore.y,
    })
    if (seq !== hotShopSeq) {
      return
    }
    hotShops.value = list.slice(0, HOT_SHOP_LIMIT)
  } catch {
    if (seq === hotShopSeq) {
      hotShops.value = []
    }
  } finally {
    if (seq === hotShopSeq) {
      hotShopsLoading.value = false
    }
  }
}

/* ------------------------- 交互 ------------------------- */
function handleTabChange(value: string | number): void {
  activeTab.value = String(value)
}

function handleSearch(): void {
  const keyword = searchKeyword.value.trim()
  if (!keyword) {
    ElMessage.warning('请输入商户名或地点关键词')
    return
  }
  void router.push({ path: '/shops', query: { keyword } })
}

function goCategory(type: ShopType): void {
  const query: Record<string, string> = { typeId: String(type.id) }
  if (type.name) {
    query.typeName = type.name
  }
  void router.push({ path: '/shops', query })
}

function goShops(): void {
  void router.push('/shops')
}

function goCreateBlog(): void {
  void router.push('/blogs/new')
}

function retryCategories(): void {
  void categoryStore.fetchShopTypes(true)
}

/** 点赞后按契约刷新单条笔记状态（未登录则拉起登录弹窗） */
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

/* ------------------------- 无限滚动 ------------------------- */
const { stop: stopHotObserver } = useIntersectionObserver(
  hotSentinel,
  (entries) => {
    if (entries[0]?.isIntersecting) {
      loadMoreHot()
    }
  },
  { rootMargin: '240px' },
)

const { stop: stopFeedObserver } = useIntersectionObserver(
  feedSentinel,
  (entries) => {
    if (entries[0]?.isIntersecting) {
      loadMoreFeed()
    }
  },
  { rootMargin: '240px' },
)

onBeforeUnmount(() => {
  stopHotObserver()
  stopFeedObserver()
})

/* ------------------------- 生命周期与联动 ------------------------- */
onMounted(() => {
  void categoryStore.fetchShopTypes()
  void fetchHot(true)
  void loadHotShops()
})

// 切换 Tab：关注动态首次进入或登录后自动加载
watch(activeTab, (tab) => {
  if (tab === 'feed' && authStore.isLogin && !feedLoaded.value && !feedLoading.value) {
    void fetchFeed(true)
  }
})

// 登录态变化：登录后在关注 Tab 自动加载；退出登录时清空 Feed
watch(
  () => authStore.isLogin,
  (loggedIn) => {
    if (!loggedIn) {
      resetFeedState()
      return
    }
    if (activeTab.value === 'feed') {
      void fetchFeed(true)
    }
  },
)

// 定位变化后刷新热门商户的距离信息
watch([() => locationStore.x, () => locationStore.y], () => {
  void loadHotShops()
})
</script>

<style scoped>
.home-tabs :deep(.el-tabs__content) {
  overflow: hidden;
}

.home-tabs :deep(.el-tabs__item) {
  font-size: 15px;
  font-weight: 500;
}
</style>
