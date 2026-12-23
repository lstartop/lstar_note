import { LocalStorage } from 'quasar'

/**
 * The note each workspace had open when the app was last used. Stored per
 * workspace so switching workspaces does not send the reader to an unrelated
 * file; the workspace id itself already lives in local storage.
 *
 * Only the path is remembered — content always comes from disk, and a missing
 * path is treated as "no memory" (the caller falls back to the first note).
 */
const KEY = 'mdgn.lastDoc'

function read(): Record<string, string> {
  const raw = LocalStorage.getItem(KEY)
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
  return raw as Record<string, string>
}

export function lastDocPath(wsId: string): string {
  if (!wsId) return ''
  return read()[wsId] || ''
}

export function rememberDocPath(wsId: string, path: string) {
  if (!wsId || !path) return
  const map = read()
  if (map[wsId] === path) return
  map[wsId] = path
  LocalStorage.set(KEY, map)
}

/** Drops the memory; with a path, only when that path is the remembered one. */
export function forgetDocPath(wsId: string, path = '') {
  if (!wsId) return
  const map = read()
  if (!(wsId in map)) return
  if (path && map[wsId] !== path) return
  delete map[wsId]
  LocalStorage.set(KEY, map)
}

/**
 * Expanded folders per workspace, so reopening the app (or switching back to a
 * workspace) shows the tree the reader left behind instead of re-expanding it
 * from scratch. Paths that no longer exist are ignored by the tree.
 */
const EXPANDED_KEY = 'mdgn.treeExpanded'

function readExpanded(): Record<string, string[]> {
  const raw = LocalStorage.getItem(EXPANDED_KEY)
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
  const out: Record<string, string[]> = {}
  for (const [id, list] of Object.entries(raw as Record<string, unknown>)) {
    if (Array.isArray(list)) {
      out[id] = list.filter((p): p is string => typeof p === 'string' && p !== '')
    }
  }
  return out
}

/** Returns null when the workspace has never recorded its expansion. */
export function expandedDirs(wsId: string): string[] | null {
  if (!wsId) return null
  const saved = readExpanded()[wsId]
  return Array.isArray(saved) ? saved : null
}

export function rememberExpandedDirs(wsId: string, paths: string[]) {
  if (!wsId) return
  const map = readExpanded()
  const next = Array.from(new Set(paths.filter(Boolean)))
  const prev = map[wsId]
  if (prev && prev.length === next.length && prev.every((p, i) => p === next[i])) return
  map[wsId] = next
  LocalStorage.set(EXPANDED_KEY, map)
}

export function forgetExpandedDirs(wsId: string) {
  if (!wsId) return
  const map = readExpanded()
  if (!(wsId in map)) return
  delete map[wsId]
  LocalStorage.set(EXPANDED_KEY, map)
}
