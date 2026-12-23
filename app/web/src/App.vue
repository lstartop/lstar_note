<script setup lang="ts">
import { onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Events } from '@wailsio/runtime'
import CommandPalette from '@/components/CommandPalette.vue'
import SearchDialog from '@/components/SearchDialog.vue'
import ToastStack from '@/components/ToastStack.vue'
import { applyMermaidTheme } from '@/markdown'
import { applyCodeTheme } from '@/editor'
import { useAuthStore } from '@/stores/auth'
import { useDocStore } from '@/stores/doc'
import { useGitStore } from '@/stores/git'
import { toast, useUiStore } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'
import { api } from '@/api/client'
import { isAndroid } from '@/utils/platform'
import { copyText } from '@/utils/clipboard'

const router = useRouter()
const route = useRoute()
const ui = useUiStore()
const auth = useAuthStore()
const workspace = useWorkspaceStore()
const git = useGitStore()
const doc = useDocStore()

let unsubscribe: Array<() => void> = []

function onKeydown(event: KeyboardEvent) {
  const mod = event.ctrlKey || event.metaKey
  if (!mod) return
  const key = event.key.toLowerCase()
  if (key === 's') {
    event.preventDefault()
    void doc.flush().then(() => {
      if (doc.current) toast('info', '已保存')
    })
  } else if (key === 'p' && !event.shiftKey) {
    event.preventDefault()
    ui.openPalette(true)
  } else if (key === 'f' && event.shiftKey) {
    event.preventDefault()
    ui.openSearch(true)
  }
}

/** Schemes the operating system can open on its own. */
const EXTERNAL_SCHEME = /^(?:https?|mailto|tel):/i

/**
 * A bare host such as `www.baidu.com` or `baidu.com/docs?q=1`. Markdown authors
 * commonly write these because the text and the target look identical; a plain
 * relative path like `docs/notes.md` never matches (no dot right after the
 * first label).
 */
