/**
 * Lightweight platform detection for mobile-specific behaviour.
 * The Android WebView UA always contains "Android"; desktop browsers don't.
 */
export const isAndroid = (() => {
  if (typeof navigator === 'undefined') return false
  return /Android/i.test(navigator.userAgent) && !/Windows NT|Macintosh/i.test(navigator.userAgent)
})()

export const isDesktop = !isAndroid

/**
 * Short, human-readable form of a notes path. On Android the storage prefix is
 * noise: "/storage/emulated/0/Android/media/com.wails.app/lstarnote" reads much
 * better as "Android/media/com.wails.app/lstarnote". Desktop paths are already
 * meaningful, so they are returned untouched.
 */
export function prettyPath(path: string): string {
  if (!path) return ''
  if (isAndroid) {
    const shared = '/storage/emulated/0/'
    return path.startsWith(shared) ? path.slice(shared.length) : path
  }
  return path
}
