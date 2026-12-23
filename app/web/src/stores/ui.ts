import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { Dark, LocalStorage } from 'quasar'
import { useMediaQuery, usePreferredDark } from '@vueuse/core'
import { api, ApiError } from '@/api/client'
import type { Settings } from '@/api/types'
import { applyCodeTheme } from '@/editor'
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

export const useUiStore = defineStore('ui', () => {
  const theme = ref<'system' | 'light' | 'dark'>(
    (LocalStorage.getItem('mdgn.theme') as 'system' | 'light' | 'dark') || 'system'
  )
  const fontSize = ref(Number(LocalStorage.getItem('mdgn.fontSize')) || 15)
  const fontFamily = ref(String(LocalStorage.getItem('mdgn.fontFamily') || 'JetBrains Mono, Consolas, monospace'))
  const autoSaveMs = ref(Number(LocalStorage.getItem('mdgn.autoSaveMs')) || 1500)
  const defaultBranch = ref(String(LocalStorage.getItem('mdgn.defaultBranch') || 'main'))
  // Display-only preferences live in local storage; the backend settings only
  // cover sync / autosave behaviour.
  const previewTheme = ref(String(LocalStorage.getItem('mdgn.previewTheme') || 'github'))
  const codeTheme = ref(String(LocalStorage.getItem('mdgn.codeTheme') || 'github'))
  // Uploaded pictures live in assets/; the tree hides that folder unless asked.
  const showAssetsDir = ref(LocalStorage.getItem('mdgn.showAssetsDir') === true)
  const version = ref('1.1.0')
  const secureStorage = ref(true)
  const configDir = ref('')

  const paletteOpen = ref(false)
  const searchOpen = ref(false)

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
    previewTheme.value = next
    LocalStorage.set('mdgn.previewTheme', next)
  }

  function setCodeTheme(next: string) {
    codeTheme.value = next
    LocalStorage.set('mdgn.codeTheme', next)
    applyCodeTheme(next, effectiveTheme.value)
  }

  function setShowAssetsDir(next: boolean) {
    showAssetsDir.value = next
    LocalStorage.set('mdgn.showAssetsDir', next)
  }

  async function load() {
    try {
      const info = await api.settings.get()
      applySettings(info.settings)
      version.value = info.version
      secureStorage.value = info.secureStorage
      configDir.value = info.configDir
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
    LocalStorage.set('mdgn.theme', theme.value)
    LocalStorage.set('mdgn.fontSize', fontSize.value)
    LocalStorage.set('mdgn.fontFamily', fontFamily.value)
    LocalStorage.set('mdgn.autoSaveMs', autoSaveMs.value)
    LocalStorage.set('mdgn.defaultBranch', defaultBranch.value)
    applyTheme()
  }

  async function saveSettings(patch: Partial<Settings>) {
    const next: Settings = {
      theme: patch.theme ?? theme.value,
      fontSize: patch.fontSize ?? fontSize.value,
      fontFamily: patch.fontFamily ?? fontFamily.value,
      autoSaveMs: patch.autoSaveMs ?? autoSaveMs.value,
      defaultBranch: patch.defaultBranch ?? defaultBranch.value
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

  function openSearch(open = true) {
    searchOpen.value = open
  }

  return {
    paletteOpen,
    searchOpen,
    openPalette,
    openSearch,
    theme,
    fontSize,
    fontFamily,
    autoSaveMs,
    defaultBranch,
    previewTheme,
    codeTheme,
    showAssetsDir,
    setPreviewTheme,
    setCodeTheme,
    setShowAssetsDir,
    version,
    secureStorage,
    configDir,
    isMobile,
    effectiveTheme,
    load,
    applyTheme,
    saveSettings,
    setTheme,
    toggleTheme
  }
})
