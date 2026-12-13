<template>
  <div class="mx-auto w-full max-w-[1100px] px-4 sm:px-6">
    <!-- 顶部返回栏 -->
    <div class="mb-3 flex items-center justify-between gap-3">
      <el-button text class="!px-1" @click="goBack">
        <el-icon class="mr-0.5"><ArrowLeft /></el-icon>
        返回
      </el-button>
      <span class="flex items-center gap-1 text-xs text-ink-muted">
        <el-icon :size="13"><Location /></el-icon>
        探店笔记详情
      </span>
    </div>

    <!-- 骨架屏 -->
    <div
      v-if="loading"
      class="lm-card overflow-hidden lg:grid lg:h-[calc(100vh_-_112px)] lg:grid-cols-[60%_40%]"
    >
      <div class="flex h-[300px] items-center justify-center bg-canvas sm:h-[420px] lg:h-auto">
        <el-icon class="is-loading text-ink-muted" :size="30"><Loading /></el-icon>
      </div>
      <div class="space-y-4 border-t border-line p-6 lg:border-l lg:border-t-0">
        <el-skeleton animated :rows="8" />
      </div>
    </div>

    <!-- 加载失败 / 笔记不存在 -->
    <div v-else-if="loadError" class="lm-card flex flex-col items-center justify-center gap-4 py-16">
      <el-empty description="笔记不存在或已被删除" :image-size="120" />
      <div class="flex items-center gap-3">
        <el-button round @click="goBack">返回上一页</el-button>
        <el-button type="primary" round @click="router.push('/')">回到首页</el-button>
      </div>
    </div>

    <!-- 详情主体：PC 左 60% 画廊 + 右 40% 信息栏 -->
    <div
      v-else-if="blog"
      class="lm-card overflow-hidden lg:grid lg:h-[calc(100vh_-_112px)] lg:grid-cols-[60%_40%]"
    >
      <!-- 左侧桌面画廊 -->
      <section class="relative flex h-[300px] flex-col bg-[#14161a] sm:h-[440px] lg:h-auto">
        <div class="relative min-h-0 flex-1">
          <el-carousel
            v-if="imageList.length > 0"
            ref="carouselRef"
            :autoplay="false"
            :arrow="imageList.length > 1 ? 'hover' : 'never'"
            indicator-position="none"
            height="100%"
            class="h-full"
            @change="handleCarouselChange"
          >
            <el-carousel-item v-for="(image, index) in imageList" :key="`${index}-${image}`">
              <el-image
                :src="image"
                :preview-src-list="imageList"
                :initial-index="index"
                fit="cover"
                preview-teleported
                hide-on-click-modal
                class="h-full w-full cursor-zoom-in"
                :alt="`笔记图片 ${index + 1}`"
                @show="previewOpen = true"
                @close="previewOpen = false"
              />
            </el-carousel-item>
          </el-carousel>
          <div v-else class="flex h-full min-h-[240px] flex-col items-center justify-center gap-2 text-white/50">
            <el-icon :size="42"><Picture /></el-icon>
            <span class="text-sm">作者没有上传图片</span>
          </div>

          <span
            v-if="imageList.length > 1"
            class="absolute left-3 top-3 rounded-full bg-black/50 px-2.5 py-1 text-xs text-white/90"
          >
            {{ activeIndex + 1 }} / {{ imageList.length }}
          </span>
          <span
            v-if="imageList.length > 0"
            class="pointer-events-none absolute bottom-3 right-3 rounded-full bg-black/45 px-2.5 py-1 text-[11px] text-white/80"
          >
            点击图片查看大图
          </span>
        </div>

        <!-- 缩略图条 -->
        <div v-if="imageList.length > 1" class="flex shrink-0 items-center gap-2 overflow-x-auto bg-black/30 p-3">
          <button
            v-for="(image, index) in imageList"
            :key="`thumb-${index}-${image}`"
            type="button"
            class="h-14 w-14 shrink-0 overflow-hidden rounded-lg border-2 transition-all"
            :class="index === activeIndex ? 'border-brand opacity-100' : 'border-transparent opacity-60 hover:opacity-100'"
            :aria-label="`查看第 ${index + 1} 张图片`"
            @click="switchSlide(index)"
          >
            <img :src="image" alt="" class="h-full w-full object-cover" />
          </button>
          <span class="ml-auto hidden shrink-0 self-center pr-1 text-[11px] text-white/45 md:inline">
            ← → 切换图片
          </span>
        </div>
      </section>

      <!-- 右侧信息栏 -->
      <section class="flex min-h-0 flex-col border-t border-line lg:border-l lg:border-t-0">
        <!-- 作者栏 -->
        <header class="flex shrink-0 items-center gap-3 border-b border-line px-5 py-4">
          <button
            type="button"
            class="shrink-0 rounded-full transition-opacity hover:opacity-90"
            :aria-label="`查看 ${blog.name || '作者'} 的主页`"
            @click="goAuthorProfile"
          >
            <el-avatar :size="42" :src="authorAvatar" class="border border-line bg-canvas" />
          </button>
          <div class="min-w-0 flex-1">
            <button
              type="button"
              class="block max-w-full truncate text-left text-[15px] font-semibold text-ink transition-colors hover:text-brand"
              @click="goAuthorProfile"
            >
              {{ blog.name || '匿名用户' }}
            </button>
            <p class="mt-0.5 text-xs text-ink-muted">{{ formatRelativeTime(blog.createTime) || '刚刚发布' }}</p>
          </div>
          <el-button
            v-if="!isSelf"
            size="small"
            round
            class="shrink-0"
            :type="following ? 'default' : 'primary'"
            :plain="following"
            :loading="followLoading"
            @click="handleFollow"
          >
            {{ following ? '已关注' : '关注' }}
          </el-button>
        </header>

        <!-- 正文 + 商户 + 点赞头像：PC 内部滚动 -->
        <div class="min-h-0 flex-1 space-y-5 overflow-y-auto px-5 py-5">
          <h1 class="break-words text-xl font-bold leading-8 text-ink">{{ blog.title }}</h1>

          <!-- 安全正文：纯文本插值 + pre-wrap，严禁 v-html -->
          <p
            v-if="displayContent"
            class="whitespace-pre-wrap break-words text-[15px] leading-7 text-ink-secondary"
          >
            {{ displayContent }}
          </p>
          <p v-else class="text-sm text-ink-muted">作者很懒，还没有填写正文内容～</p>

          <!-- 关联商户 -->
          <div>
            <h2 class="mb-2 text-sm font-semibold text-ink">关联商户</h2>
            <RouterLink
              v-if="shop"
              :to="`/shops/${shop.id}`"
              class="block rounded-card border border-line bg-canvas p-3 transition-all hover:border-brand/40 hover:shadow-card"
            >
              <div class="flex items-center gap-3">
                <img
                  :src="shopCover"
                  :alt="shop.name"
                  class="h-16 w-20 shrink-0 rounded-lg border border-line bg-white object-cover"
                />
                <div class="min-w-0 flex-1">
                  <p class="truncate text-sm font-medium text-ink">{{ shop.name }}</p>
                  <div class="mt-1 flex items-center gap-2">
                    <el-rate
                      :model-value="shop.score / 10"
                      disabled
                      allow-half
                      :show-score="false"
                      size="small"
                    />
                    <span class="text-xs font-medium text-brand">{{ formatScore(shop.score) }}</span>
                  </div>
                  <p class="mt-0.5 truncate text-xs text-ink-muted">{{ shop.area || shop.address }}</p>
                </div>
                <el-icon class="shrink-0 text-ink-muted"><ArrowRight /></el-icon>
              </div>
            </RouterLink>
            <div v-else-if="shopLoading" class="rounded-card border border-line bg-canvas p-3">
              <el-skeleton animated :rows="2" />
            </div>
            <p
              v-else
              class="rounded-card border border-dashed border-line bg-canvas px-3 py-4 text-center text-xs text-ink-muted"
            >
              关联商户信息暂时无法查看
            </p>
          </div>

          <!-- 点赞头像 Top5 -->
          <div class="flex items-center gap-2.5">
            <div v-if="likes.length > 0" class="flex -space-x-2">
              <el-avatar
                v-for="(liker, index) in likes"
                :key="`${liker.id}-${index}`"
                :size="28"
                :src="resolveMediaUrl(liker.icon)"
                class="border-2 border-white bg-canvas"
              />
            </div>
            <span class="text-xs text-ink-muted">
              {{ (blog.liked ?? 0) > 0 ? `${blog.liked} 人点赞` : '还没有人点赞，来抢沙发吧' }}
            </span>
          </div>
        </div>

        <!-- 底部固定操作栏 -->
        <footer class="shrink-0 border-t border-line bg-white px-3 py-2">
          <div class="flex items-center gap-1">
            <button
              type="button"
              class="flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-sm transition-colors hover:bg-canvas disabled:cursor-not-allowed disabled:opacity-60"
              :class="blog.isLike ? 'text-brand' : 'text-ink-secondary hover:text-brand'"
              :disabled="likeLoading"
              @click="handleLike"
            >
              <el-icon :size="19"><Pointer /></el-icon>
              <span>{{ blog.liked || 0 }} 点赞</span>
            </button>
            <span class="h-4 w-px bg-line" />
            <button
              type="button"
              class="flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-sm transition-colors hover:bg-canvas disabled:cursor-not-allowed disabled:opacity-60"
              :class="blog.isCollect ? 'text-brand' : 'text-ink-secondary hover:text-brand'"
              :disabled="collectLoading"
              @click="handleCollect"
            >
              <el-icon :size="19">
                <StarFilled v-if="blog.isCollect" />
                <Star v-else />
              </el-icon>
              <span>{{ blog.collected || 0 }} 收藏</span>
            </button>
            <span class="h-4 w-px bg-line" />
            <button
              type="button"
              class="flex flex-1 cursor-pointer items-center justify-center gap-1.5 rounded-lg py-2 text-sm text-ink-secondary transition-colors hover:bg-canvas hover:text-brand"
              @click="copyLink"
            >
              <el-icon :size="18"><Link /></el-icon>
              <span>复制链接</span>
            </button>
          </div>
        </footer>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import type { CarouselInstance } from 'element-plus'
