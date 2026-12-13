/**
 * 新旧媒体路径双兼容工具。
 *
 * 历史种子数据中存在 `/imgs/blogs/...`、`types/ms.png` 等相对路径，
 * 新上传图片为阿里云 OSS 完整 HTTPS URL。resolveMediaUrl 统一解析为可用地址：
 *   - 完整 http(s) URL             -> 原样返回
 *   - 以 /imgs/ 开头               -> LEGACY_BASE + 原路径
 *   - 以 imgs/ 开头                -> LEGACY_BASE + / + 原路径
 *   - 其他（如 types/ms.png）      -> LEGACY_BASE + /imgs/ + 原路径
 * 当 VITE_LEGACY_ASSET_BASE_URL 为空时，回落到站点自身 /imgs 静态目录。
 */
const LEGACY_BASE = (import.meta.env.VITE_LEGACY_ASSET_BASE_URL || '').replace(/\/$/, '')

const DEFAULT_AVATAR = '/imgs/icons/default-icon.png'

export function resolveMediaUrl(raw?: string | null): string {
  if (!raw) {
    return resolveMediaUrl(DEFAULT_AVATAR)
  }
  const trimmed = raw.trim()
  if (!trimmed) {
    return resolveMediaUrl(DEFAULT_AVATAR)
  }
  if (/^https?:\/\//i.test(trimmed)) {
    return trimmed
  }
  if (trimmed.startsWith('/imgs/')) {
    return `${LEGACY_BASE}${trimmed}`
  }
  if (trimmed.startsWith('imgs/')) {
    return `${LEGACY_BASE}/${trimmed}`
  }
  // 兼容 tb_shop_type.icon（如 "types/ms.png"）
  return `${LEGACY_BASE}/imgs/${trimmed.replace(/^\/+/, '')}`
}

/** 默认头像地址（已是可直接使用的路径/URL） */
export function defaultAvatarUrl(): string {
  return resolveMediaUrl(DEFAULT_AVATAR)
}

/** 拆分逗号分隔的多图字段并解析为可用 URL */
export function splitImages(images?: string | null): string[] {
  if (!images) {
    return []
  }
  return images
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
    .map(resolveMediaUrl)
}

/** 取第一张图作为封面 */
export function firstImage(images?: string | null, fallback?: string): string {
  const list = splitImages(images)
  return list.length > 0 ? list[0] : resolveMediaUrl(fallback)
}
