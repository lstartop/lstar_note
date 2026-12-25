import { computed, reactive, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { Dark, LocalStorage } from 'quasar'
import { useMediaQuery, usePreferredDark } from '@vueuse/core'
import { api, ApiError } from '@/api/client'
import type { AppInfo, Settings, UIMigration } from '@/api/types'
import { applyCodeTheme } from '@/editor'
import { initSession } from '@/utils/session'
import { pushToast } from './toast'

/** Toast helper: every notification stays 4s (spec 8). */
export function toast(type: 'positive' | 'negative' | 'info' | 'warning', message: string) {
  pushToast(type, message)
}

/** Converts a backend error into a readable toast. */
export function toastError(err: unknown) {
  if (err instanceof ApiError) {
    toast('negative', err.message)
    return
  }
  const message = err instanceof Error ? err.message : String(err)
  toast('negative', message || '操作失败')
}

/** Keys that used to live in localStorage and now belong to config.json. */
const LEGACY_KEYS = [
  'mdgn.workspace',
  'mdgn.lastDoc',
  'mdgn.treeExpanded',
  'mdgn.previewTheme',
  'mdgn.codeTheme',
  'mdgn.showAssetsDir',
  'mdgn.theme',
  'mdgn.fontSize',
  'mdgn.fontFamily',
  'mdgn.autoSaveMs',
  'mdgn.defaultBranch'
]

function legacyString(key: string): string {
  const value = LocalStorage.getItem(key)
  return typeof value === 'string' ? value : ''
}

function legacyStringMap(key: string): Record<string, string> {
  const raw = LocalStorage.getItem(key)
  const out: Record<string, string> = {}
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return out
  for (const [id, value] of Object.entries(raw as Record<string, unknown>)) {
    if (id && typeof value === 'string' && value) out[id] = value
  }
  return out
}

function legacyExpandedMap(key: string): Record<string, string[]> {
  const raw = LocalStorage.getItem(key)
  const out: Record<string, string[]> = {}
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return out
  for (const [id, list] of Object.entries(raw as Record<string, unknown>)) {
    if (!id || !Array.isArray(list)) continue
    const clean = list.filter((p): p is string => typeof p === 'string' && p !== '')
    if (clean.length) out[id] = clean
  }
  return out
}

/** Collects the pre-migration localStorage values for the one-time copy. */
function collectLegacyState(): UIMigration {
  const out: UIMigration = {}
  const previewTheme = legacyString('mdgn.previewTheme')
  if (previewTheme) out.previewTheme = previewTheme
  const codeTheme = legacyString('mdgn.codeTheme')
  if (codeTheme) out.codeTheme = codeTheme
  if (LocalStorage.hasItem('mdgn.showAssetsDir')) {
    out.showAssetsDir = LocalStorage.getItem('mdgn.showAssetsDir') === true
  }
  const lastDoc = legacyStringMap('mdgn.lastDoc')
  if (Object.keys(lastDoc).length) out.lastDoc = lastDoc
  const treeExpanded = legacyExpandedMap('mdgn.treeExpanded')
  if (Object.keys(treeExpanded).length) out.treeExpanded = treeExpanded
  const workspace = legacyString('mdgn.workspace')
  if (workspace) out.currentWorkspaceId = workspace
  return out
}

function clearLegacyKeys() {
  for (const key of LEGACY_KEYS) LocalStorage.remove(key)
}

/** A line to land on after a workspace search opens a note. */
export interface PendingReveal {
  path: string
  line: number
  keyword: string
}

/** Which tab of the search dialog is showing. */
export type SearchTab = 'global' | 'note'

/** Options for the in-note finder (the「查找」tab). */
export interface FindOptions {
  caseSensitive: boolean
  wholeWord: boolean
  wrap: boolean
}

/** Outcome of one find step in the open note. */
export interface FindState {
  total: number
  /** 1-based position of the selected match; 0 when the selection is not on one. */
  index: number
  /** 1-based line of the selected match; 0 when none is selected. */
  line: number
  /** True when a step hit the end and wrapping is switched off. */
  missed: boolean
}

export const useUiStore = defineStore('ui', () => {
  const theme = ref<'system' | 'light' | 'dark'>('system')
  const fontSize = ref(15)
  const fontFamily = ref('JetBrains Mono, Consolas, monospace')
  const autoSaveMs = ref(1500)
  const defaultBranch = ref('main')
  const previewTheme = ref('github')
  const codeTheme = ref('github')
  // Uploaded pictures live in assets/; the tree hides that folder unless asked.
  const showAssetsDir = ref(false)
  // Editor gutter line numbers; off by default to keep the writing area clean.
  const showLineNumbers = ref(false)
  const version = ref('2.0.0')
  const secureStorage = ref(true)
  const configDir = ref('')
  const currentWorkspaceId = ref('')

  const paletteOpen = ref(false)
  // One search window: a modeless floating panel with「查找」and「文件查找」tabs.
  const searchOpen = ref(false)
  const searchTab = ref<SearchTab>('global')
  // Bumped on every open / tab switch so the dialog refocuses and selects its
  // field even when it is already showing the requested tab.
  const searchFocus = ref(0)
  // In-note find session. The dialog edits these; the editor pane runs them
  // against the live CodeMirror view and writes the outcome back.
  const findKeyword = ref('')
  const findOptions = reactive<FindOptions>({ caseSensitive: false, wholeWord: false, wrap: true })
  const findState = reactive<FindState>({ total: 0, index: 0, line: 0, missed: false })
  const findStep = ref(0)
  const findStepDir = ref<'next' | 'previous'>('next')
  const findCount = ref(0)
  // Set by the「计数」button so the status line can show an explicit tally.
  const findCounted = ref(false)
  // A workspace-wide search hit asks the editor to jump to its matching line
  // once the freshly opened note has mounted.
  const pendingReveal = ref<PendingReveal | null>(null)

  watch(findKeyword, () => {
    findCounted.value = false
  })

  const isMobile = useMediaQuery('(max-width: 767px)')
  const prefersDark = usePreferredDark()

  const effectiveTheme = computed<'light' | 'dark'>(() => {
    if (theme.value === 'system') {
      return prefersDark.value ? 'dark' : 'light'
    }
    return theme.value
  })

  function applyTheme() {
    Dark.set(effectiveTheme.value === 'dark')
    document.documentElement.style.setProperty('--editor-font-size', `${fontSize.value}px`)
    const editor = document.documentElement
    editor.style.setProperty('--mono-font', fontFamily.value)
    applyCodeTheme(codeTheme.value, effectiveTheme.value)
  }

  function setPreviewTheme(next: string) {
    void saveSettings({ previewTheme: next })
  }

  function setCodeTheme(next: string) {
    void saveSettings({ codeTheme: next })
  }

  function setShowAssetsDir(next: boolean) {
    void saveSettings({ showAssetsDir: next })
  }

  function setShowLineNumbers(next: boolean) {
    void saveSettings({ showLineNumbers: next })
  }

  function applyInfo(info: AppInfo) {
    applySettings(info.settings)
    version.value = info.version
    secureStorage.value = info.secureStorage
    configDir.value = info.configDir
    currentWorkspaceId.value = info.currentWorkspaceId || ''
    initSession({ lastDoc: info.lastDoc, treeExpanded: info.treeExpanded })
  }

  async function load() {
    try {
      let info = await api.settings.get()
      const legacy = collectLegacyState()
      const hasLegacy = Object.keys(legacy).length > 0
      // Only a client that actually still holds old values triggers the
      // one-time copy, so a fresh browser opening first cannot consume the
      // migration before the desktop build has moved its own state.
      if (!info.uiMigrated && hasLegacy) {
        try {
          await api.settings.migrateUIState(legacy)
          info = await api.settings.get()
        } catch (err) {
          console.warn('migrate ui state failed', err)
        }
      }
      applyInfo(info)
      if (info.uiMigrated || !hasLegacy) clearLegacyKeys()
    } catch (err) {
      console.warn('load settings failed', err)
    }
    applyTheme()
  }

  function applySettings(next: Settings) {
    theme.value = next.theme
    fontSize.value = next.fontSize
    fontFamily.value = next.fontFamily
    autoSaveMs.value = next.autoSaveMs
    defaultBranch.value = next.defaultBranch
    previewTheme.value = next.previewTheme || 'github'
    codeTheme.value = next.codeTheme || 'github'
    showAssetsDir.value = next.showAssetsDir === true
    showLineNumbers.value = next.showLineNumbers === true
    applyTheme()
  }

  async function saveSettings(patch: Partial<Settings>) {
    const next: Settings = {
      theme: patch.theme ?? theme.value,
      fontSize: patch.fontSize ?? fontSize.value,
      fontFamily: patch.fontFamily ?? fontFamily.value,
      autoSaveMs: patch.autoSaveMs ?? autoSaveMs.value,
      defaultBranch: patch.defaultBranch ?? defaultBranch.value,
      previewTheme: patch.previewTheme ?? previewTheme.value,
      codeTheme: patch.codeTheme ?? codeTheme.value,
      showAssetsDir: patch.showAssetsDir ?? showAssetsDir.value,
      showLineNumbers: patch.showLineNumbers ?? showLineNumbers.value
    }
    applySettings(next)
    try {
      await api.settings.save(next)
    } catch (err) {
      toastError(err)
    }
  }

  function setTheme(next: 'system' | 'light' | 'dark') {
    void saveSettings({ theme: next })
  }

  function toggleTheme() {
    setTheme(effectiveTheme.value === 'dark' ? 'light' : 'dark')
  }

  function openPalette(open = true) {
    paletteOpen.value = open
  }

  /** Opens the search dialog, optionally on a given tab and refocusing it. */
  function openSearch(open = true, tab?: SearchTab) {
    if (!open) {
      searchOpen.value = false
      return
    }
    if (tab) searchTab.value = tab
    searchOpen.value = true
    searchFocus.value += 1
  }

  function setSearchTab(tab: SearchTab) {
    searchTab.value = tab
    searchFocus.value += 1
  }

  /** Asks the editor pane to select the next / previous match. */
  function requestFindStep(direction: 'next' | 'previous') {
    findStepDir.value = direction
    findStep.value += 1
  }

  /** Asks the editor pane to tally matches without moving the selection. */
  function requestFindCount() {
    findCounted.value = true
    findCount.value += 1
  }

  /** Clears the in-note find session (the dialog stays on its tab). */
  function resetFind() {
    findKeyword.value = ''
    Object.assign(findState, { total: 0, index: 0, line: 0, missed: false })
    findCounted.value = false
  }

  function revealLine(path: string, line: number, keyword = '') {
    pendingReveal.value = { path, line, keyword }
  }

  function clearReveal() {
    pendingReveal.value = null
  }

  return {
    paletteOpen,
    searchOpen,
    searchTab,
    searchFocus,
    findKeyword,
    findOptions,
    findState,
    findStep,
    findStepDir,
    findCount,
    findCounted,
    pendingReveal,
    openPalette,
    openSearch,
    setSearchTab,
    requestFindStep,
    requestFindCount,
    resetFind,
    revealLine,
    clearReveal,
    theme,
    fontSize,
    fontFamily,
    autoSaveMs,
    defaultBranch,
    previewTheme,
    codeTheme,
    showAssetsDir,
    showLineNumbers,
    setPreviewTheme,
    setCodeTheme,
    setShowAssetsDir,
    setShowLineNumbers,
    version,
    secureStorage,
    configDir,
    currentWorkspaceId,
    isMobile,
    effectiveTheme,
    load,
    applyTheme,
    saveSettings,
    setTheme,
    toggleTheme
  }
})
