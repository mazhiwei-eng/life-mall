<template>
  <div class="lm-page">
    <div class="mx-auto max-w-[760px]">
      <!-- 顶部操作栏 -->
      <div class="mb-4 flex items-center justify-between gap-3">
        <el-button text class="!px-1" @click="handleCancel">
          <el-icon class="mr-0.5"><ArrowLeft /></el-icon>
          取消
        </el-button>
        <h1 class="text-lg font-semibold text-ink">发布探店笔记</h1>
        <el-button type="primary" round :loading="submitting" @click="handleSubmit">发布</el-button>
      </div>

      <div class="lm-card space-y-7 p-5 sm:p-6">
        <!-- 图片上传 -->
        <section>
          <div class="mb-3 flex items-center justify-between gap-2">
            <h2 class="text-sm font-semibold text-ink">
              探店图片
              <span class="text-brand">*</span>
            </h2>
            <span class="text-xs text-ink-muted">最多 {{ MAX_IMAGES }} 张 · 单张 ≤ 5MB</span>
          </div>

          <div class="grid grid-cols-3 gap-3 sm:grid-cols-4">
            <div
              v-for="(url, index) in images"
              :key="`${index}-${url}`"
              class="group relative aspect-square overflow-hidden rounded-xl border border-line bg-canvas"
            >
              <img
                :src="resolveMediaUrl(url)"
                :alt="`已上传图片 ${index + 1}`"
                class="h-full w-full object-cover"
              />
              <span
                v-if="index === 0"
                class="absolute left-1.5 top-1.5 rounded bg-brand/90 px-1.5 py-0.5 text-[10px] font-medium text-white"
              >
                封面
              </span>
              <button
                type="button"
                class="absolute right-1.5 top-1.5 flex h-6 w-6 cursor-pointer items-center justify-center rounded-full bg-black/55 text-white transition-colors hover:bg-black/75 disabled:cursor-wait"
                :disabled="Boolean(deletingUrl)"
                aria-label="删除图片"
                @click="handleRemoveImage(index)"
              >
                <el-icon :size="13" :class="deletingUrl === url ? 'is-loading' : ''">
                  <Loading v-if="deletingUrl === url" />
                  <Close v-else />
                </el-icon>
              </button>
            </div>

            <div
              v-for="n in uploadingCount"
              :key="`uploading-${n}`"
              class="flex aspect-square flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-brand/40 bg-brand-light text-brand"
            >
              <el-icon class="is-loading" :size="20"><Loading /></el-icon>
              <span class="text-[11px]">上传中…</span>
            </div>

            <el-upload
              v-if="canAddImage"
              ref="uploadRef"
              class="w-full"
              action="#"
              accept="image/*"
              :multiple="true"
              :auto-upload="false"
              :show-file-list="false"
              :on-change="handleFileChange"
            >
              <button
                type="button"
                class="flex aspect-square w-full cursor-pointer flex-col items-center justify-center gap-1.5 rounded-xl border border-dashed border-line bg-canvas text-ink-muted transition-colors hover:border-brand hover:bg-brand-light hover:text-brand"
              >
                <el-icon :size="22"><Plus /></el-icon>
                <span class="text-xs">添加图片</span>
                <span class="text-[10px]">{{ images.length }}/{{ MAX_IMAGES }}</span>
              </button>
            </el-upload>
          </div>

          <p class="mt-2 text-xs text-ink-muted">支持 jpg / png / gif / webp 格式，选择后自动上传至 OSS</p>
        </section>

        <!-- 标题 -->
        <section>
          <h2 class="mb-2 text-sm font-semibold text-ink">
            笔记标题
            <span class="text-brand">*</span>
          </h2>
          <el-input
            v-model="form.title"
            maxlength="50"
            show-word-limit
            size="large"
            placeholder="填写标题更容易上首页哦～"
          />
        </section>

        <!-- 正文 -->
        <section>
          <h2 class="mb-2 text-sm font-semibold text-ink">
            笔记正文
            <span class="text-brand">*</span>
          </h2>
          <el-input
            v-model="form.content"
            type="textarea"
            :rows="10"
            maxlength="2000"
            show-word-limit
            resize="vertical"
            placeholder="最近打卡了什么地方，有什么新奇体验呢？"
          />
        </section>

        <!-- 关联商户 -->
        <section>
          <div class="mb-2 flex items-center justify-between gap-2">
            <h2 class="text-sm font-semibold text-ink">
              关联商户
              <span class="text-brand">*</span>
            </h2>
            <span class="text-xs text-ink-muted">从商户详情页进入会自动带入</span>
          </div>
          <el-select
            v-model="shopId"
            filterable
            remote
            clearable
            class="w-full"
            size="large"
            :loading="shopSearching"
            :remote-method="remoteSearchShops"
            placeholder="输入商户名称搜索，如：瑞幸咖啡"
            @visible-change="handleShopDropdown"
            @clear="shopId = null"
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
            <el-option v-for="option in shopOptions" :key="option.id" :label="option.name" :value="option.id">
              <div class="flex items-center justify-between gap-4">
                <span class="truncate text-sm text-ink">{{ option.name }}</span>
                <span class="shrink-0 text-xs text-ink-muted">{{ option.address }}</span>
              </div>
            </el-option>
          </el-select>
        </section>
      </div>

      <p class="mt-4 pb-2 text-center text-xs text-ink-muted">
        发布后将展示在首页与商户详情页，请勿发布违规内容
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useDebounceFn } from '@vueuse/core'
import { ElMessage } from 'element-plus'
import type { UploadFile, UploadInstance } from 'element-plus'
import { ArrowLeft, Close, Loading, Plus, Search } from '@element-plus/icons-vue'

