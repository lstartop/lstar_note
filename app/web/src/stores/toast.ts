/**
 * Minimal toast queue. Quasar's Notify needs an icon font we do not ship, so the
 * messages render their own Lucide icons and follow the app's design tokens.
 */
import { reactive } from 'vue'

export type ToastKind = 'positive' | 'negative' | 'info' | 'warning'

export interface ToastItem {
  id: number
  kind: ToastKind
  message: string
}

export const toasts = reactive<ToastItem[]>([])

let seq = 0
const timers = new Map<number, number>()

export function dismissToast(id: number) {
  const timer = timers.get(id)
  if (timer) {
    window.clearTimeout(timer)
    timers.delete(id)
  }
  const index = toasts.findIndex((item) => item.id === id)
  if (index >= 0) toasts.splice(index, 1)
}

/** Pushes a toast; every message stays 4s (spec 8). */
export function pushToast(kind: ToastKind, message: string) {
  const text = String(message ?? '').trim()
  if (!text) return
  const last = toasts[toasts.length - 1]
  if (last && last.kind === kind && last.message === text) return
  const id = ++seq
  toasts.push({ id, kind, message: text })
  if (toasts.length > 4) dismissToast(toasts[0].id)
  timers.set(id, window.setTimeout(() => dismissToast(id), 4000))
}
