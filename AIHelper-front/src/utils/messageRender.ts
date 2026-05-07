import DOMPurify from 'dompurify'
import { marked } from 'marked'

marked.setOptions({
  gfm: true,
  breaks: true,
})

/** 将助手 Markdown 转为可安全插入页面的 HTML */
export function assistantMessageHtml(src: string): string {
  const normalized = src.replace(/\r\n/g, '\n')
  if (!normalized.trim()) return ''
  const raw = marked.parse(normalized, { async: false }) as string
  return DOMPurify.sanitize(raw)
}

/** 用户消息按空行分段，便于与气泡样式配合 */
export function userMessageParagraphs(text: string): string[] {
  const t = text.replace(/\r\n/g, '\n').trim()
  if (!t) return []
  return t.split(/\n\s*\n+/).map((s) => s.trim()).filter(Boolean)
}
