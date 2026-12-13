<template>
  <div class="lm-page space-y-5">
    <!-- 未登录引导 -->
    <div v-if="!authStore.isLogin" class="lm-card flex flex-col items-center justify-center gap-4 py-20">
      <el-empty description="登录后即可查看你的个人中心" :image-size="120" />
      <el-button type="primary" round @click="authStore.openLoginModal(route.fullPath)">登录 / 体验</el-button>
    </div>

    <template v-else>
      <!-- 资料加载骨架 -->
      <div v-if="profileLoading" class="lm-card overflow-hidden">
        <div class="h-28 animate-pulse bg-canvas" />
        <div class="p-6">
          <el-skeleton animated :rows="3" />
        </div>
      </div>

      <template v-else>
        <!-- 个人 Banner -->
        <section class="lm-card overflow-hidden">
          <div class="h-24 bg-gradient-to-r from-brand-light via-[#FFE8DD] to-white" />
          <div class="flex flex-col gap-4 px-5 pb-5 sm:flex-row sm:items-end sm:justify-between sm:px-6">
            <div class="-mt-10 flex min-w-0 items-end gap-4">
              <el-avatar :size="84" :src="avatarUrl" class="shrink-0 border-4 border-white bg-canvas shadow-card" />
              <div class="min-w-0 pb-1">
                <div class="flex flex-wrap items-center gap-2">
                  <h1 class="truncate text-xl font-bold text-ink">{{ authStore.nickname }}</h1>
                  <el-tag v-if="authStore.isDemo" size="small" effect="plain" type="warning">体验账号</el-tag>
                </div>
                <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-ink-muted">
                  <span class="flex items-center gap-1">
                    <el-icon :size="13"><Location /></el-icon>
                    {{ cityText }}
                  </span>
                  <span>粉丝 {{ formatCount(authStore.userInfo?.fans) }}</span>
                  <span>关注 {{ formatCount(authStore.userInfo?.followee) }}</span>
                </div>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2.5 sm:pb-1">
              <el-button type="primary" round @click="router.push('/blogs/new')">
                <el-icon class="mr-1"><EditPen /></el-icon>
                发笔记
              </el-button>
              <el-button round :loading="logoutLoading" @click="handleLogout">
                <el-icon class="mr-1"><SwitchButton /></el-icon>
                退出登录
              </el-button>
            </div>
          </div>

          <!-- 个人简介：修复历史 Bug —— 必须渲染 userInfo.introduce 本身 -->
          <div class="mx-5 mb-5 rounded-card bg-canvas px-4 py-3 sm:mx-6 sm:mb-6">
            <p class="whitespace-pre-wrap break-words text-sm leading-6" :class="hasIntroduce ? 'text-ink-secondary' : 'text-ink-muted'">
              {{ introduceText }}
            </p>
          </div>
        </section>

        <!-- 每日签到卡（banner 变体） -->
        <SignInCard variant="banner" />

        <!-- Tabs：我的笔记 / 我的优惠券订单 -->
        <section class="lm-card px-4 py-4 sm:px-6 sm:py-5">
          <el-tabs v-model="activeTab">
            <!-- 我的笔记 -->
            <el-tab-pane label="我的笔记" name="blogs">
              <div class="pt-1">
                <div v-if="blogs.loading" class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  <div v-for="n in 4" :key="`blog-skeleton-${n}`" class="lm-card overflow-hidden">
                    <el-skeleton animated>
                      <template #template>
                        <el-skeleton-item variant="image" class="!h-40 !w-full" />
                        <div class="space-y-3 p-4">
                          <el-skeleton-item variant="h3" class="w-3/4" />
                          <el-skeleton-item variant="text" class="w-full" />
                          <el-skeleton-item variant="text" class="w-1/2" />
                        </div>
                      </template>
                    </el-skeleton>
                  </div>
                </div>

                <el-empty v-else-if="blogs.list.length === 0" description="还没有发布过探店笔记">
                  <el-button type="primary" round @click="router.push('/blogs/new')">去发第一篇笔记</el-button>
                </el-empty>

                <template v-else>
                  <div class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                    <BlogCard
                      v-for="item in blogs.list"
                      :key="item.id"
                      :blog="item"
                      @like="handleBlogLike"
                    />
                  </div>
                  <div ref="blogsSentinel" class="h-1" />
                  <div class="mt-4 flex justify-center">
                    <el-button
                      v-if="!blogs.noMore"
                      text
                      :loading="blogs.loadingMore"
                      @click="loadMoreBlogs"
                    >
                      加载更多
                    </el-button>
                    <span v-else class="text-xs text-ink-muted">已加载全部笔记</span>
                  </div>
                </template>
              </div>
            </el-tab-pane>

            <!-- 我的优惠券订单 -->
            <el-tab-pane label="我的优惠券订单" name="orders">
              <div class="pt-1">
                <div v-if="orders.loading" class="space-y-3">
                  <div v-for="n in 2" :key="`order-skeleton-${n}`" class="rounded-card border border-line bg-canvas p-4">
                    <el-skeleton animated :rows="3" />
                  </div>
                </div>

                <el-empty v-else-if="orders.list.length === 0" description="还没有优惠券订单，去抢一张券吧～">
                  <el-button type="primary" round @click="router.push('/shops')">去逛商户</el-button>
                </el-empty>

                <template v-else>
                  <div class="space-y-3">
                    <article
                      v-for="order in orders.list"
                      :key="order.id"
                      class="rounded-card border border-line bg-canvas p-4 transition-colors hover:border-brand/30"
                    >
                      <!-- 商户 + 状态 -->
                      <div class="flex flex-wrap items-center justify-between gap-2">
                        <div class="flex min-w-0 items-center gap-2">
                          <el-icon class="shrink-0 text-ink-muted"><Shop /></el-icon>
                          <span class="truncate text-sm font-medium text-ink">{{ order.shopName || '未知商户' }}</span>
                        </div>
                        <div class="flex shrink-0 items-center gap-2">
                          <el-tag v-if="order.pending" size="small" type="warning" effect="light">
                            <el-icon class="is-loading mr-1"><Loading /></el-icon>
                            排队出单中
                          </el-tag>
                          <el-tag v-else size="small" effect="light" :type="statusMeta(order).type">
                            {{ statusMeta(order).label }}
                          </el-tag>
                        </div>
                      </div>

                      <!-- 券标题 + 金额 -->
                      <div class="mt-3 flex flex-wrap items-start justify-between gap-3">
                        <div class="min-w-0">
                          <p class="truncate text-sm font-semibold text-ink">{{ order.voucherTitle || '代金券' }}</p>
                          <p v-if="order.subTitle" class="mt-0.5 truncate text-xs text-ink-muted">{{ order.subTitle }}</p>
                        </div>
                        <div class="shrink-0 text-right">
                          <p class="text-base font-semibold text-brand">{{ formatPriceFromFen(order.payValue) }}</p>
                          <p class="text-xs text-ink-muted">面值 {{ formatPriceFromFen(order.actualValue) }}</p>
                        </div>
                      </div>

                      <!-- 订单号（64 位字符串，完整展示防精度丢失） + 支付方式 + 下单时间 -->
                      <div class="mt-3 flex flex-wrap items-center gap-x-5 gap-y-1.5 border-t border-line pt-3 text-xs text-ink-muted">
                        <span class="flex min-w-0 items-start gap-1">
                          <span class="shrink-0">订单号</span>
                          <span class="min-w-0 break-all font-mono text-xs text-ink-secondary">{{ order.id }}</span>
                          <button
                            type="button"
                            class="mt-0.5 shrink-0 cursor-pointer text-ink-muted transition-colors hover:text-brand"
                            aria-label="复制订单号"
                            @click="copyOrderId(order.id)"
                          >
                            <el-icon :size="13"><CopyDocument /></el-icon>
                          </button>
                        </span>
                        <span>支付方式：{{ payTypeText(order.payType) }}</span>
                        <span>下单时间：{{ formatDateTime(order.createTime) || '—' }}</span>
                      </div>
                    </article>
                  </div>

                  <div ref="ordersSentinel" class="h-1" />
                  <div class="mt-4 flex justify-center">
                    <el-button
                      v-if="!orders.noMore"
                      text
                      :loading="orders.loadingMore"
                      @click="loadMoreOrders"
                    >
                      加载更多
                    </el-button>
                    <span v-else class="text-xs text-ink-muted">已加载全部订单</span>
                  </div>
                </template>
              </div>
            </el-tab-pane>
          </el-tabs>
        </section>
      </template>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useIntersectionObserver } from '@vueuse/core'
