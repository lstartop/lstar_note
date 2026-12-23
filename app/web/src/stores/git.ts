import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { ConflictDetail, GitStatus } from '@/api/types'
import { toast, toastError } from './ui'
import { useTreeStore } from './tree'
import { offerFolderRepair } from '@/utils/folderRepair'

export const useGitStore = defineStore('git', () => {
  const tree = useTreeStore()
  const status = ref<GitStatus | null>(null)
  const busy = ref(false)
  const phase = ref('')
  const percent = ref(0)
  const offline = ref(!navigator.onLine)
  const loading = ref(false)

  const hasRemote = computed(() => Boolean(status.value?.hasRemote))
  const hasConflicts = computed(() => (status.value?.conflicts?.length || 0) > 0)
  const pendingCount = computed(() => status.value?.changes?.length || 0)
  const canSync = computed(() => hasRemote.value && !offline.value && !hasConflicts.value)

  async function refresh(wsId: string) {
    if (!wsId) {
      status.value = null
      return
    }
    loading.value = true
    try {
      status.value = await api.git.status(wsId)
    } catch (err) {
      toastError(err)
    } finally {
      loading.value = false
    }
  }

  async function refreshQuiet(wsId: string) {
    if (!wsId) return
    try {
      status.value = await api.git.status(wsId)
    } catch {
      /* silent: badges are non critical */
    }
  }

  /**
   * Refreshes everything a sync can change: the status (badges, ahead/behind)
   * and the file tree (the red dots are per-file git states). Every pull, push
   * and reset goes through here, so no caller can leave the sidebar showing the
   * state from before the sync and make the reader tap refresh by hand.
   */
  async function settle(wsId: string) {
    if (!wsId) return
    await Promise.all([refreshQuiet(wsId), tree.refresh(wsId)])
  }

  async function fetch(wsId: string, silent = false) {
    if (!wsId) return
    try {
      await api.git.fetch(wsId)
      await refreshQuiet(wsId)
    } catch (err) {
      if (!silent) toastError(err)
    }
  }

  async function pull(
    wsId: string,
    preCommit = false,
    autoResolve: 'local' | 'remote' = 'local',
    allowRepair = true
  ) {
    busy.value = true
    phase.value = 'merging'
    try {
      const res = await api.git.pull(wsId, preCommit, autoResolve)
      await settle(wsId)
      if (res.conflicts.length) {
        toast('warning', `发现 ${res.conflicts.length} 个冲突，请处理后再推送`)
      } else if (res.pushError) {
        // The files did come down, so the pull itself worked; the local commit
        // is what stayed behind. Saying so beats a green "已更新" that hides it.
        toast('warning', `已拉取，但本地改动没有提交到云端：${res.pushError}`)
      } else if (res.pushed) {
        toast('positive', res.updated.length ? `已提交并推送，同时更新 ${res.updated.length} 个文件` : '已提交并推送')
      } else if (res.updated.length) {
        toast('positive', `已更新 ${res.updated.length} 个文件`)
      } else {
        toast('info', '已经是最新版本')
      }
      return res
    } catch (err) {
      // A folder holding notes this build cannot overwrite is repaired by
      // emptying it (the old tree is kept aside) and pulling the copies down
      // again; retrying without that only repeats the same error.
      if (allowRepair && (await offerFolderRepair(err, wsId))) {
        return pull(wsId, preCommit, autoResolve, false)
      }
      toastError(err)
      return null
    } finally {
      busy.value = false
      phase.value = ''
      percent.value = 0
    }
  }

  /** Discard uncommitted local edits and rewrite the tree to the remote head. */
  async function resetRemote(wsId: string) {
    busy.value = true
    phase.value = 'merging'
    try {
      const res = await api.git.resetToRemote(wsId)
      await settle(wsId)
      toast('positive', '已覆盖为云端版本')
      return res
    } catch (err) {
      toastError(err)
      return null
    } finally {
      busy.value = false
      phase.value = ''
      percent.value = 0
    }
  }

  async function push(wsId: string, allowRepair = true) {
    busy.value = true
    phase.value = 'pushing'
    try {
      const res = await api.git.push(wsId)
      await settle(wsId)
      toast('positive', res.files.length ? `推送成功：${res.message.split('\n')[0]}` : '推送成功')
      return res
    } catch (err) {
      if (allowRepair && (await offerFolderRepair(err, wsId))) {
        return push(wsId, false)
      }
      toastError(err)
      return null
    } finally {
      busy.value = false
      phase.value = ''
      percent.value = 0
    }
  }

  async function previewMessage(wsId: string): Promise<string> {
    try {
      const res = await api.git.previewMessage(wsId)
      return res.message
    } catch {
      return ''
    }
  }

  async function resolveConflict(wsId: string, path: string, strategy: 'local' | 'remote') {
    try {
      await api.git.resolveConflict(wsId, path, strategy)
      await settle(wsId)
      toast('positive', strategy === 'local' ? '已保留本地版本' : '已采用远端版本')
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  async function conflictDetail(wsId: string, path: string): Promise<ConflictDetail | null> {
    try {
      return await api.git.conflictDetail(wsId, path)
    } catch (err) {
      toastError(err)
      return null
    }
  }

  async function branchSet(wsId: string, branch: string) {
    try {
      await api.git.branchSet(wsId, branch)
      await settle(wsId)
      toast('positive', `已切换到 ${branch}`)
      return true
    } catch (err) {
      toastError(err)
      return false
    }
  }

  function setProgress(nextPhase: string, nextPercent: number) {
    phase.value = nextPhase
    percent.value = nextPercent
  }

  function watchNetwork() {
    window.addEventListener('online', () => {
      offline.value = false
    })
    window.addEventListener('offline', () => {
      offline.value = true
    })
  }

  return {
    status,
    busy,
    phase,
    percent,
    offline,
    loading,
    hasRemote,
    hasConflicts,
    pendingCount,
    canSync,
    refresh,
    refreshQuiet,
    fetch,
    pull,
    resetRemote,
    push,
    previewMessage,
    resolveConflict,
    conflictDetail,
    branchSet,
    setProgress,
    watchNetwork
  }
})