import { ArrowLeft, ArrowRight, Link, Loading, Location, Picture, Pointer, Star, StarFilled } from '@element-plus/icons-vue'

import { collectBlog, getBlogById, getBlogLikes, likeBlog } from '@/api/blog'
import { follow, isFollowing } from '@/api/follow'
import { getShopById } from '@/api/shop'
import { useAuthStore } from '@/stores/auth'
import type { Blog, Shop, SimpleUser } from '@/types/api'
import { defaultAvatarUrl, firstImage, resolveMediaUrl, splitImages } from '@/utils/media'
import { formatRelativeTime } from '@/utils/time'
import { formatScore } from '@/utils/price'
import { formatBlogContent } from '@/utils/sanitize'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const loading = ref(true)
const loadError = ref(false)
const blog = ref<Blog | null>(null)
const shop = ref<Shop | null>(null)
const shopLoading = ref(false)
const likes = ref<SimpleUser[]>([])
const following = ref(false)
const followLoading = ref(false)
const likeLoading = ref(false)
const collectLoading = ref(false)
const activeIndex = ref(0)
const previewOpen = ref(false)
const carouselRef = ref<CarouselInstance | null>(null)

const imageList = computed<string[]>(() => splitImages(blog.value?.images))
const displayContent = computed(() => formatBlogContent(blog.value?.content))
const authorAvatar = computed(() => resolveMediaUrl(blog.value?.icon))
const shopCover = computed(() => (shop.value ? firstImage(shop.value.images, defaultAvatarUrl()) : defaultAvatarUrl()))
const isSelf = computed(
  () => Boolean(blog.value) && authStore.userId !== null && blog.value?.userId === authStore.userId,
)

