<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronRight, Copy, FilePlus2, FileText, Folder, FolderOpen, FolderPlus, Image, MoreHorizontal, Pencil, RefreshCw, Trash2, Move } from 'lucide-vue-next'
import type { TreeNode } from '@/api/types'
import { api } from '@/api/client'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useDocStore } from '@/stores/doc'
import { useTreeStore } from '@/stores/tree'
import { useWorkspaceStore } from '@/stores/workspace'

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'new-doc', dir: string): void
  (e: 'new-dir', parent: string): void
  (e: 'rename', node: TreeNode): void
  (e: 'delete', node: TreeNode): void
  (e: 'move-request', node: TreeNode): void
  (e: 'resolve-conflict', path: string): void
  (e: 'open-image', node: TreeNode): void
}>()

const doc = useDocStore()
const tree = useTreeStore()
const workspace = useWorkspaceStore()
const ui = useUiStore()

interface TreeItem {
  path: string
  label: string
  type: 'file' | 'dir'
  isDir: boolean
  raw: TreeNode
  gitState: string
  children?: TreeItem[]
}

function toItems(node: TreeNode): TreeItem {
  return {
    path: node.path,
    label: node.name,
    type: node.type,
    isDir: node.type === 'dir',
    raw: node,
    gitState: node.gitState,
    children: node.children?.map(toItems)
  }
}

const items = computed<TreeItem[]>(() => {
  const children = tree.tree?.children || []
  // assets/ only holds uploaded pictures; hide it unless the reader opts in
  // through the settings switch.
  const visible = ui.showAssetsDir
    ? children
    : children.filter((node) => !(node.type === 'dir' && node.name === 'assets'))
  return visible.map(toItems)
})
// Folders alone still deserve a tree; the empty card is only for a bare workspace.
const hasNodes = computed(() => items.value.length > 0)

const selected = computed({
  get: () => tree.selected,
  set: (value: string) => {
    tree.selected = value
  }
})

const expanded = computed({
  get: () => tree.expandedKeys,
  set: (value: string[]) => {
    tree.expandedKeys = value
  }
})

function toggle(path: string) {
  const next = new Set(expanded.value)
  if (next.has(path)) next.delete(path)
  else next.add(path)
  expanded.value = Array.from(next)
}

/** Folders expand on click, notes open in the editor. */
function onNodeClick(node: TreeItem) {
  if (node.type === 'dir') {
    toggle(node.path)
    tree.selected = node.path
    return
  }
  onSelect(node.path)
}

function onSelect(path: string) {
  if (!path || !workspace.currentId) return
  const node = tree.findNode(path)
  if (!node || node.type !== 'file') return
  if (!node.path.toLowerCase().endsWith('.md')) {
    // Pictures under assets/ open in the viewer instead of the editor.
    emit('open-image', node)
    return
  }
  void doc.open(workspace.currentId, path)
}

/* ------------------------------ drag & drop ------------------------------ */
const dragging = ref<TreeItem | null>(null)
const dragOver = ref('')

function onDragStart(event: DragEvent, node: TreeItem) {
  if (node.type !== 'file') return
  dragging.value = node
  event.dataTransfer?.setData('text/plain', node.path)
  if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move'
}

function onDragOver(event: DragEvent, node: TreeItem) {
  if (node.type !== 'dir' || !dragging.value) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  dragOver.value = node.path
}

function onDragLeave(node: TreeItem) {
  if (dragOver.value === node.path) dragOver.value = ''
}

async function onDrop(event: DragEvent, node: TreeItem) {
  event.preventDefault()
  dragOver.value = ''
  const source = dragging.value
  dragging.value = null
  if (!source || node.type !== 'dir') return
  if (tree.parentOf(source.path) === node.path) return
  await doc.move(source.path, node.path)
}

function onDragEnd() {
  dragging.value = null
  dragOver.value = ''
}

/* ------------------------------ context menu ------------------------------ */
const menuOpen = ref(false)
const anchorEl = ref<HTMLElement | null>(null)
const menuNode = ref<TreeItem | null>(null)

function openMenu(event: MouseEvent, node: TreeItem) {
  menuNode.value = node
  anchorEl.value = event.currentTarget as HTMLElement
  menuOpen.value = true
}