import { saveBlog } from '@/api/blog'
import { getShopById, searchShops } from '@/api/shop'
import { deleteBlogImage, uploadBlogImage } from '@/api/upload'
import { useAuthStore } from '@/stores/auth'
import type { Shop } from '@/types/api'
import { resolveMediaUrl } from '@/utils/media'

interface ShopOption {
  id: number
  name: string
  address: string
}

const MAX_IMAGES = 9
const MAX_IMAGE_SIZE = 5 * 1024 * 1024

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const form = reactive({
  title: '',
  content: '',
})
const images = ref<string[]>([])
const uploadingCount = ref(0)
const deletingUrl = ref('')
const submitting = ref(false)
const uploadRef = ref<UploadInstance | null>(null)
/** 页面是否已卸载：用于丢弃上传/远程搜索的异步回调 */
let pageDisposed = false

const shopId = ref<number | null>(null)
const shopOptions = ref<ShopOption[]>([])
const shopSearching = ref(false)

const canAddImage = computed(() => images.value.length + uploadingCount.value < MAX_IMAGES)

function toShopOption(shop: Shop): ShopOption {
  return {
    id: shop.id,
    name: shop.name,
    address: shop.area || shop.address || '',
  }
}

/** 合并下拉选项：保留当前已选项 + 去重后的新结果 */
function mergeShopOptions(incoming: ShopOption[]): void {
  const map = new Map<number, ShopOption>()
  const selected = shopOptions.value.find((option) => option.id === shopId.value)
  if (selected) {
    map.set(selected.id, selected)
  }
  incoming.forEach((option) => map.set(option.id, option))
  shopOptions.value = Array.from(map.values())
}

/** 重置 el-upload 内部 file input，保证同一张图片删除/失败后可以再次选择 */
function resetUploadInput(): void {
  const root = uploadRef.value?.$el
  if (root instanceof HTMLElement) {
    const input = root.querySelector<HTMLInputElement>('input[type="file"]')
    if (input) {
      input.value = ''
    }
  }
}

/** 选择文件后立即上传到 OSS（单张 ≤5MB、最多 9 张） */
async function handleFileChange(uploadFile: UploadFile): Promise<void> {
  const raw = uploadFile.raw
  uploadRef.value?.clearFiles()
  resetUploadInput()
  if (!raw) {
    return
  }
  if (images.value.length + uploadingCount.value >= MAX_IMAGES) {
    ElMessage.warning(`最多上传 ${MAX_IMAGES} 张图片`)
    return
  }
  if (!raw.type.startsWith('image/')) {
    ElMessage.warning('仅支持 jpg / png / gif / webp 格式的图片')
    return
  }
  if (raw.size > MAX_IMAGE_SIZE) {
    ElMessage.warning('单张图片不能超过 5MB')
    return
  }

  uploadingCount.value += 1
  try {
    const url = await uploadBlogImage(raw)
    if (!pageDisposed && url && images.value.length < MAX_IMAGES) {
      images.value.push(url)
    }
  } catch {
    // 上传失败提示已由 axios 拦截器统一处理
  } finally {
    if (!pageDisposed) {
      uploadingCount.value -= 1
    }
  }
}

/** 删除图片：先调后端删除 OSS 对象，成功后再从列表移除 */
async function handleRemoveImage(index: number): Promise<void> {
  const url = images.value[index]
  if (!url || deletingUrl.value) {
    return
  }
  deletingUrl.value = url
  try {
    await deleteBlogImage(url)
    const targetIndex = images.value.indexOf(url)
    if (targetIndex !== -1) {
      images.value.splice(targetIndex, 1)
    }
  } catch {
    // 删除失败提示已由 axios 拦截器统一处理，保留图片
  } finally {
    deletingUrl.value = ''
  }
}

