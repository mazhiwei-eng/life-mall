import { ref } from 'vue'
import { defineStore } from 'pinia'

import { getShopTypes } from '@/api/shop'
import type { ShopType } from '@/types/api'

/**
 * 商户分类 Store：内存缓存 10 个分类，避免切换页面重复请求。
 */
export const useCategoryStore = defineStore('category', () => {
  const shopTypes = ref<ShopType[]>([])
  const loading = ref(false)
  const loaded = ref(false)

  async function fetchShopTypes(force = false): Promise<ShopType[]> {
    if (loaded.value && !force) {
      return shopTypes.value
    }
    if (loading.value) {
      return shopTypes.value
    }
    loading.value = true
    try {
      shopTypes.value = await getShopTypes()
      loaded.value = true
    } catch {
      // 分类加载失败时保持空列表，由页面兜底提示
    } finally {
      loading.value = false
    }
    return shopTypes.value
  }

  function getTypeName(typeId: number | string | undefined): string {
    if (!typeId) {
      return ''
    }
    const found = shopTypes.value.find((item) => String(item.id) === String(typeId))
    return found?.name || ''
  }

  return { shopTypes, loading, loaded, fetchShopTypes, getTypeName }
})
