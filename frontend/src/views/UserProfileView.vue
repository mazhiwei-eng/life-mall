<template>
  <div class="lm-page space-y-5">
    <!-- 顶部返回 -->
    <div class="flex items-center justify-between">
      <el-button text class="!px-1" @click="goBack">
        <el-icon class="mr-0.5"><ArrowLeft /></el-icon>
        返回
      </el-button>
      <span class="text-xs text-ink-muted">用户主页</span>
    </div>

    <!-- 资料加载骨架 -->
    <div v-if="loading" class="lm-card overflow-hidden">
      <div class="h-24 animate-pulse bg-canvas" />
      <div class="p-6">
        <el-skeleton animated :rows="3" />
      </div>
    </div>

    <!-- 用户不存在 -->
    <div v-else-if="notFound" class="lm-card flex flex-col items-center justify-center gap-4 py-20">
      <el-empty description="用户不存在或已注销" :image-size="120" />
      <el-button type="primary" round @click="router.push('/')">回到首页</el-button>
    </div>

    <template v-else>
      <!-- 用户 Banner -->
      <section class="lm-card overflow-hidden">
        <div class="h-24 bg-gradient-to-r from-brand-light via-[#FFE8DD] to-white" />
        <div class="flex flex-col gap-4 px-5 pb-5 sm:flex-row sm:items-end sm:justify-between sm:px-6">
          <div class="-mt-10 flex min-w-0 items-end gap-4">
            <el-avatar :size="84" :src="avatarUrl" class="shrink-0 border-4 border-white bg-canvas shadow-card" />
            <div class="min-w-0 pb-1">
              <h1 class="truncate text-xl font-bold text-ink">{{ user?.nickName || '匿名用户' }}</h1>
              <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-ink-muted">
                <span class="flex items-center gap-1">
                  <el-icon :size="13"><Location /></el-icon>
                  {{ cityText }}
                </span>
                <span>粉丝 {{ formatCount(userInfo?.fans) }}</span>
                <span>关注 {{ formatCount(userInfo?.followee) }}</span>
              </div>
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-2.5 sm:pb-1">
            <el-button v-if="isSelf" type="primary" round @click="router.push('/me')">编辑个人中心</el-button>
            <el-button
              v-else
              type="primary"
              round
              :plain="following"
              :loading="followLoading"
              @click="handleFollow"
            >
              <el-icon class="mr-1">
                <Check v-if="following" />
                <Plus v-else />
              </el-icon>
              {{ following ? '已关注' : '关注' }}
            </el-button>
          </div>
        </div>

        <div class="mx-5 mb-5 rounded-card bg-canvas px-4 py-3 sm:mx-6 sm:mb-6">
          <p
            class="whitespace-pre-wrap break-words text-sm leading-6"
            :class="hasIntroduce ? 'text-ink-secondary' : 'text-ink-muted'"
          >
            {{ introduceText }}
          </p>
        </div>
      </section>

      <!-- Tabs：TA 的笔记 / 共同关注 -->
      <section class="lm-card px-4 py-4 sm:px-6 sm:py-5">
        <el-tabs v-model="activeTab">
          <!-- TA 的笔记 -->
          <el-tab-pane label="TA 的笔记" name="blogs">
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

              <el-empty v-else-if="blogs.list.length === 0" description="TA 还没有发布过探店笔记" />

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
                  <el-button v-if="!blogs.noMore" text :loading="blogs.loadingMore" @click="loadMoreBlogs">
                    加载更多
                  </el-button>
                  <span v-else class="text-xs text-ink-muted">已加载全部笔记</span>
                </div>
              </template>
            </div>
          </el-tab-pane>

          <!-- 共同关注 -->
          <el-tab-pane label="共同关注" name="common">
            <div class="pt-1">
              <!-- 未登录引导 -->
              <div v-if="!authStore.isLogin" class="flex flex-col items-center justify-center gap-4 py-16">
                <el-empty description="登录后即可查看你们的共同关注" :image-size="110" />
                <el-button type="primary" round @click="authStore.openLoginModal(route.fullPath)">
                  一键体验登录
                </el-button>
              </div>

              <div v-else-if="commonLoading" class="space-y-3">
                <div v-for="n in 3" :key="`common-skeleton-${n}`" class="rounded-card border border-line bg-canvas p-4">
                  <el-skeleton animated :rows="1" />
                </div>
              </div>

              <el-empty v-else-if="commonFollows.length === 0" description="你们还没有共同关注的人" />

              <div v-else class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                <RouterLink
                  v-for="person in commonFollows"
                  :key="person.id"
                  :to="`/users/${person.id}`"
                  class="flex items-center gap-3 rounded-card border border-line bg-canvas px-4 py-3 transition-all hover:border-brand/40 hover:bg-white hover:shadow-card"
                >
                  <el-avatar :size="40" :src="resolveMediaUrl(person.icon)" class="shrink-0 border border-line bg-canvas" />
                  <span class="min-w-0 flex-1 truncate text-sm font-medium text-ink">
                    {{ person.nickName || '匿名用户' }}
                  </span>
                  <el-icon class="shrink-0 text-ink-muted"><ArrowRight /></el-icon>
                </RouterLink>
              </div>
            </div>
          </el-tab-pane>
        </el-tabs>
      </section>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useIntersectionObserver } from '@vueuse/core'