async function searchShopOptions(keyword: string): Promise<void> {
  const trimmed = keyword.trim()
  if (!trimmed) {
    // 清空关键词时回落到默认推荐商户，仍保留当前已选项
    await loadDefaultShopOptions()
    return
  }
  shopSearching.value = true
  try {
    const shops = await searchShops({ name: trimmed })
    mergeShopOptions(shops.map(toShopOption))
  } catch {
    // 搜索失败提示已由 axios 拦截器统一处理
  } finally {
    shopSearching.value = false
  }
}

/** 远程搜索防抖 300ms（离开页面后通过 disposed 标记丢弃残留定时器回调） */
const remoteSearchShops = useDebounceFn((keyword: string) => {
  if (pageDisposed) {
    return
  }
  void searchShopOptions(keyword)
}, 300)

async function loadDefaultShopOptions(): Promise<void> {
  if (shopSearching.value) {
    return
  }
  shopSearching.value = true
  try {
    const shops = await searchShops({ name: '' })
    mergeShopOptions(shops.map(toShopOption))
  } catch {
    // 提示已由拦截器处理
  } finally {
    shopSearching.value = false
  }
}

/** 展开下拉时加载一批默认商户，便于直接点选 */
function handleShopDropdown(visible: boolean): void {
  if (!visible || shopOptions.value.length > 0) {
    return
  }
  void loadDefaultShopOptions()
}

/** 支持从商户详情页以 ?shopId=&shopName= 预填关联商户 */
async function initShopFromQuery(): Promise<void> {
  const rawId = route.query.shopId
  const rawName = route.query.shopName
  const idText = Array.isArray(rawId) ? rawId[0] : rawId
  const nameText = Array.isArray(rawName) ? rawName[0] : rawName
  const parsedId = typeof idText === 'string' ? Number(idText) : Number.NaN
  const presetName = typeof nameText === 'string' ? nameText.trim() : ''

  if (Number.isFinite(parsedId) && parsedId > 0) {
    shopId.value = parsedId
    if (presetName) {
      shopOptions.value = [{ id: parsedId, name: presetName, address: '' }]
      return
    }
    try {
      const shop = await getShopById(parsedId)
      shopOptions.value = shop ? [toShopOption(shop)] : [{ id: parsedId, name: `商户 #${parsedId}`, address: '' }]
    } catch {
      shopOptions.value = [{ id: parsedId, name: `商户 #${parsedId}`, address: '' }]
    }
    return
  }

  if (presetName) {
    try {
      const shops = await searchShops({ name: presetName })
      const matched = shops.find((shop) => shop.name === presetName) ?? shops[0]
      if (matched) {
        shopId.value = matched.id
        shopOptions.value = [toShopOption(matched)]
      }
    } catch {
      // 提示已由拦截器处理
    }
  }
}

/** 表单校验：返回第一条错误文案，全部通过返回 null */
function validateForm(): string | null {
  const title = form.title.trim()
  const content = form.content.trim()
  if (!title) {
    return '请填写笔记标题'
  }
  if (!content) {
    return '请填写笔记正文'
  }
  if (images.value.length === 0) {
    return '请至少上传 1 张探店图片'
  }
  if (uploadingCount.value > 0) {
    return '图片还在上传中，请稍候再发布'
  }
  if (typeof shopId.value !== 'number' || shopId.value <= 0) {
    return '请选择关联商户'
  }
  return null
}

async function handleSubmit(): Promise<void> {
  if (submitting.value) {
    return
  }
  if (!authStore.isLogin) {
    authStore.openLoginModal(route.fullPath)
    return
  }
  const errorMessage = validateForm()
  if (errorMessage) {
    ElMessage.warning(errorMessage)
    return
  }

  submitting.value = true
  try {
    const blogId = await saveBlog({
      shopId: Number(shopId.value),
      title: form.title.trim(),
      images: images.value.join(','),
      content: form.content.trim(),
    })
    if (!blogId) {
      ElMessage.warning('发布成功，请到个人中心查看笔记')
      await router.push({ path: '/me', query: { tab: 'blogs' } })
      return
    }
    ElMessage.success('发布成功，一起去看看吧～')
    await router.push(`/blogs/${blogId}`)
  } catch {
    // 发布失败提示已由 axios 拦截器统一处理
  } finally {
    submitting.value = false
  }
}

function handleCancel(): void {
  const historyState = window.history.state as { back?: string | null } | null
  if (historyState?.back) {
    router.back()
    return
  }
  void router.push('/')
}

onMounted(() => {
  void initShopFromQuery()
})

onBeforeUnmount(() => {
  // 清理商户远程搜索的防抖回调，避免离开页面后仍触发请求
  pageDisposed = true
})
</script>
