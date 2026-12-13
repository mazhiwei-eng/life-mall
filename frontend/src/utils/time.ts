import dayjs from 'dayjs'
import relativeTime from 'dayjs/plugin/relativeTime'
import 'dayjs/locale/zh-cn'

dayjs.extend(relativeTime)
dayjs.locale('zh-cn')

/** 相对时间：刚刚 / 5 分钟前 / 3 天前 */
export function formatRelativeTime(input?: string | number | Date | null): string {
  if (!input) {
    return ''
  }
  const date = dayjs(input)
  if (!date.isValid()) {
    return ''
  }
  const diffSeconds = dayjs().diff(date, 'second')
  if (diffSeconds < 60) {
    return '刚刚'
  }
  return date.fromNow()
}

/** 绝对时间：YYYY-MM-DD HH:mm */
export function formatDateTime(input?: string | number | Date | null): string {
  if (!input) {
    return ''
  }
  const date = dayjs(input)
  return date.isValid() ? date.format('YYYY-MM-DD HH:mm') : ''
}

/** 仅日期：YYYY-MM-DD */
export function formatDate(input?: string | number | Date | null): string {
  if (!input) {
    return ''
  }
  const date = dayjs(input)
  return date.isValid() ? date.format('YYYY-MM-DD') : ''
}

/** 秒 -> HH:mm:ss（超过 24 小时显示 "N天 HH:mm:ss"） */
export function formatCountdown(totalSeconds: number): string {
  if (!Number.isFinite(totalSeconds) || totalSeconds <= 0) {
    return '00:00:00'
  }
  const seconds = Math.floor(totalSeconds)
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const secs = seconds % 60
  const pad = (n: number) => String(n).padStart(2, '0')
  if (days > 0) {
    return `${days}天 ${pad(hours)}:${pad(minutes)}:${pad(secs)}`
  }
  return `${pad(hours)}:${pad(minutes)}:${pad(secs)}`
}

/** 毫秒时间戳 -> 倒计时文本 */
export function formatSeckillCountdown(remainingMs: number): string {
  return formatCountdown(Math.max(0, Math.floor(remainingMs / 1000)))
}

/** 距离某个时间点的剩余毫秒数（已过期返回 0） */
export function remainingMs(target?: string | number | Date | null, now = Date.now()): number {
  if (!target) {
    return 0
  }
  const targetTime = dayjs(target).valueOf()
  if (!Number.isFinite(targetTime)) {
    return 0
  }
  return Math.max(0, targetTime - now)
}
