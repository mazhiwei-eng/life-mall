import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { ElMessage } from 'element-plus'

const STORAGE_KEY = 'lifemall_location'

/** 默认城市与坐标：杭州（对应种子商户经纬度） */
export const DEFAULT_LOCATION = {
  city: '杭州',
  x: 120.149993,
  y: 30.334229,
}

interface StoredLocation {
  city: string
  x: number
  y: number
}

/**
 * 定位 Store：城市名 + 经纬度（用于距离排序与商户检索）。
 */
export const useLocationStore = defineStore('location', () => {
  const city = ref(DEFAULT_LOCATION.city)
  const x = ref(DEFAULT_LOCATION.x)
  const y = ref(DEFAULT_LOCATION.y)
  const locating = ref(false)

  const isDefault = computed(
    () =>
      city.value === DEFAULT_LOCATION.city &&
      Math.abs(x.value - DEFAULT_LOCATION.x) < 1e-6 &&
      Math.abs(y.value - DEFAULT_LOCATION.y) < 1e-6,
  )

  function persist(): void {
    const payload: StoredLocation = { city: city.value, x: x.value, y: y.value }
    localStorage.setItem(STORAGE_KEY, JSON.stringify(payload))
  }

  /** 启动时恢复上次选择的定位 */
  function init(): void {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) {
      return
    }
    try {
      const stored = JSON.parse(raw) as Partial<StoredLocation>
      if (typeof stored.x === 'number' && typeof stored.y === 'number' && stored.city) {
        city.value = stored.city
        x.value = stored.x
        y.value = stored.y
      }
    } catch {
      // 本地数据损坏时保持默认
    }
  }

  /** 触发浏览器定位 */
  async function locate(): Promise<boolean> {
    if (typeof navigator === 'undefined' || !navigator.geolocation) {
      ElMessage.warning('当前浏览器不支持地理定位，已保持默认城市')
      return false
    }
    if (locating.value) {
      return false
    }
    locating.value = true
    return new Promise<boolean>((resolve) => {
      navigator.geolocation.getCurrentPosition(
        (position) => {
          x.value = Number(position.coords.longitude.toFixed(6))
          y.value = Number(position.coords.latitude.toFixed(6))
          city.value = '当前位置'
          persist()
          locating.value = false
          ElMessage.success('已切换到当前位置附近')
          resolve(true)
        },
        () => {
          locating.value = false
          ElMessage.warning('定位失败，已保持当前城市（可重置为杭州默认坐标）')
          resolve(false)
        },
        { enableHighAccuracy: true, timeout: 8000, maximumAge: 60000 },
      )
    })
  }

  /** 重置为杭州默认坐标 */
  function resetToDefault(): void {
    city.value = DEFAULT_LOCATION.city
    x.value = DEFAULT_LOCATION.x
    y.value = DEFAULT_LOCATION.y
    persist()
    ElMessage.success('已重置为杭州默认坐标')
  }

  return { city, x, y, locating, isDefault, init, locate, resetToDefault }
})
