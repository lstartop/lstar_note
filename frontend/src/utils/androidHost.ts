import { isAndroid } from './platform'

interface LstarHostBridge {
  grantAllFiles?: () => void
  /** True when Documents is writable through plain file APIs. */
  canWriteShared?: () => boolean
}

let pendingAccess: ((granted: boolean) => void) | null = null

function host(): LstarHostBridge | undefined {
  return (window as unknown as { LstarHost?: LstarHostBridge }).LstarHost
}

/**
 * Wires the callback MainActivity calls back into. Safe to call on every
 * platform: on desktop the object is never created and nothing happens.
 */
export function initAndroidHost() {
  if (!isAndroid) return
  const bridge = window as unknown as Record<string, unknown>
  bridge.__lstarSharedAccess = (granted: boolean) => {
    const resolve = pendingAccess
    pendingAccess = null
    resolve?.(!!granted)
  }
}

/**
 * Whether the app may write to shared storage. The notes folder is fixed at
 * Documents/lstarnote; without this the app falls back to its own folder.
 */
export function canUseSharedStorage(): boolean {
  if (!isAndroid) return true
  try {
    return host()?.canWriteShared?.() ?? false
  } catch {
    return false
  }
}

/**
 * Opens the system "all files access" screen (or the legacy storage permission
 * dialog on Android 10) and resolves once the user comes back. MainActivity
 * reports the outcome from onResume, so no polling is needed.
 */
export function requestSharedAccess(timeoutMs = 120000): Promise<boolean> {
  const bridge = host()
  if (!bridge?.grantAllFiles) return Promise.resolve(false)
  return new Promise((resolve) => {
    pendingAccess = resolve
    // Safety net: if the ROM never brings the activity back, stop waiting.
    window.setTimeout(() => {
      if (pendingAccess !== resolve) return
      pendingAccess = null
      resolve(canUseSharedStorage())
    }, timeoutMs)
    try {
      bridge.grantAllFiles?.()
    } catch {
      pendingAccess = null
      resolve(false)
    }
  })
}
