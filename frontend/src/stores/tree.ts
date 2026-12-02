import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { TreeNode } from '@/api/types'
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

  async function refresh(wsId: string) {
    if (!wsId) {
      tree.value = null
      return
    }
    loading.value = true
    try {
      tree.value = await api.tree.get(wsId)
      lastWsId.value = wsId
      if (expandedKeys.value.length === 0 && tree.value?.children?.length) {
        expandedKeys.value = tree.value.children.filter((c) => c.type === 'dir').map((c) => c.path)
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
    expandedKeys.value = []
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
