<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import { ChevronRight, Copy, FilePlus2, FileText, Folder, FolderOpen, FolderPlus, Image, MoreHorizontal, Pencil, RefreshCw, Trash2, Move } from 'lucide-vue-next'
import type { TreeNode } from '@/api/types'
import { api } from '@/api/client'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useDocStore } from '@/stores/doc'
import { useTreeStore } from '@/stores/tree'
import { useWorkspaceStore } from '@/stores/workspace'
import { copyText } from '@/utils/clipboard'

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
/**
 * Pointer-driven drag handles both desktop mice and touch screens: a mouse
 * starts dragging after a short move, a finger after a brief hold (so an
 * ordinary swipe still scrolls the tree). Siblings reorder in place; dropping
 * a note on a folder in another directory still moves it into that folder.
 */
const dragging = ref<TreeNode | null>(null)
type DropPosition = 'before' | 'after' | 'into'
const drop = ref<{ path: string; position: DropPosition } | null>(null)

interface PointerDrag {
  pointerId: number
  source: TreeNode
  startX: number
  startY: number
  active: boolean
  touch: boolean
  timer?: number
}

let pointerDrag: PointerDrag | null = null
let suppressClick = false
let suppressClickTimer = 0

function siblingsOf(dir: string): TreeNode[] {
  if (!tree.tree) return []
  if (!dir) return tree.tree.children || []
  return tree.findNode(dir)?.children || []
}

function updateDrop(clientX: number, clientY: number) {
  const source = dragging.value
  if (!source) return
  const scroller = document.querySelector<HTMLElement>('.tree-scroll')
  if (scroller) {
    const box = scroller.getBoundingClientRect()
    if (clientY < box.top + 34) scroller.scrollTop -= 14
    else if (clientY > box.bottom - 34) scroller.scrollTop += 14
  }
  const row = (document.elementFromPoint(clientX, clientY) as HTMLElement | null)?.closest<HTMLElement>(
    '.tree-node[data-tree-path]'
  )
  const target = row?.dataset.treePath ? tree.findNode(row.dataset.treePath) : null
  if (!row || !target || target.path === source.path) {
    drop.value = null
    return
  }
  const srcParent = tree.parentOf(source.path)
  const tgtParent = tree.parentOf(target.path)
  if (srcParent === tgtParent) {
    const box = row.getBoundingClientRect()
    drop.value = {
      path: target.path,
      position: clientY < box.top + box.height / 2 ? 'before' : 'after'
    }
    return
  }
  if (source.type === 'file' && target.type === 'dir' && srcParent !== target.path) {
    drop.value = { path: target.path, position: 'into' }
    return
  }
  drop.value = null
}

function preventTouchScroll(event: TouchEvent) {
  if (pointerDrag?.active && event.cancelable) event.preventDefault()
}

function onPointerMove(event: PointerEvent) {
  const state = pointerDrag
  if (!state || event.pointerId !== state.pointerId) return
  const dx = Math.abs(event.clientX - state.startX)
  const dy = Math.abs(event.clientY - state.startY)
  if (!state.active) {
    // A finger that starts scrolling leaves the tree alone; a held still
    // finger becomes a drag below.
    if (state.touch) {
      if (Math.max(dx, dy) > 8) stopTracking()
      return
    }
    if (Math.max(dx, dy) <= 5) return
    startDrag()
  }
  if (event.cancelable) event.preventDefault()
  updateDrop(event.clientX, event.clientY)
}

function startDrag() {
  const state = pointerDrag
  if (!state || state.active) return
  state.active = true
  if (state.timer) {
    window.clearTimeout(state.timer)
    state.timer = undefined
  }
  dragging.value = state.source
  document.body.classList.add('tree-dragging')
  document.addEventListener('touchmove', preventTouchScroll, { passive: false })
  try {
    navigator.vibrate?.(12)
  } catch {
    /* vibration is optional */
  }
}

function onPointerUp(event: PointerEvent) {
  const state = pointerDrag
  if (!state || event.pointerId !== state.pointerId) return
  if (!state.active) {
    stopTracking()
    return
  }
  const source = state.source
  const target = drop.value ? tree.findNode(drop.value.path) : null
  const position = drop.value?.position
  endDrag()
  // The click that follows a drag must not select or open the row.
  suppressClick = true
  if (suppressClickTimer) window.clearTimeout(suppressClickTimer)
  suppressClickTimer = window.setTimeout(() => (suppressClick = false), 80)
  if (!target || !position) return
  void applyDrop(source, target, position)
}

function onPointerCancel(event: PointerEvent) {
  if (!pointerDrag || event.pointerId !== pointerDrag.pointerId) return
  endDrag()
}

