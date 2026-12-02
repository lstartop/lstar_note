import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { LocalStorage } from 'quasar'
import { api } from '@/api/client'
import type { Workspace } from '@/api/types'
import { toast, toastError, useUiStore } from './ui'
import { isAndroid } from '@/utils/platform'
import { canUseSharedStorage } from '@/utils/androidHost'

export const useWorkspaceStore = defineStore('workspace', () => {
  const ui = useUiStore()
  const list = ref<Workspace[]>([])
  const currentId = ref(String(LocalStorage.getItem('mdgn.workspace') || ''))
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
      if (!list.value.some((w) => w.id === currentId.value)) {
        currentId.value = list.value[0]?.id || ''
      }
      if (currentId.value) {
        LocalStorage.set('mdgn.workspace', currentId.value)
      }
      warnIfUnwritable()
    } catch (err) {
      toastError(err)
    } finally {
      loading.value = false
      booted.value = true
    }
  }

  /**
   * Android: the storage permission can be revoked (or lost after a system
   * upgrade), which leaves the notes folder unwritable. Say so once per session
   * up front instead of failing later on a random save.
   */
  let warnedUnwritable = false
  function warnIfUnwritable() {
    if (!isAndroid || warnedUnwritable) return
    const path = current.value?.localPath
    // Every Android workspace lives in Documents/lstarnote now, so the check is
    // purely about the permission, not about which folder was picked.
    if (!path || !path.includes('/Documents/')) return
    if (canUseSharedStorage()) return
    warnedUnwritable = true
    toast('warning', '存储权限已被关闭，笔记可能无法保存；请到「设置 → 笔记位置」重新开启')
  }

  async function activate(id: string) {
    if (!id) return
    try {
      await api.workspace.setCurrent(id)
      currentId.value = id
      LocalStorage.set('mdgn.workspace', id)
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
          // cannot be used by plain file APIs or by git. The backend reports a
          // clear permission error when Documents is not writable yet.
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
      LocalStorage.set('mdgn.workspace', ws.id)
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
      LocalStorage.set('mdgn.workspace', ws.id)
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
      if (currentId.value === id) {
        currentId.value = ''
        LocalStorage.remove('mdgn.workspace')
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