import { ElMessage, ElMessageBox } from 'element-plus'
import { CopyDocument, EditPen, Loading, Location, Shop, SwitchButton } from '@element-plus/icons-vue'

import BlogCard from '@/components/BlogCard.vue'
import SignInCard from '@/components/SignInCard.vue'
import { getBlogById, likeBlog, getMyBlogs } from '@/api/blog'
import { getMyVoucherOrders } from '@/api/voucher'
import { useAuthStore } from '@/stores/auth'
import type { Blog, MyVoucherOrderItem } from '@/types/api'
import { formatCount, formatPriceFromFen } from '@/utils/price'
import { formatDateTime } from '@/utils/time'
import { resolveMediaUrl } from '@/utils/media'

type TabName = 'blogs' | 'orders'
type TagType = 'success' | 'info' | 'warning' | 'danger' | 'primary'

interface PagedState<T> {
  list: T[]
  current: number
  loading: boolean
  loadingMore: boolean
  noMore: boolean
}

const PAGE_SIZE = 10

const ORDER_STATUS_META: Record<number, { label: string; type: TagType }> = {
  1: { label: '未支付', type: 'warning' },
  2: { label: '已支付', type: 'success' },
  3: { label: '已核销', type: 'primary' },
  4: { label: '已取消', type: 'info' },
  5: { label: '退款中', type: 'warning' },
  6: { label: '已退款', type: 'info' },
}