/** 当前路由中的笔记 ID（非法时返回 NaN） */
function parseBlogId(): number {
  const raw = route.params.id
  const value = Array.isArray(raw) ? raw[0] : raw
  const id = Number(value)
  return Number.isFinite(id) && id > 0 ? id : Number.NaN
}

/** 竞态守卫：每次切换笔记都会自增，异步返回时校验，避免旧请求覆盖新数据 */
let loadSeq = 0

/** 静默刷新单条笔记（点赞/收藏/登录后） */
async function refreshBlogQuietly(): Promise<void> {
  const current = blog.value
  if (!current) {
    return
  }
  const seq = loadSeq
  try {
    const fresh = await getBlogById(current.id)
    if (seq === loadSeq) {
      blog.value = fresh
    }
  } catch {
    // 拦截器已统一提示，这里保持旧数据
  }
}

async function loadShop(shopId: number, seq: number): Promise<void> {
  shopLoading.value = true
  try {
    const data = await getShopById(shopId)
    if (seq === loadSeq) {
      shop.value = data
    }
  } catch {
    if (seq === loadSeq) {
      shop.value = null
    }
  } finally {
    if (seq === loadSeq) {
      shopLoading.value = false
    }
  }
}

async function loadLikes(blogId: number, seq: number): Promise<void> {
  try {
    const list = await getBlogLikes(blogId)
    if (seq === loadSeq) {
      likes.value = list.slice(0, 5)
    }
  } catch {
    if (seq === loadSeq) {
      likes.value = []
    }
  }
}

