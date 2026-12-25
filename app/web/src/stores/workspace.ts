import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { Workspace } from '@/api/types'
import { toast, toastError, useUiStore } from './ui'
import { isAndroid } from '@/utils/platform'
import { forgetDocPath, forgetExpandedDirs } from '@/utils/session'

export const useWorkspaceStore = defineStore('workspace', () => {
  const ui = useUiStore()
  const list = ref<Workspace[]>([])
  const currentId = ref('')
  const loading = ref(false)
  const booted = ref(false)

  const current = computed<Workspace | null>(
    () => list.value.find((w) => w.id === currentId.value) || null
  )
  const hasRemote = computed(() => Boolean(current.value?.git))
  const recent = computed(() =>
    [...list.value].sort((a, b) => b.lastOpenAt - a.lastOpenAt).slice(0, 5)
  )

  async function loadAll() {
    loading.value = true
    try {
      const items = await api.workspace.list()
      list.value = items || []
      // The backend owns the current workspace id (config.json), so the
      // desktop build and every browser reopen the same folder.
      const preferred = currentId.value || ui.currentWorkspaceId
      const next = list.value.find((w) => w.id === preferred)?.id || list.value[0]?.id || ''
      if (next && next !== ui.currentWorkspaceId) {
        try {
          await api.workspace.setCurrent(next)
        } catch {
          /* selection still works locally; the next switch retries */
        }
      }
      currentId.value = next
      ui.currentWorkspaceId = next
    } catch (err) {
      toastError(err)
    } finally {
      loading.value = false
      booted.value = true
    }
  }

  async function activate(id: string) {
    if (!id) return
    try {
      await api.workspace.setCurrent(id)
      currentId.value = id
      ui.currentWorkspaceId = id
      await loadAll()
    } catch (err) {
      toastError(err)
    }
  }

  async function createLocal(path?: string) {
    let target = path || ''
    loading.value = true
    try {
      if (!target) {
        if (isAndroid) {
          // Phones use one fixed notes folder instead of a picker: a SAF grant
          // cannot be used by plain file APIs or by git. The folder belongs to
          // the app, so it is created without asking for any permission.
          target = await api.workspace.defaultRoot()
        } else {
          target = await api.workspace.pickFolder()
        }
      }
      if (!target) {
        return null
      }
      const ws = await api.workspace.createLocal(target)
      currentId.value = ws.id
      ui.currentWorkspaceId = ws.id
      await loadAll()
      // No toast on success: opening a folder already shows its notes, and a
      // "已打开" popup over the editor is noise the reader has to dismiss.
      return ws
    } catch (err) {
      toastError(err)
      return null
    } finally {
      loading.value = false
    }
  }

  async function clone(url: string, destDir = '', branch = '') {
    loading.value = true
    try {
      const ws = await api.workspace.clone(url, destDir, branch || ui.defaultBranch)
      currentId.value = ws.id
      ui.currentWorkspaceId = ws.id
      await loadAll()
      toast('positive', `已克隆「${ws.name}」`)
      return ws
    } catch (err) {
      toastError(err)
      return null
    } finally {
      loading.value = false
    }
  }

  async function remove(id: string) {
    try {
      await api.workspace.remove(id)
      forgetDocPath(id)
      forgetExpandedDirs(id)
      if (currentId.value === id) {
        currentId.value = ''
        ui.currentWorkspaceId = ''
      }
      await loadAll()
      toast('info', '已从列表移除，本地文件未删除')
    } catch (err) {
      toastError(err)
    }
  }

  async function refresh() {
    await loadAll()
  }

  function defaultRoot() {
    return api.workspace.defaultRoot()
  }

  return {
    list,
    currentId,
    current,
    hasRemote,
    recent,
    loading,
    booted,
    loadAll,
    activate,
    createLocal,
    clone,
    remove,
    refresh,
    defaultRoot
  }
})
