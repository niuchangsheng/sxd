import { normalizeBaseUrl } from '@/lib/api'

export interface ParsedQrNode {
  label: string
  baseUrl: string
  token: string
}

export type ParseNodeQrResult =
  | { ok: true; nodes: ParsedQrNode[] }
  | { ok: false; error: string }

function validateHttpUrl(rawUrl: string): string | null {
  const trimmed = rawUrl.trim()
  if (!trimmed) return null
  try {
    const u = new URL(trimmed)
    if (u.protocol !== 'http:' && u.protocol !== 'https:') {
      return null
    }
    return normalizeBaseUrl(trimmed)
  } catch {
    return null
  }
}

function normalizeNodeEntry(obj: Record<string, unknown>): ParsedQrNode | null {
  const rawUrl =
    typeof obj.url === 'string'
      ? obj.url
      : typeof obj.baseUrl === 'string'
        ? obj.baseUrl
        : typeof obj.base_url === 'string'
          ? obj.base_url
          : ''
  const baseUrl = validateHttpUrl(rawUrl)
  if (!baseUrl) return null

  const label =
    (typeof obj.label === 'string' && obj.label.trim()) ||
    (typeof obj.name === 'string' && obj.name.trim()) ||
    (typeof obj.node_name === 'string' && obj.node_name.trim()) ||
    baseUrl
  const token = typeof obj.token === 'string' ? obj.token.trim() : ''
  return { label, baseUrl, token }
}

/**
 * 解析扫码或粘贴的节点导入内容，支持：
 * 1. sxd://node?v=1&label=...&url=...&token=...
 * 2. 单节点 JSON: {"label":"...","url":"http://...","token":"..."}
 * 3. 多节点合并 JSON: {"t":"sxd-nodes","v":1,"nodes":[{...},{...}]}
 */
export function parseNodeQrPayload(raw: string): ParseNodeQrResult {
  const text = raw.trim()
  if (!text) {
    return { ok: false, error: '二维码内容为空' }
  }

  // 1. sxd://node?... URI 格式
  if (/^sxd:\/\//i.test(text)) {
    try {
      const normalized = text.replace(/^sxd:\/\//i, 'https://')
      const u = new URL(normalized)
      const host = u.hostname.toLowerCase()
      if (host !== 'node' && host !== 'add-node') {
        return { ok: false, error: `不支持的神仙道协议路径：sxd://${host}` }
      }
      const rawUrl = u.searchParams.get('url') || u.searchParams.get('base_url') || ''
      const baseUrl = validateHttpUrl(rawUrl)
      if (!baseUrl) {
        return { ok: false, error: '节点二维码缺少有效的 http(s) 节点地址' }
      }
      const label = (u.searchParams.get('label') || u.searchParams.get('name') || '').trim() || baseUrl
      const token = (u.searchParams.get('token') || '').trim()
      return { ok: true, nodes: [{ label, baseUrl, token }] }
    } catch {
      return { ok: false, error: '无法解析 sxd:// 节点链接，请确认二维码完整' }
    }
  }

  // 2. JSON 格式（单节点或多节点打包）
  if (text.startsWith('{') || text.startsWith('[')) {
    try {
      const parsed = JSON.parse(text) as unknown
      const rawList: unknown[] = Array.isArray(parsed)
        ? parsed
        : parsed && typeof parsed === 'object' && Array.isArray((parsed as Record<string, unknown>).nodes)
          ? ((parsed as Record<string, unknown>).nodes as unknown[])
          : [parsed]

      const seen = new Set<string>()
      const nodes: ParsedQrNode[] = []
      for (const item of rawList) {
        if (!item || typeof item !== 'object') continue
        const norm = normalizeNodeEntry(item as Record<string, unknown>)
        if (norm && !seen.has(norm.baseUrl)) {
          seen.add(norm.baseUrl)
          nodes.push(norm)
        }
      }
      if (nodes.length === 0) {
        return { ok: false, error: '二维码 JSON 中未包含有效的节点地址 (url)' }
      }
      return { ok: true, nodes }
    } catch {
      return { ok: false, error: '节点 JSON 格式无效，请重新扫描二维码' }
    }
  }

  return {
    ok: false,
    error: '这不是神仙道助手的节点二维码（需以 sxd://node? 或节点 JSON 开头）',
  }
}
