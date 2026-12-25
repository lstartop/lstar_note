import { Events } from '@wailsio/runtime'
import { isWeb } from '@/utils/platform'

type Handler<T> = (data: T) => void

let source: EventSource | null = null
const listeners = new Map<string, Set<Handler<unknown>>>()

function ensureWebSource(): EventSource {
  if (source) return source
  source = new EventSource('/api/events', { withCredentials: true })
  source.onmessage = (event) => {
    try {
      const msg = JSON.parse(event.data) as { name: string; data: unknown }
      listeners.get(msg.name)?.forEach((fn) => fn(msg.data))
    } catch {
      /* ignore malformed frames */
    }
  }
  return source
}

/**
 * Subscribes to one backend event in both transports: Wails' event channel in
 * the desktop / Android builds, Server-Sent Events in web mode. The callback
 * receives the event payload directly (no `{ data }` wrapper).
 */
export function onEvent<T = unknown>(name: string, handler: Handler<T>): () => void {
  if (!isWeb) {
    return Events.On(name, (event) => {
      const data = (event as unknown as { data?: T }).data
      if (data !== undefined) handler(data)
    })
  }

  ensureWebSource()
  let set = listeners.get(name)
  if (!set) {
    set = new Set()
    listeners.set(name, set)
  }
  set.add(handler as Handler<unknown>)
  return () => {
    set!.delete(handler as Handler<unknown>)
    if (set!.size === 0) listeners.delete(name)
  }
}