import { ElMessage } from 'element-plus'
import { ArrowLeft, ArrowRight, Check, Location, Plus } from '@element-plus/icons-vue'

import BlogCard from '@/components/BlogCard.vue'
import { getBlogById, getBlogsByUser, likeBlog } from '@/api/blog'
import { follow, getCommonFollows, isFollowing } from '@/api/follow'
import { getUserById, getUserInfoById } from '@/api/user'
import { useAuthStore } from '@/stores/auth'
import type { Blog, SimpleUser, UserInfo } from '@/types/api'
import { formatCount } from '@/utils/price'
import { resolveMediaUrl } from '@/utils/media'

type TabName = 'blogs' | 'common'

interface PagedState<T> {
  list: T[]
  current: number
  loading: boolean
  loadingMore: boolean
  noMore: boolean
}

const PAGE_SIZE = 10
const DEFAULT_INTRODUCE = '这个人很懒，什么都没有留下～'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const loading = ref(true)
const notFound = ref(false)
const user = ref<SimpleUser | null>(null)
const userInfo = ref<UserInfo | null>(null)
const following = ref(false)
const followLoading = ref(false)
const likeLoadingId = ref<number | null>(null)
const activeTab = ref<TabName>('blogs')

const blogs = reactive<PagedState<Blog>>({
  list: [],
  current: 1,
  loading: false,
  loadingMore: false,
  noMore: false,
})

const commonFollows = ref<SimpleUser[]>([])
const commonLoading = ref(false)
const commonLoaded = ref(false)

const blogsSentinel = ref<HTMLElement | null>(null)

/** 路由中的目标用户 ID（非法时为 NaN） */
const targetId = computed<number>(() => {
  const raw = route.params.id
  const value = Array.isArray(raw) ? raw[0] : raw
  const id = Number(value)
  return Number.isFinite(id) && id > 0 ? id : Number.NaN
})

const isSelf = computed(
  () => authStore.userId !== null && !Number.isNaN(targetId.value) && authStore.userId === targetId.value,
)
const avatarUrl = computed(() => resolveMediaUrl(user.value?.icon))
const cityText = computed(() => userInfo.value?.city?.trim() || '杭州')
const hasIntroduce = computed(() => Boolean(userInfo.value?.introduce?.trim()))
const introduceText = computed(() => userInfo.value?.introduce?.trim() || DEFAULT_INTRODUCE)

/** 竞态守卫：切换用户 / 列表分页时自增，异步返回后校验，避免旧数据覆盖 */
let userSeq = 0
let blogsSeq = 0

/** 关注状态初始化 */
async function loadFollowState(id: number, seq: number): Promise<void> {
  if (!authStore.isLogin || authStore.userId === id) {
    if (seq === userSeq) {
      following.value = false
    }
    return
  }
  try {
    const result = await isFollowing(id)
    if (seq === userSeq) {
      following.value = result
    }
  } catch {
    if (seq === userSeq) {
      following.value = false
    }
  }
}

/** 共同关注列表 */
async function loadCommonFollows(seq: number): Promise<void> {
  const id = targetId.value
  if (!authStore.isLogin || Number.isNaN(id)) {
    if (seq === userSeq) {
      commonFollows.value = []
      commonLoaded.value = true
    }
    return
  }
  commonLoading.value = true
  try {
    const list = await getCommonFollows(id)
    if (seq === userSeq) {
      commonFollows.value = list
    }
  } catch {
    if (seq === userSeq) {
      commonFollows.value = []
    }
  } finally {
    if (seq === userSeq) {
      commonLoading.value = false
      commonLoaded.value = true
    }
  }
}