let pressTimer: number | undefined
function onTouchStart(event: TouchEvent, node: TreeItem) {
  const target = event.currentTarget as HTMLElement
  pressTimer = window.setTimeout(() => {
    menuNode.value = node
    anchorEl.value = target
    menuOpen.value = true
  }, 480)
}

function onTouchEnd() {
  if (pressTimer) {
    window.clearTimeout(pressTimer)
    pressTimer = undefined
  }
}

function targetDir(): string {
  const node = menuNode.value
  if (!node) return ''
  const dir = node.type === 'dir' ? node.path : menuIsNote.value ? tree.parentOf(node.path) : ''
  // assets/ only holds pictures; notes created there would not be listed.
  return dir === 'assets' || dir.startsWith('assets/') ? '' : dir
}

function copyPath() {
  if (!menuNode.value) return
  void navigator.clipboard.writeText(menuNode.value.path)
  toast('info', '路径已复制')
}

/** Opens Windows Explorer on the note / folder (a note gets highlighted). */
function revealInExplorer() {
  const node = menuNode.value
  const wsId = workspace.currentId
  if (!node || !wsId) return
  api.window.reveal(wsId, node.path).catch(toastError)
}

function openConflict() {
  const node = menuNode.value
  if (!node) return
  emit('resolve-conflict', node.path)
}

/** Only markdown notes can be renamed / moved by the document service. */
const menuIsNote = computed(() => (menuNode.value?.path || '').toLowerCase().endsWith('.md'))

/* Brief spin so a successful refresh is visibly acknowledged. */
const refreshing = ref(false)
function onRefresh() {
  emit('refresh')
  refreshing.value = false
  requestAnimationFrame(() => {
    refreshing.value = true
    window.setTimeout(() => (refreshing.value = false), 700)
  })
}
</script>