const PAY_TYPE_TEXT: Record<number, string> = {
  1: '余额支付',
  2: '支付宝',
  3: '微信支付',
}

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const profileLoading = ref(true)
const logoutLoading = ref(false)
const likeLoadingId = ref<number | null>(null)

const activeTab = ref<TabName>(normalizeTab(route.query.tab))

const blogs = reactive<PagedState<Blog>>({
  list: [],
  current: 1,
  loading: false,
  loadingMore: false,
  noMore: false,
})

const orders = reactive<PagedState<MyVoucherOrderItem>>({
  list: [],
  current: 1,
  loading: false,
  loadingMore: false,
  noMore: false,
})

const blogsSentinel = ref<HTMLElement | null>(null)
const ordersSentinel = ref<HTMLElement | null>(null)

const avatarUrl = computed(() => resolveMediaUrl(authStore.avatar))
const cityText = computed(() => authStore.userInfo?.city?.trim() || '杭州')
const hasIntroduce = computed(() => Boolean(authStore.userInfo?.introduce?.trim()))
const introduceText = computed(() => {
  // 历史 Bug 修复点：正确显示 userInfo.introduce 的内容
  const introduce = authStore.userInfo?.introduce?.trim()
  return introduce || '还没有填写个人简介，添加一段让更多同好认识你吧～'
})

function normalizeTab(value: unknown): TabName {
  const tab = Array.isArray(value) ? value[0] : value
  return tab === 'orders' ? 'orders' : 'blogs'
}

function statusMeta(order: MyVoucherOrderItem): { label: string; type: TagType } {
  return ORDER_STATUS_META[order.status] ?? { label: `状态 ${order.status}`, type: 'info' }
}

function payTypeText(payType: number): string {
  return PAY_TYPE_TEXT[payType] ?? '其他方式'
}

/** 我的笔记：首屏 / 加载更多（统一重置 current、清空列表、复位 noMore） */
async function loadBlogs(reset = false): Promise<void> {
  if (blogs.loading || blogs.loadingMore) {
    return
  }
  if (reset) {
    blogs.current = 1
    blogs.list = []
    blogs.noMore = false
  }
  if (!reset && blogs.noMore) {
    return
  }

  const isFirstPage = blogs.current === 1 && blogs.list.length === 0
  if (isFirstPage) {
    blogs.loading = true
  } else {
    blogs.loadingMore = true
  }

  try {
    const data = await getMyBlogs(blogs.current)
    if (reset) {
      blogs.list = data
    } else {
      blogs.list.push(...data)
    }
    blogs.noMore = data.length < PAGE_SIZE
    if (!blogs.noMore) {
      blogs.current += 1
    }
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    blogs.loading = false
    blogs.loadingMore = false
  }
}

