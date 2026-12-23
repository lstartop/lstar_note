import { isAndroid } from './platform'

/**
 * Copying text on Android WebView is unreliable through the web Clipboard API
 * (it can be missing or reject without focus), so the app exposes the native
 * ClipboardManager bridge. It is tried first on Android; the async Clipboard
 * API and a temporary textarea + execCommand remain as fallbacks everywhere.
 */
interface AndroidClipboardBridge {
  copyText?: (text: string) => boolean
}

function nativeCopy(text: string): boolean {
  const bridge = (window as unknown as { wails?: AndroidClipboardBridge }).wails
  if (!bridge?.copyText) return false
  try {
    return bridge.copyText(text) !== false
  } catch {
    return false
  }
}

async function webClipboardCopy(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {
    /* permission denied or document not focused: fall through */
  }
  return false
}

function legacyCopy(text: string): boolean {
  const previous = document.activeElement as HTMLElement | null
  let helper: HTMLTextAreaElement | null = null
  try {
    helper = document.createElement('textarea')
    helper.value = text
    helper.setAttribute('readonly', '')
    helper.style.position = 'fixed'
    helper.style.top = '0'
    helper.style.left = '-9999px'
    helper.style.opacity = '0'
    helper.style.fontSize = '12pt'
    document.body.appendChild(helper)
    helper.focus({ preventScroll: true })
    helper.select()
    helper.setSelectionRange(0, text.length)
    return document.execCommand('copy')
  } catch {
    return false
  } finally {
    helper?.remove()
    try {
      previous?.focus?.({ preventScroll: true })
    } catch {
      /* restoring focus is best effort */
    }
  }
}

export async function copyText(text: string): Promise<boolean> {
  if (!text) return false
  if (isAndroid && nativeCopy(text)) return true
  if (await webClipboardCopy(text)) return true
  return legacyCopy(text)
}