<template>
  <div class="tree-header pane-header">
    <span class="pane-title">文章</span>
    <span class="muted tree-count">{{ tree.allFiles.length }}</span>
    <div class="topbar-spacer" />
    <button
      class="icon-btn"
      :class="{ 'is-spinning': refreshing }"
      aria-label="刷新文件与 Git 状态"
      title="刷新文件与 Git 状态"
      @click="onRefresh"
    >
      <RefreshCw :size="15" />
    </button>
    <button class="icon-btn" aria-label="新建文章" title="新建文章" @click="emit('new-doc', '')">
      <FilePlus2 :size="16" />
    </button>
    <button class="icon-btn" aria-label="新建目录" title="新建目录" @click="emit('new-dir', '')">
      <FolderPlus :size="16" />
    </button>
  </div>

  <div class="tree-scroll">
    <div v-if="!hasNodes" class="empty-card" style="padding: 28px 10px">
      <div class="empty-icon"><FileText :size="22" /></div>
      <div class="empty-title">还没有文章</div>
      <div class="empty-text">还没有文章。在编辑区点「新建文章」，或右键任意文件夹新建。</div>
    </div>

    <q-tree
      v-else
      v-model:expanded="expanded"
      v-model:selected="selected"
      :nodes="items"
      node-key="path"
      no-connectors
      no-selection-unselection
      :selected-color="'primary'"
      class="file-tree"
      @update:selected="onSelect"
    >
      <template #default-header="{ node }">
        <div
          class="tree-node"
          :class="{
            'is-selected': tree.selected === node.path,
            'drop-target': dragOver === node.path,
            'is-dragging': dragging?.path === node.path
          }"
          :draggable="!node.isDir"
          :title="node.path"
          @contextmenu.prevent="openMenu($event, node)"
          @touchstart.passive="onTouchStart($event, node)"
          @touchend="onTouchEnd"
          @touchmove="onTouchEnd"
          @dragstart="onDragStart($event, node)"
          @dragover="onDragOver($event, node)"
          @dragleave="onDragLeave(node)"
          @drop="onDrop($event, node)"
          @dragend="onDragEnd"
          @click="onNodeClick(node)"
        >
          <button
            v-if="node.isDir"
            class="tree-caret"
            :class="{ 'tree-caret--open': expanded.includes(node.path) }"
            :aria-label="expanded.includes(node.path) ? '折叠目录' : '展开目录'"
            @click.stop="toggle(node.path)"
          >
            <ChevronRight :size="12" />
          </button>
          <span v-else class="tree-caret" />
          <component
            :is="
              node.isDir
                ? expanded.includes(node.path)
                  ? FolderOpen
                  : Folder
                : node.path.toLowerCase().endsWith('.md')
                  ? FileText
                  : Image
            "
            :size="15"
            class="tree-icon"
          />
          <span class="tree-label">{{ node.label }}</span>
          <span
            v-if="node.gitState === 'modified'"
            class="tree-flag tree-flag--modified"
            title="有未提交的修改"
          />
          <span
            v-else-if="node.gitState === 'untracked'"
            class="tree-flag tree-flag--untracked"
            title="未跟踪"
          />
          <span
            v-else-if="node.gitState === 'conflict'"
            class="tree-flag tree-flag--conflict"
            title="存在冲突"
          />
          <button
            class="icon-btn tree-more"
            aria-label="更多操作"
            @click.stop="openMenu($event, node)"
          >
            <MoreHorizontal :size="14" />
          </button>
        </div>
      </template>
    </q-tree>
  </div>

  <q-menu v-model="menuOpen" no-parent-event :target="anchorEl || undefined" class="context-menu">
    <q-list class="app-menu" style="width: 196px">
      <q-item v-close-popup clickable @click="emit('new-doc', targetDir())">
        <q-item-section class="menu-item"><FilePlus2 :size="15" /> 在此新建文章</q-item-section>
      </q-item>
      <q-item v-close-popup clickable @click="emit('new-dir', targetDir())">
        <q-item-section class="menu-item"><FolderPlus :size="15" /> 新建子目录</q-item-section>
      </q-item>
      <q-separator spaced />
      <q-item v-if="menuNode?.type === 'file' && !menuIsNote" v-close-popup clickable @click="emit('open-image', menuNode!.raw)">
        <q-item-section class="menu-item"><Image :size="15" /> 查看图片</q-item-section>
      </q-item>
      <q-item v-if="menuIsNote" v-close-popup clickable @click="emit('move-request', menuNode!.raw)">
        <q-item-section class="menu-item"><Move :size="15" /> 移动到…</q-item-section>
      </q-item>
      <q-item v-if="menuIsNote" v-close-popup clickable @click="emit('rename', menuNode!.raw)">
        <q-item-section class="menu-item"><Pencil :size="15" /> 重命名</q-item-section>
      </q-item>
      <q-item v-close-popup clickable @click="copyPath">
        <q-item-section class="menu-item"><Copy :size="15" /> 复制路径</q-item-section>
      </q-item>
      <q-item v-close-popup clickable @click="revealInExplorer">
        <q-item-section class="menu-item"><FolderOpen :size="15" /> 在文件中打开</q-item-section>
      </q-item>
      <q-item
        v-if="menuNode?.gitState === 'conflict'"
        v-close-popup
        clickable
        @click="openConflict"
      >
        <q-item-section class="menu-item text-negative">处理冲突</q-item-section>
      </q-item>
      <q-separator spaced />
      <q-item v-close-popup clickable @click="emit('delete', menuNode!.raw)">
        <q-item-section class="menu-item menu-item--danger"><Trash2 :size="15" /> 删除</q-item-section>
      </q-item>
    </q-list>
  </q-menu>
</template>

<style scoped>
.tree-count {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--surface-2);
}
.is-spinning svg {
  animation: tree-refresh-spin 0.7s ease;
}
@keyframes tree-refresh-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
/* Pinned to the row edge instead of following the label: a row whose name ends
   early used to leave its ellipsis in the middle, so the buttons never lined
   up. The row reserves 34px of right padding for this lane. */
.tree-more {
  position: absolute;
  right: 6px;
  top: 50%;
  transform: translateY(-50%);
  width: 24px;
  height: 24px;
  opacity: 0;
}
.tree-node:hover .tree-more {
  opacity: 1;
}
.file-tree {
  background: transparent;
  color: var(--text);
}
.file-tree :deep(.q-tree__node-header) {
  padding: 0;
}
/* QTree would render an icon-font arrow; we draw our own Lucide caret instead. */
.file-tree :deep(.q-tree__arrow) {
  display: none;
}
.file-tree :deep(.q-tree__children) {
  padding-left: 14px;
}
.context-menu {
  border-radius: 12px;
}
@media (max-width: 767px) {
  .tree-more {
    opacity: 0.6;
  }
}
</style>
