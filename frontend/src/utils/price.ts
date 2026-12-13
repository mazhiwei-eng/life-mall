/**
 * 金额工具：后端金额单位统一为「分」，展示时转换为「元」。
 */

/** 分 -> 元字符串（保留两位小数），如 1288 -> "12.88" */
export function formatFenToYuan(fen?: number | null): string {
  if (fen === null || fen === undefined || Number.isNaN(Number(fen))) {
    return '0.00'
  }
  const value = Number(fen) / 100
  return value.toFixed(2)
}

/** 分 -> 带货币符号的价格，如 1288 -> "¥12.88" */
export function formatPriceFromFen(fen?: number | null): string {
  return `¥${formatFenToYuan(fen)}`
}

/** 分 -> 整数元（用于均价展示），如 8800 -> "88" */
export function formatFenToIntegerYuan(fen?: number | null): string {
  if (fen === null || fen === undefined || Number.isNaN(Number(fen))) {
    return '0'
  }
  return String(Math.round(Number(fen) / 100))
}

/**
 * 计算折扣文案。
 * @param actualValue 抵扣金额（分）
 * @param payValue 支付金额（分）
 * @returns 如 "4.0折"；无法计算时返回空字符串
 */
export function calcDiscount(actualValue?: number | null, payValue?: number | null): string {
  const actual = Number(actualValue || 0)
  const pay = Number(payValue || 0)
  if (actual <= 0 || pay <= 0 || pay >= actual) {
    return ''
  }
  const discount = (pay / actual) * 10
  return `${discount.toFixed(1)}折`
}

/** 评分（数据库乘 10 保存）-> 一位小数文本，如 45 -> "4.5" */
export function formatScore(score?: number | null): string {
  if (score === null || score === undefined) {
    return '0.0'
  }
  return (Number(score) / 10).toFixed(1)
}

/** 距离（米）-> 友好文案，如 320 -> "320m"；1500 -> "1.5km" */
export function formatDistance(meters?: number | null): string {
  if (meters === null || meters === undefined || Number.isNaN(Number(meters))) {
    return ''
  }
  const value = Number(meters)
  if (value <= 0) {
    return ''
  }
  if (value < 1000) {
    return `${Math.round(value)}m`
  }
  return `${(value / 1000).toFixed(1)}km`
}

/** 销量/评论数缩写，如 1200 -> "1.2k" */
export function formatCount(count?: number | null): string {
  const value = Number(count || 0)
  if (value < 1000) {
    return String(value)
  }
  if (value < 10000) {
    return `${(value / 1000).toFixed(1)}k`
  }
  return `${(value / 10000).toFixed(1)}w`
}
