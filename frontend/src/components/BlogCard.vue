<template>
  <article class="lm-card lm-card-hover group flex h-full flex-col overflow-hidden">
    <!-- 封面：4:3，图片与标题都跳转笔记详情 -->
    <RouterLink
      :to="`/blogs/${props.blog.id}`"
      class="relative block aspect-[4/3] w-full overflow-hidden bg-canvas"
      :aria-label="`查看笔记：${titleText}`"
    >
      <img
        v-if="hasCover && !coverError"
        :src="coverUrl"
        :alt="titleText"
        class="h-full w-full object-cover transition-transform duration-300 ease-out group-hover:scale-105"
        loading="lazy"
        @error="coverError = true"
      />
      <div v-else class="flex h-full w-full flex-col items-center justify-center gap-1.5 text-ink-muted">
        <el-icon :size="26"><Picture /></el-icon>
        <span class="text-[11px]">暂无封面</span>
      </div>
      <span
        v-if="imageCount > 1"
        class="absolute right-2 top-2 rounded-full bg-black/45 px-2 py-0.5 text-[11px] leading-4 text-white"
      >
        {{ imageCount }} 图
      </span>
    </RouterLink>

    <div class="flex flex-1 flex-col p-3.5">
      <RouterLink
        :to="`/blogs/${props.blog.id}`"
        class="lm-clamp-2 break-words text-[15px] font-medium leading-snug text-ink transition-colors hover:text-brand"
        :title="titleText"
      >
        {{ titleText }}
      </RouterLink>

      <div class="mt-auto flex items-center gap-2 pt-3">
        <template v-if="props.showAuthor">
          <img
            :src="authorAvatar"
            :alt="authorName"
            class="h-6 w-6 shrink-0 rounded-full border border-line object-cover"
            loading="lazy"
            @error="avatarError = true"
          />
          <span class="lm-ellipsis max-w-[92px] text-xs text-ink-secondary">{{ authorName }}</span>
          <template v-if="relativeTime">
            <span class="text-xs text-ink-muted">·</span>
            <span class="shrink-0 text-xs text-ink-muted">{{ relativeTime }}</span>
          </template>
        </template>

        <!-- 点赞：请求由父级负责，未登录也照常 emit，由父级弹登录框 -->
        <button
          type="button"
          class="ml-auto flex shrink-0 items-center gap-1 rounded-full px-1.5 py-1 text-xs transition-colors hover:bg-brand-light"
          :class="props.blog.isLike ? 'text-brand' : 'text-ink-muted hover:text-brand'"
          :title="props.blog.isLike ? '取消点赞' : '点赞'"
          :aria-pressed="props.blog.isLike ? 'true' : 'false'"
          @click.stop="handleLike"
        >
          <svg
            class="h-4 w-4"
            viewBox="0 0 24 24"
            :fill="props.blog.isLike ? 'currentColor' : 'none'"
            stroke="currentColor"
            stroke-width="1.8"
            aria-hidden="true"
          >
            <path
              stroke-linecap="round"
              stroke-linejoin="round"
              d="M12 20.4c-.3 0-.6-.1-.8-.3C6.6 16.3 3 13.2 3 9.4 3 6.9 4.9 5 7.3 5c1.5 0 2.9.7 3.9 1.9l.8 1 .8-1C13.8 5.7 15.2 5 16.7 5 19.1 5 21 6.9 21 9.4c0 3.8-3.6 6.9-8.2 10.7-.2.2-.5.3-.8.3Z"
            />
          </svg>
          <span>{{ likeCount }}</span>
        </button>
      </div>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Picture } from '@element-plus/icons-vue'

import type { Blog } from '@/types/api'
import { defaultAvatarUrl, firstImage, resolveMediaUrl, splitImages } from '@/utils/media'
import { formatCount } from '@/utils/price'
import { formatRelativeTime } from '@/utils/time'

const props = withDefaults(defineProps<{ blog: Blog; showAuthor?: boolean }>(), {
  showAuthor: true,
})

const emit = defineEmits<{ like: [blog: Blog] }>()

/** 封面 / 头像加载失败兜底状态 */
const coverError = ref(false)
const avatarError = ref(false)

const blogImages = computed(() => splitImages(props.blog.images))
const hasCover = computed(() => blogImages.value.length > 0)
const imageCount = computed(() => blogImages.value.length)
const coverUrl = computed(() => firstImage(props.blog.images))

const titleText = computed(() => props.blog.title?.trim() || '未命名探店笔记')
const authorName = computed(() => props.blog.name?.trim() || '匿名用户')
const authorAvatar = computed(() =>
  avatarError.value ? defaultAvatarUrl() : resolveMediaUrl(props.blog.icon),
)
const relativeTime = computed(() => formatRelativeTime(props.blog.createTime))
const likeCount = computed(() => formatCount(props.blog.liked))

/** 列表复用 DOM 时切换笔记，重置图片失败状态，避免残留占位 */
watch(
  () => [props.blog.id, props.blog.images, props.blog.icon],
  () => {
    coverError.value = false
    avatarError.value = false
  },
)

function handleLike(): void {
  emit('like', props.blog)
}
</script>
