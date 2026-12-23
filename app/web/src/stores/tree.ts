import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { TreeNode } from '@/api/types'
import { expandedDirs, rememberExpandedDirs } from '@/utils/session'
import { toastError } from './ui'

export interface FlatFile {
  path: string
  title: string
  gitState: string
}

export const useTreeStore = defineStore('tree', () => {
  const tree = ref<TreeNode | null>(null)
  const expandedKeys = ref<string[]>([])
  const selected = ref('')
  const loading = ref(false)
  const lastWsId = ref('')
  // Which workspace `expandedKeys` currently belongs to; empty until a tree is
  // loaded (or after reset), which is when the saved state is read back.
  const expandedWs = ref('')

  const allFiles = computed<FlatFile[]>(() => {
    const out: FlatFile[] = []
    const walk = (node: TreeNode) => {
      if (node.type === 'file') {
        // Only markdown notes are documents; assets stay browsable but read only.
        if (node.path.toLowerCase().endsWith('.md')) {
          out.push({ path: node.path, title: node.name, gitState: node.gitState })
        }
        return
      }
      node.children?.forEach(walk)
    }
    if (tree.value) walk(tree.value)
    return out
  })

  const dirPaths = computed<string[]>(() => {
    const out: string[] = []
    const walk = (node: TreeNode) => {
      if (node.type !== 'dir') return
      if (node.path) out.push(node.path)
      node.children?.forEach(walk)
    }
    if (tree.value) walk(tree.value)
    return out
  })

  const conflictPaths = computed(() =>
    allFiles.value.filter((f) => f.gitState === 'conflict').map((f) => f.path)
  )

  function collectDirs(node: TreeNode | null): Set<string> {
    const out = new Set<string>()
    const walk = (n: TreeNode) => {
      if (n.type !== 'dir') return
      if (n.path) out.add(n.path)
      n.children?.forEach(walk)
    }
    if (node) walk(node)
    return out
  }

  function defaultExpanded(node: TreeNode | null): string[] {
    return (node?.children || []).filter((c) => c.type === 'dir').map((c) => c.path)
  }

  watch(
    expandedKeys,
    (keys) => {
      // Saving is skipped while resetting: expandedWs is cleared first so the
      // remembered state survives the in-memory clear.
      if (expandedWs.value) rememberExpandedDirs(expandedWs.value, keys)
    },
    // Sync flush so a collapse/expand is written to storage right away instead
    // of waiting for the next tick (the window may be closed immediately).
    { deep: true, flush: 'sync' }
  )

  async function refresh(wsId: string) {
    if (!wsId) {
      tree.value = null
      return
    }
    loading.value = true
    try {
      const loaded = await api.tree.get(wsId)
      tree.value = loaded
      lastWsId.value = wsId
      if (expandedWs.value !== wsId) {
        // First load for this workspace: restore the folders the reader left
        // open. Workspaces without a record start with top-level folders open.
        const dirs = collectDirs(loaded)
        const saved = expandedDirs(wsId)
        const restored = saved ? saved.filter((p) => dirs.has(p)) : defaultExpanded(loaded)
        expandedWs.value = wsId
        expandedKeys.value = restored
        // A folder renamed or removed elsewhere should not linger in storage.
        if (saved && restored.length !== saved.length) rememberExpandedDirs(wsId, restored)
      }
    } catch (err) {
      toastError(err)
    } finally {
      loading.value = false
    }
  }

  function findNode(path: string): TreeNode | null {
    if (!tree.value) return null
    let found: TreeNode | null = null
    const walk = (node: TreeNode) => {
      if (found) return
      if (node.path === path) {
        found = node
        return
      }
      node.children?.forEach(walk)
    }
    walk(tree.value)
    return found
  }

  function parentOf(path: string): string {
    const idx = path.lastIndexOf('/')
    return idx < 0 ? '' : path.slice(0, idx)
  }

  function expand(path: string) {
    if (path && !expandedKeys.value.includes(path)) {
      expandedKeys.value = [...expandedKeys.value, path]
    }
  }

  function select(path: string) {
    selected.value = path
    const dir = parentOf(path)
    const parts = dir ? dir.split('/') : []
    const toExpand: string[] = []
    let acc = ''
    for (const part of parts) {
      acc = acc ? `${acc}/${part}` : part
      toExpand.push(acc)
    }
    if (toExpand.length) {
      expandedKeys.value = Array.from(new Set([...expandedKeys.value, ...toExpand]))
    }
  }

  function reset() {
    tree.value = null
    selected.value = ''
    // Detach first so clearing expandedKeys does not overwrite the remembered
    // expansion of the workspace being left.
    expandedWs.value = ''
    expandedKeys.value = []
    lastWsId.value = ''
  }

  return {
    tree,
    expandedKeys,
    selected,
    loading,
    allFiles,
    dirPaths,
    conflictPaths,
    refresh,
    findNode,
    parentOf,
    expand,
    select,
    reset
  }
})
