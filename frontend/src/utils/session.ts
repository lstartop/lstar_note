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