const BARE_HOST = /^(?:[a-z0-9-]+\.)+[a-z]{2,}(?::\d+)?(?:[/?#]\S*)?$/i

/** Extensions that mean "a file in the workspace" rather than a web host. */
const FILE_LIKE =
  /\.(?:md|markdown|txt|png|jpe?g|gif|svg|webp|avif|pdf|json|ya?ml|csv|html?|zip|mp4|mp3|wav)$/i

/** Resolves a link to an absolute external URL, or null for workspace files. */
function externalTarget(href: string): string | null {
  if (EXTERNAL_SCHEME.test(href)) return href
  if (!BARE_HOST.test(href) || FILE_LIKE.test(href)) return null
  return `https://${href}`
}

/**
 * Opens a link in the browser the operating system has registered as default.
 * The shell call lives in Go (ShellExecute "open" on Windows, ACTION_VIEW on
 * Android), so no particular browser is named anywhere.
 */
async function openExternal(url: string) {
  try {
    await api.system.openURL(url)
  } catch {
    toast('negative', '无法打开链接，请手动复制到浏览器')
  }
}

/**
 * Notes live in the app's own webview, so an unhandled link click replaces the
 * whole UI with the target page and there is no way back. Links therefore go to
 * the default browser; in-page anchors and the editor's own `javascript:`
 * hooks are left alone so preview navigation and toolbar buttons keep working.
 */
function onLinkClick(event: MouseEvent) {
  const el = event.target instanceof Element ? event.target : null
  const anchor = el?.closest('a[href]') as HTMLAnchorElement | null
  if (!anchor) return
  const href = (anchor.getAttribute('href') || '').trim()
  if (!href || href.startsWith('#')) return
  if (/^javascript:/i.test(href)) return
  event.preventDefault()
  const target = externalTarget(href)
  if (target) {
    void openExternal(target)
    return
  }
  toast('info', '笔记内的文件链接暂不支持跳转')
}

/**
 * Android draws edge-to-edge: pad the app with the real system-bar insets so
 * nothing hides under the status bar. The bridge can still report zeros while
 * the activity is being laid out, so retry a few times; orientation changes
 * re-read it too.
 */
async function applySafeArea() {
  if (!isAndroid) return
  const root = document.documentElement
  for (let attempt = 0; attempt < 5; attempt += 1) {
    let insets: Awaited<ReturnType<typeof api.system.safeArea>>
    try {
      insets = await api.system.safeArea()
    } catch {
      return
    }
    if (insets.top > 0 || insets.bottom > 0 || insets.left > 0 || insets.right > 0) {
      const dpr = window.devicePixelRatio || 1
      root.style.setProperty('--inset-top', `${Math.round(insets.top / dpr)}px`)
      root.style.setProperty('--inset-bottom', `${Math.round(insets.bottom / dpr)}px`)
      root.style.setProperty('--inset-left', `${Math.round(insets.left / dpr)}px`)
      root.style.setProperty('--inset-right', `${Math.round(insets.right / dpr)}px`)
      return
    }
    await new Promise((resolve) => setTimeout(resolve, 180))
  }
}

const onViewportChange = () => void applySafeArea()

/**
 * Android's back gesture/button asks the page first. Close an open dialog,
 * then leave the settings page, and only when the root screen is showing let
 * the activity finish (i.e. actually leave the app).
 */
function onAppBack(event: Event) {
  if (event.defaultPrevented) return

  // An open menu (workspace switcher, context menu) closes on an outside tap:
  // synthesise one instead of leaving the app.
  const menu = document.querySelector<HTMLElement>('.q-menu')
  if (menu && menu.getBoundingClientRect().height > 0) {
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    document.body.dispatchEvent(new MouseEvent('mouseup', { bubbles: true }))
    document.body.dispatchEvent(new MouseEvent('click', { bubbles: true }))
    event.preventDefault()
    return
  }

  // Any open dialog owns the gesture. Quasar closes its dialogs on Escape,
  // so synthesise one.
  if (document.querySelector('.q-dialog')) {
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27 }))
    document.dispatchEvent(new KeyboardEvent('keyup', { key: 'Escape', keyCode: 27 }))
    event.preventDefault()
    return
  }

  // A screen-local overlay (the mobile file-tree drawer) may consume the
  // gesture before routing does.
  const probe = new CustomEvent('app:back-ui', { cancelable: true })
  window.dispatchEvent(probe)
  if (probe.defaultPrevented) {
    event.preventDefault()
    return
  }

  if (route.name === 'settings') {
    event.preventDefault()
    if (window.history.length > 1) router.back()
    else void router.push(workspace.currentId ? `/ws/${workspace.currentId}` : '/onboarding')
  }
}

/**
 * md-editor's own code / mermaid copy buttons use the web Clipboard API and
 * give up when WebView rejects it. Intercept the click in the capture phase and
 * run the app's copy helper (native Android clipboard first on phones), keeping
 * the same inline feedback for code blocks.
 */
async function flashCopyButton(button: HTMLElement, text: string) {
  const ok = await copyText(text)
  const isIcon = button.dataset.isIcon === 'true'
  const tip = ok ? '已复制！' : '复制失败！'
  const original = button.dataset.tips || button.textContent || '复制代码'
  if (isIcon) button.dataset.tips = tip
  else button.textContent = tip
  window.setTimeout(() => {
    if (!button.isConnected) return
    if (isIcon) button.dataset.tips = original
    else button.textContent = original
  }, 1500)
}

