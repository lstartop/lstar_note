import { api } from '@/api/client'

/**
 * Per-workspace reading state (last open note, expanded folders). It lives in
 * the backend's config.json so the desktop build and every browser share one
 * state and a port change or cleared site data does not lose it. The maps here
 * are a synchronous cache filled at startup, because the tree/doc stores read
 * them during render; writes update the cache and persist in the background.
 */
let lastDocs: Record<string, string> = {}
let expanded: Record<string, string[]> = {}

/** Fills the cache from `settings.Get` (called once during boot). */
export function initSession(data?: {
  lastDoc?: Record<string, string> | null
  treeExpanded?: Record<string, string[]> | null
}) {
  lastDocs = {}
  for (const [id, path] of Object.entries(data?.lastDoc || {})) {
    if (id && typeof path === 'string' && path) lastDocs[id] = path
  }
  expanded = {}
  for (const [id, list] of Object.entries(data?.treeExpanded || {})) {
    if (!id || !Array.isArray(list)) continue
    const clean = list.filter((p): p is string => typeof p === 'string' && p !== '')
    if (clean.length) expanded[id] = Array.from(new Set(clean))
  }
}

export function lastDocPath(wsId: string): string {
  if (!wsId) return ''
  return lastDocs[wsId] || ''
}

export function rememberDocPath(wsId: string, path: string) {
  if (!wsId || !path || lastDocs[wsId] === path) return
  lastDocs[wsId] = path
  void api.settings.setLastDoc(wsId, path).catch(() => {
    /* reading state is best-effort; the next open just falls back */
  })
}

/** Drops the memory; with a path, only when that path is the remembered one. */
export function forgetDocPath(wsId: string, path = '') {
  if (!wsId || !(wsId in lastDocs)) return
  if (path && lastDocs[wsId] !== path) return
  delete lastDocs[wsId]
  void api.settings.setLastDoc(wsId, '').catch(() => {})
}

/** Returns null when the workspace has never recorded its expansion. */
export function expandedDirs(wsId: string): string[] | null {
  if (!wsId) return null
  const saved = expanded[wsId]
  return Array.isArray(saved) ? saved : null
}

export function rememberExpandedDirs(wsId: string, paths: string[]) {
  if (!wsId) return
  const next = Array.from(new Set(paths.filter(Boolean)))
  const prev = expanded[wsId]
  if (prev && prev.length === next.length && prev.every((p, i) => p === next[i])) return
  if (next.length) expanded[wsId] = next
  else delete expanded[wsId]
  void api.settings.setTreeExpanded(wsId, next).catch(() => {})
}

export function forgetExpandedDirs(wsId: string) {
  if (!wsId || !(wsId in expanded)) return
  delete expanded[wsId]
  void api.settings.setTreeExpanded(wsId, []).catch(() => {})
}