function loadMoreBlogs(): void {
  if (blogs.noMore || blogs.loading || blogs.loadingMore) {
    return
  }
  void loadBlogs()
}

/** 我的优惠券订单：首屏 / 加载更多 */
async function loadOrders(reset = false): Promise<void> {
  if (orders.loading || orders.loadingMore) {
    return
  }
  if (reset) {
    orders.current = 1
    orders.list = []
    orders.noMore = false
  }
  if (!reset && orders.noMore) {
    return
  }

  const isFirstPage = orders.current === 1 && orders.list.length === 0
  if (isFirstPage) {
    orders.loading = true
  } else {
    orders.loadingMore = true
  }

  try {
    const data = await getMyVoucherOrders(orders.current)
    if (reset) {
      orders.list = data
    } else {
      orders.list.push(...data)
    }
    orders.noMore = data.length < PAGE_SIZE
    if (!orders.noMore) {
      orders.current += 1
    }
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    orders.loading = false
    orders.loadingMore = false
  }
}

function loadMoreOrders(): void {
  if (orders.noMore || orders.loading || orders.loadingMore) {
    return
  }
  void loadOrders()
}

/** 我的笔记点赞：未登录弹登录框，登录后调 API 并刷新单条 */
async function handleBlogLike(item: Blog): Promise<void> {
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  if (likeLoadingId.value !== null) {
    return
  }
  likeLoadingId.value = item.id
  try {
    await likeBlog(item.id)
    const fresh = await getBlogById(item.id)
    Object.assign(item, fresh)
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    likeLoadingId.value = null
  }
}

/** 复制 64 位订单号字符串 */
async function copyOrderId(orderId: string): Promise<void> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(orderId)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = orderId
      textarea.style.position = 'fixed'
      textarea.style.top = '0'
      textarea.style.left = '0'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.focus()
      textarea.select()
      const copied = document.execCommand('copy')
      document.body.removeChild(textarea)
      if (!copied) {
        throw new Error('copy failed')
      }
    }
    ElMessage.success('订单号已复制')
  } catch {
    ElMessage.warning('复制失败，请手动选择复制')
  }
}

async function loadProfile(): Promise<void> {
  profileLoading.value = true
  try {
    await Promise.all([authStore.fetchUserInfo(), authStore.fetchSignCount()])
  } finally {
    profileLoading.value = false
  }
}

async function handleLogout(): Promise<void> {
  if (logoutLoading.value) {
    return
  }
  try {
    await ElMessageBox.confirm('确定要退出当前账号吗？', '退出登录', {
      confirmButtonText: '退出',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch {
    return
  }
  logoutLoading.value = true
  try {
    await authStore.logout()
    await router.push('/')
  } finally {
    logoutLoading.value = false
  }
}

const { stop: stopBlogsObserver } = useIntersectionObserver(
  blogsSentinel,
  (entries) => {
    if (entries[0]?.isIntersecting && activeTab.value === 'blogs') {
      loadMoreBlogs()
    }
  },
  { rootMargin: '240px' },
)

const { stop: stopOrdersObserver } = useIntersectionObserver(
  ordersSentinel,
  (entries) => {
    if (entries[0]?.isIntersecting && activeTab.value === 'orders') {
      loadMoreOrders()
    }
  },
  { rootMargin: '240px' },
)

// 路由 query.tab -> 当前 Tab
watch(
  () => route.query.tab,
  (value) => {
    const next = normalizeTab(value)
    if (next !== activeTab.value) {
      activeTab.value = next
    }
  },
)

// 当前 Tab -> 路由 query.tab（保持 URL 可分享、可刷新）
watch(activeTab, (tab) => {
  if (normalizeTab(route.query.tab) !== tab) {
    void router.replace({ path: '/me', query: { ...route.query, tab } })
  }
  if (tab === 'orders') {
    // 每次进入订单 Tab 都重新拉取，确保秒杀「排队出单中」记录及时出现
    void loadOrders(true)
  } else if (blogs.list.length === 0) {
    void loadBlogs(true)
  }
})

onMounted(() => {
  void loadProfile()
  void loadBlogs(true)
  if (activeTab.value === 'orders') {
    void loadOrders(true)
  }
})

onBeforeUnmount(() => {
  stopBlogsObserver()
  stopOrdersObserver()
})
</script>