function onCopyClick(event: MouseEvent) {
  const target = event.target instanceof Element ? event.target : null
  if (!target) return
  const codeButton = target.closest<HTMLElement>('.md-editor-copy-button')
  if (codeButton) {
    const block = codeButton.closest('.md-editor-code')
    const codeEl =
      block?.querySelector<HTMLElement>('input:checked + pre code') ||
      block?.querySelector<HTMLElement>('pre code')
    const text = codeEl?.textContent || ''
    if (!text) return
    event.preventDefault()
    event.stopPropagation()
    void flashCopyButton(codeButton, text)
    return
  }
  const mermaidButton = target.closest<HTMLElement>('.md-editor-mermaid-copy')
  if (mermaidButton) {
    const holder = mermaidButton.closest<HTMLElement>('.md-editor-mermaid')
    const text = holder?.dataset.content || ''
    if (!text) return
    event.preventDefault()
    event.stopPropagation()
    void copyText(text).then((ok) => {
      toast(ok ? 'positive' : 'negative', ok ? '已复制' : '复制失败')
    })
  }
}

onMounted(async () => {
  window.addEventListener('app:back', onAppBack)
  void applySafeArea()
  window.addEventListener('resize', onViewportChange)
  window.addEventListener('orientationchange', onViewportChange)

  await Promise.all([ui.load(), auth.load(), workspace.loadAll()])
  if (!workspace.currentId) {
    if (route.path !== '/onboarding') await router.replace('/onboarding')
  } else if (route.path === '/' || route.name === 'onboarding') {
    await router.replace(`/ws/${workspace.currentId}`)
  }

  unsubscribe.push(
    Events.On('git:progress', (event) => {
      const data = (event as unknown as { data: { phase: string; percent: number } }).data
      if (data) git.setProgress(data.phase, data.percent)
    }),
    Events.On('sync:done', (event) => {
      const data = (event as unknown as { data: { ok: boolean; message: string } }).data
      if (!data) return
      toast(data.ok ? 'positive' : 'negative', data.message)
    }),
    Events.On('doc:changed', (event) => {
      const data = (event as unknown as { data: { path: string } }).data
      if (data?.path) void doc.reloadIfCurrent(data.path)
    }),
    Events.On('note:exported', (event) => {
      const data = (event as unknown as { data: { ok: boolean; message?: string } }).data
      if (!data) return
      // Cancelling the system save dialog stays silent; only a real result is
      // worth a message.
      if (data.ok) toast('positive', '笔记库已导出')
      else if (data.message) toast('negative', data.message)
    }),
    Events.On('app:before-quit', async () => {
      try {
        await doc.flush()
      } catch {
        /* closing anyway */
      }
    })
  )

  git.watchNetwork()
  window.addEventListener('keydown', onKeydown)
  document.addEventListener('click', onLinkClick, true)
  document.addEventListener('click', onCopyClick, true)
  // Middle-click would otherwise ask WebView2 to open the page in a new window.
  document.addEventListener('auxclick', onLinkClick, true)
})

onUnmounted(() => {
  unsubscribe.forEach((off) => off())
  unsubscribe = []
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('app:back', onAppBack)
  window.removeEventListener('resize', onViewportChange)
  window.removeEventListener('orientationchange', onViewportChange)
  document.removeEventListener('click', onLinkClick, true)
  document.removeEventListener('click', onCopyClick, true)
  document.removeEventListener('auxclick', onLinkClick, true)
})

watch(
  () => ui.effectiveTheme,
  (value) => {
    applyMermaidTheme(value === 'dark')
    applyCodeTheme(ui.codeTheme, value)
  },
  { immediate: true }
)
</script>

<template>
  <div class="app-root">
    <router-view v-slot="{ Component }">
      <component :is="Component" :key="route.fullPath" />
    </router-view>
    <CommandPalette />
    <SearchDialog />
    <ToastStack />
  </div>
</template>

<style scoped>
/* Single safe-area shell: every page renders inside this box, so no page can
   forget the status bar / navigation bar insets on Android (they are 0 on
   desktop, where the variables are never set). */
.app-root {
  height: 100%;
  box-sizing: border-box;
  padding: var(--inset-top, 0px) var(--inset-right, 0px) var(--inset-bottom, 0px)
    var(--inset-left, 0px);
}
</style>
