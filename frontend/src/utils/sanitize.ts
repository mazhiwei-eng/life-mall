/**
 * 安全的笔记正文渲染工具。
 *
 * 历史种子笔记正文包含 `<br/>` / `<br>` 标签，前端必须先将换行标签转换为 `\n`，
 * 再通过纯文本插值 + CSS `white-space: pre-wrap` 渲染。
 * 严禁使用 v-html（防止 XSS）。
 */
export function formatBlogContent(raw?: string | null): string {
  if (!raw) {
    return ''
  }
  return raw
    .replace(/<br\s*\/?>/gi, '\n')
    .replace(/\r\n/g, '\n')
    .replace(/\r/g, '\n')
}

/** 去除所有 HTML 标签，仅保留纯文本（用于卡片摘要等场景） */
export function stripHtml(raw?: string | null): string {
  if (!raw) {
    return ''
  }
  return formatBlogContent(raw).replace(/<[^>]*>/g, '')
}

/** 纯文本摘要，超出 maxLength 自动截断 */
export function textSummary(raw?: string | null, maxLength = 60): string {
  const plain = stripHtml(raw).replace(/\s+/g, ' ').trim()
  if (plain.length <= maxLength) {
    return plain
  }
  return `${plain.slice(0, maxLength)}…`
}