/** TA 的笔记分页：重置时先清空 current / list / noMore */
async function loadBlogs(reset = false): Promise<void> {
  const id = targetId.value
  if (Number.isNaN(id)) {
    return
  }
  if (reset) {
    blogs.current = 1
    blogs.list = []
    blogs.noMore = false
  } else if (blogs.noMore || blogs.loading || blogs.loadingMore) {
    return
  }

  const isFirstPage = blogs.current === 1 && blogs.list.length === 0
  if (isFirstPage) {
    blogs.loading = true
  } else {
    blogs.loadingMore = true
  }

  const seq = ++blogsSeq
  try {
    const data = await getBlogsByUser({ id, current: blogs.current })
    if (seq !== blogsSeq) {
      return
    }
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
    if (seq === blogsSeq) {
      blogs.loading = false
      blogs.loadingMore = false
    }
  }
}

function loadMoreBlogs(): void {
  if (blogs.noMore || blogs.loading || blogs.loadingMore) {
    return
  }
  void loadBlogs()
}

/** 点赞：未登录弹登录框，已登录调 API 后刷新单条 */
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

/** 关注 / 取消关注 */
async function handleFollow(): Promise<void> {
  const id = targetId.value
  if (Number.isNaN(id) || isSelf.value) {
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  if (followLoading.value) {
    return
  }
  const seq = userSeq
  followLoading.value = true
  try {
    const next = !following.value
    await follow(id, next)
    if (seq !== userSeq) {
      return
    }
    following.value = next
    if (userInfo.value) {
      const fans = Number(userInfo.value.fans || 0)
      userInfo.value.fans = Math.max(0, fans + (next ? 1 : -1))
    }
    ElMessage.success(next ? '已关注 TA' : '已取消关注')
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    followLoading.value = false
  }
}

async function loadUser(): Promise<void> {
  const id = targetId.value
  const seq = ++userSeq
  loading.value = true
  notFound.value = false
  user.value = null
  userInfo.value = null
  following.value = false
  commonFollows.value = []
  commonLoaded.value = false
  blogs.list = []
  blogs.current = 1
  blogs.noMore = false

  // 本人主页直接跳个人中心
  if (authStore.userId !== null && authStore.userId === id) {
    await router.replace('/me')
    return
  }
  if (Number.isNaN(id)) {
    loading.value = false
    notFound.value = true
    return
  }

  try {
    const [basicResult, infoResult] = await Promise.allSettled([getUserById(id), getUserInfoById(id)])
    if (seq !== userSeq) {
      return
    }
    const basic = basicResult.status === 'fulfilled' ? basicResult.value : null
    const info = infoResult.status === 'fulfilled' ? infoResult.value : null
    if (!basic) {
      notFound.value = true
      loading.value = false
      return
    }
    user.value = basic
    userInfo.value = info
    loading.value = false
    void loadBlogs(true)
    if (authStore.isLogin) {
      void loadFollowState(id, seq)
      void loadCommonFollows(seq)
    }
  } catch {
    if (seq === userSeq) {
      notFound.value = true
      loading.value = false
    }
  }
}

function goBack(): void {
  const historyState = window.history.state as { back?: string | null } | null
  if (historyState?.back) {
    router.back()
    return
  }
  void router.push('/')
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

// 路由参数变化时重新加载（从共同关注列表点击跳转时组件会复用）
watch(
  () => route.params.id,
  () => {
    void loadUser()
  },
  { immediate: true },
)

// 登录态变化后补拉关注数据；本人 ID 时跳个人中心
watch(
  () => authStore.isLogin,
  (isLogin, wasLogin) => {
    if (!isLogin || wasLogin) {
      return
    }
    const id = targetId.value
    if (Number.isNaN(id)) {
      return
    }
    if (authStore.userId !== null && authStore.userId === id) {
      void router.replace('/me')
      return
    }
    const seq = userSeq
    void loadFollowState(id, seq)
    void loadCommonFollows(seq)
  },
)

watch(
  () => authStore.userId,
  (userId) => {
    if (userId !== null && !Number.isNaN(targetId.value) && userId === targetId.value) {
      void router.replace('/me')
    }
  },
)

// 切到「共同关注」时懒加载
watch(activeTab, (tab) => {
  if (tab === 'common' && !commonLoaded.value && authStore.isLogin) {
    void loadCommonFollows(userSeq)
  }
})

onBeforeUnmount(() => {
  stopBlogsObserver()
})
</script>
