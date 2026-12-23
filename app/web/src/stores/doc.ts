import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api, ApiError } from '@/api/client'
import type { DocPayload } from '@/api/types'
import { forgetDocPath, lastDocPath, rememberDocPath } from '@/utils/session'
import { toast, toastError, useUiStore } from './ui'
import { useTreeStore } from './tree'
import { useGitStore } from './git'
import { useWorkspaceStore } from './workspace'

export const useDocStore = defineStore('doc', () => {
  const ui = useUiStore()
  const tree = useTreeStore()
  const git = useGitStore()
  const workspace = useWorkspaceStore()

  const current = ref<DocPayload | null>(null)
  const content = ref('')
  const dirty = ref(false)
  const saving = ref(false)
  const lastSavedAt = ref(0)
  const saveError = ref('')
  const wsId = ref('')
  const opening = ref(false)

  let timer: number | undefined

  /** Workspace that writes belong to; the editor is not always holding a doc. */
  function ws(): string {
    return wsId.value || workspace.currentId
  }

  const saveLabel = computed(() => {
    if (saveError.value) return `保存失败·${saveError.value}`
    if (saving.value) return '保存中…'
    if (lastSavedAt.value) {
      const d = new Date(lastSavedAt.value)
      const hh = String(d.getHours()).padStart(2, '0')
      const mm = String(d.getMinutes()).padStart(2, '0')
      return `已保存 ${hh}:${mm}`
    }
    return dirty.value ? '未保存' : ''
  })

  function clearTimer() {
    if (timer) {
      window.clearTimeout(timer)
      timer = undefined
    }
  }

  function schedule() {
    clearTimer()
    timer = window.setTimeout(() => {
      void saveNow()
    }, ui.autoSaveMs)
  }

  /**
   * Returns false when the file could not be read, so a startup restore can
   * fall back to the default note instead of leaving the editor empty.
   */
  async function open(workspaceId: string, path: string, force = false): Promise<boolean> {
    if (!force && current.value?.path === path && wsId.value === workspaceId) return true
    await flush()
    opening.value = true
    try {
      const payload = await api.doc.read(workspaceId, path)
      wsId.value = workspaceId
      current.value = payload
      content.value = payload.content
      dirty.value = false
      saveError.value = ''
      lastSavedAt.value = 0
      tree.select(path)
      rememberDocPath(workspaceId, path)
      return true
    } catch (err) {
      toastError(err)
      return false
    } finally {
      opening.value = false
    }
  }

  /**
   * The backend reports `doc:changed` when a file is rewritten outside the
   * editor (pull merge, restore, ...). If it is the open doc, reload it so the
   * editor buffer never diverges from disk — otherwise the next save would
   * silently overwrite the fresh remote version. With `discard` the unsaved
   * buffer is dropped instead of guarded (used by "覆盖本地文件").
   */
  async function reloadIfCurrent(path: string, discard = false) {
    if (!current.value || current.value.path !== path || !wsId.value) return
    if (dirty.value && !discard) {
      toast('warning', `「${current.value.title}」已被同步更新，本地还有未保存修改；请先处理再保存，否则会覆盖远端内容`)
      return
    }
    clearTimer()
    const wid = wsId.value
    opening.value = true
    try {
      const payload = await api.doc.read(wid, path)
      if (current.value?.path === path) {
        current.value = payload
        content.value = payload.content
        dirty.value = false
        saveError.value = ''
        lastSavedAt.value = 0
      }
    } catch {
      /* non critical: next open shows fresh content */
    } finally {
      opening.value = false
    }
  }

  function setContent(next: string) {
    if (!current.value) return
    // Programmatic reloads bounce back through the editor's v-model; treating
    // an identical value as an edit would schedule a pointless autosave.
    if (next === content.value) return
    content.value = next
    dirty.value = true
    saveError.value = ''
    schedule()
  }

  /**
   * `force` writes the file even when nothing changed, so an explicit save
   * click always produces a visible result (fresh timestamp) instead of doing
   * nothing at all.
   */
  async function saveNow(force = false): Promise<boolean> {
    clearTimer()
    if (!current.value || !ws()) return true
    if (!dirty.value && !force) return true
    if (saving.value) {
      schedule()
      return true
    }
    saving.value = true
    const snapshot = content.value
    const targetPath = current.value.path
    try {
      const res = await api.doc.save(ws(), targetPath, snapshot)
      lastSavedAt.value = Date.now()
      saveError.value = ''
      if (current.value?.path === targetPath) {
        current.value.mtime = res.mtime
        if (content.value === snapshot) dirty.value = false
      }
      void git.refreshQuiet(ws())
      void tree.refresh(ws())
      return true
    } catch (err) {
      const message = err instanceof ApiError ? err.message : '请检查文件权限'
      saveError.value = message
      toast('negative', `保存失败：${message}`)
      return false
    } finally {
      saving.value = false
      if (dirty.value && !saveError.value) schedule()
    }
  }

  async function flush() {
    clearTimer()
    if (dirty.value) {
      await saveNow()
    }
  }

  async function create(dir: string, title: string): Promise<boolean> {
    const id = ws()
    if (!id) return false
    await flush()
    try {
      const res = await api.doc.create(id, dir, title, '')
      await tree.refresh(id)
      tree.expand(dir)
      await open(id, res.path, true)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  async function rename(path: string, newTitle: string): Promise<boolean> {
    const id = ws()
    if (!id) return false
    await flush()
    try {
      const res = await api.doc.rename(id, path, newTitle)
      await tree.refresh(id)
      if (lastDocPath(id) === path) rememberDocPath(id, res.path)
      if (current.value?.path === path) {
        await open(id, res.path, true)
      }
      tree.select(res.path)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  async function remove(path: string): Promise<boolean> {
    const id = ws()
    if (!id) return false
    await flush()
    try {
      await api.doc.remove(id, path)
      forgetDocPath(id, path)
      if (current.value?.path === path) {
        current.value = null
        content.value = ''
        dirty.value = false
      }
      clearTimer()
      await tree.refresh(id)
      void git.refreshQuiet(id)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  async function move(fromPath: string, toDir: string): Promise<boolean> {
    const id = ws()
    if (!id) return false
    await flush()
    try {
      const res = await api.doc.move(id, fromPath, toDir)
      await tree.refresh(id)
      tree.select(res.path)
      if (lastDocPath(id) === fromPath) rememberDocPath(id, res.path)
      if (current.value?.path === fromPath) {
        current.value.path = res.path
      }
      void git.refreshQuiet(id)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  /** Discards local edits of the open note and reloads the committed version. */
  async function restoreToGit(): Promise<boolean> {
    const id = ws()
    const target = current.value?.path
    if (!id || !target) return false
    clearTimer()
    try {
      await api.git.restore(id, target)
      await open(id, target, true)
      lastSavedAt.value = Date.now()
      void git.refreshQuiet(id)
      void tree.refresh(id)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  function close() {
    clearTimer()
    current.value = null
    content.value = ''
    dirty.value = false
    saveError.value = ''
    lastSavedAt.value = 0
  }

  /** Called when a workspace opens, before any document is loaded. */
  function bind(workspaceId: string) {
    wsId.value = workspaceId
  }

  function reset() {
    close()
    wsId.value = ''
  }

  return {
    current,
    content,
    dirty,
    saving,
    opening,
    lastSavedAt,
    saveError,
    saveLabel,
    open,
    reloadIfCurrent,
    setContent,
    saveNow,
    flush,
    create,
    rename,
    remove,
    move,
    restoreToGit,
    close,
    bind,
    reset
  }
})