async function loadFollowState(userId: number, seq: number): Promise<void> {
  if (!authStore.isLogin || authStore.userId === userId) {
    following.value = false
    return
  }
  try {
    const result = await isFollowing(userId)
    if (seq === loadSeq) {
      following.value = result
    }
  } catch {
    if (seq === loadSeq) {
      following.value = false
    }
  }
}

async function loadBlog(): Promise<void> {
  const blogId = parseBlogId()
  const seq = ++loadSeq
  loading.value = true
  loadError.value = false
  blog.value = null
  shop.value = null
  likes.value = []
  following.value = false
  shopLoading.value = false
  activeIndex.value = 0
  previewOpen.value = false

  if (Number.isNaN(blogId)) {
    loading.value = false
    loadError.value = true
    return
  }

  try {
    const data = await getBlogById(blogId)
    if (seq !== loadSeq) {
      return
    }
    blog.value = data
    loading.value = false
    void loadShop(data.shopId, seq)
    void loadLikes(data.id, seq)
    void loadFollowState(data.userId, seq)
  } catch {
    if (seq === loadSeq) {
      loadError.value = true
      loading.value = false
    }
  }
}

function handleCarouselChange(current: number): void {
  activeIndex.value = current
}

/** 切换画廊图片（支持循环） */
function switchSlide(target: number): void {
  const total = imageList.value.length
  if (total === 0) {
    return
  }
  const next = ((target % total) + total) % total
  activeIndex.value = next
  carouselRef.value?.setActiveItem(next)
}

/** 全局键盘左右切图：输入框内或大图预览时忽略 */
function handleKeydown(event: KeyboardEvent): void {
  if (previewOpen.value) {
    return
  }
  if (imageList.value.length < 2) {
    return
  }
  const target = event.target as HTMLElement | null
  if (
    target &&
    (target.tagName === 'INPUT' ||
      target.tagName === 'TEXTAREA' ||
      target.tagName === 'SELECT' ||
      target.isContentEditable)
  ) {
    return
  }
  if (event.key === 'ArrowLeft') {
    event.preventDefault()
    switchSlide(activeIndex.value - 1)
  } else if (event.key === 'ArrowRight') {
    event.preventDefault()
    switchSlide(activeIndex.value + 1)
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

function goAuthorProfile(): void {
  const current = blog.value
  if (!current) {
    return
  }
  if (authStore.userId !== null && current.userId === authStore.userId) {
    void router.push('/me')
    return
  }
  void router.push(`/users/${current.userId}`)
}

async function handleFollow(): Promise<void> {
  const current = blog.value
  if (!current || isSelf.value) {
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  if (followLoading.value) {
    return
  }
  const seq = loadSeq
  followLoading.value = true
  try {
    const next = !following.value
    await follow(current.userId, next)
    if (seq !== loadSeq) {
      return
    }
    following.value = next
    ElMessage.success(next ? '已关注 TA' : '已取消关注')
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    followLoading.value = false
  }
}

async function handleLike(): Promise<void> {
  const current = blog.value
  if (!current) {
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  if (likeLoading.value) {
    return
  }
  const seq = loadSeq
  likeLoading.value = true
  try {
    await likeBlog(current.id)
    const fresh = await getBlogById(current.id)
    if (seq !== loadSeq) {
      return
    }
    blog.value = fresh
    await loadLikes(fresh.id, seq)
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    likeLoading.value = false
  }
}

async function handleCollect(): Promise<void> {
  const current = blog.value
  if (!current) {
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  if (collectLoading.value) {
    return
  }
  collectLoading.value = true
  try {
    await collectBlog(current.id)
    await refreshBlogQuietly()
  } catch {
    // 错误提示已由 axios 拦截器统一处理
  } finally {
    collectLoading.value = false
  }
}

/** 复制当前笔记链接：优先 Clipboard API，降级 execCommand */
async function copyLink(): Promise<void> {
  const current = blog.value
  if (!current) {
    return
  }
  const url = `${window.location.origin}/blogs/${current.id}`
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(url)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = url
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
    ElMessage.success('链接已复制，快去分享吧～')
  } catch {
    ElMessage.warning('复制失败，请手动复制地址栏链接')
  }
}

watch(
  () => route.params.id,
  () => {
    void loadBlog()
  },
  { immediate: true },
)

// 登录成功后刷新点赞/收藏/关注状态
watch(
  () => authStore.isLogin,
  (isLogin, wasLogin) => {
    if (isLogin && !wasLogin) {
      void refreshBlogQuietly()
      const current = blog.value
      if (current) {
        const seq = loadSeq
        void loadFollowState(current.userId, seq)
        void loadLikes(current.id, seq)
      }
    }
  },
)

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>