function stopTracking() {
  const state = pointerDrag
  if (!state) return
  if (state.timer) window.clearTimeout(state.timer)
  window.removeEventListener('pointermove', onPointerMove, true)
  window.removeEventListener('pointerup', onPointerUp, true)
  window.removeEventListener('pointercancel', onPointerCancel, true)
  pointerDrag = null
}

function endDrag() {
  stopTracking()
  dragging.value = null
  drop.value = null
  document.body.classList.remove('tree-dragging')
  document.removeEventListener('touchmove', preventTouchScroll)
}

function onNodePointerDown(event: PointerEvent, node: TreeItem) {
  if (!event.isPrimary) return
  if (event.pointerType === 'mouse' && event.button !== 0) return
  if (pointerDrag || menuOpen.value) return
  const target = event.target as HTMLElement | null
  if (target?.closest('button')) return
  const source = tree.findNode(node.path)
  if (!source) return
  const touch = event.pointerType !== 'mouse'
  pointerDrag = {
    pointerId: event.pointerId,
    source,
    startX: event.clientX,
    startY: event.clientY,
    active: false,
    touch
  }
  window.addEventListener('pointermove', onPointerMove, true)
  window.addEventListener('pointerup', onPointerUp, true)
  window.addEventListener('pointercancel', onPointerCancel, true)
  if (touch) {
    const state = pointerDrag
    state.timer = window.setTimeout(() => {
      if (pointerDrag === state && !state.active) startDrag()
    }, 360)
  }
}

/** Swallows the click emitted right after a completed drag. */
function onRowClickCapture(event: MouseEvent) {
  if (!suppressClick) return
  suppressClick = false
  event.preventDefault()
  // stopImmediatePropagation also blocks the row's own @click handler.
  event.stopImmediatePropagation()
}

async function applyDrop(source: TreeNode, target: TreeNode, position: DropPosition) {
  if (position === 'into') {
    await doc.move(source.path, target.path)
    return
  }
  const dir = tree.parentOf(source.path)
  const current = siblingsOf(dir).map((n) => n.path)
  const next = siblingsOf(dir).filter((n) => n.path !== source.path)
  let index = next.findIndex((n) => n.path === target.path)
  if (index < 0) return
  if (position === 'after') index += 1
  next.splice(index, 0, source)
  const ordered = next.map((n) => n.path)
  if (ordered.join('\n') === current.join('\n')) return
  const wsId = workspace.currentId
  if (!wsId) return
  try {
    await api.tree.reorder(wsId, dir, ordered)
    await tree.refresh(wsId)
  } catch (err) {
    toastError(err)
  }
}

onUnmounted(() => {
  if (suppressClickTimer) window.clearTimeout(suppressClickTimer)
  endDrag()
})

/* ------------------------------ context menu ------------------------------ */
const menuOpen = ref(false)
const anchorEl = ref<HTMLElement | null>(null)
const menuNode = ref<TreeItem | null>(null)

function openMenu(event: MouseEvent, node: TreeItem) {
  // Long-press on a phone starts a drag; a context-menu event that arrives
  // during the drag must not pop the menu over it.
  if (dragging.value) return
  menuNode.value = node
  anchorEl.value = event.currentTarget as HTMLElement
  menuOpen.value = true
}

function targetDir(): string {
  const node = menuNode.value
  if (!node) return ''
  const dir = node.type === 'dir' ? node.path : menuIsNote.value ? tree.parentOf(node.path) : ''
  // assets/ only holds pictures; notes created there would not be listed.
  return dir === 'assets' || dir.startsWith('assets/') ? '' : dir
}

async function copyPath() {
  if (!menuNode.value) return
  const ok = await copyText(menuNode.value.path)
  toast(ok ? 'info' : 'negative', ok ? '路径已复制' : '复制失败')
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
            'drop-target': drop && drop.path === node.path && drop.position === 'into',
            'drop-before': drop && drop.path === node.path && drop.position === 'before',
            'drop-after': drop && drop.path === node.path && drop.position === 'after',
            'is-dragging': dragging?.path === node.path
          }"
          :data-tree-path="node.path"
          :title="node.path"
          @contextmenu.prevent="openMenu($event, node)"
          @pointerdown="onNodePointerDown($event, node)"
          @click.capture="onRowClickCapture"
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
.tree-node.drop-before::before,
.tree-node.drop-after::after {
  content: '';
  position: absolute;
  left: 4px;
  right: 4px;
  height: 2px;
  border-radius: 2px;
  background: var(--primary);
  pointer-events: none;
}
.tree-node.drop-before::before {
  top: -1px;
}
.tree-node.drop-after::after {
  bottom: -1px;
}
@media (max-width: 767px) {
  .tree-more {
    opacity: 0.6;
  }
}
</style>
