<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  AlertTriangle,
  Archive,
  ArrowDownToLine,
  ArrowUpFromLine,
  ChevronDown,
  Eraser,
  Eye,
  FolderOpen,
  History,
  House,
  Maximize2,
  Minimize2,
  MoonStar,
  Settings,
  Sun,
  UserRound,
  X
} from 'lucide-vue-next'
import type { GitBinding, TreeNode } from '@/api/types'
import { api } from '@/api/client'
import { isAndroid, isDesktop, prettyPath } from '@/utils/platform'
import { offerFolderReset } from '@/utils/folderRepair'
import { lastDocPath } from '@/utils/session'
import LayoutShell from '@/components/LayoutShell.vue'
import SidebarPane from '@/components/SidebarPane.vue'
import EditorPane from '@/components/EditorPane.vue'
import BrandMark from '@/components/BrandMark.vue'
import PromptDialog from '@/components/PromptDialog.vue'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import MoveDialog from '@/components/MoveDialog.vue'
import AccountDialog from '@/components/AccountDialog.vue'
import RemoteDialog from '@/components/RemoteDialog.vue'
import ConflictDialog from '@/components/ConflictDialog.vue'
import ImagePreviewDialog from '@/components/ImagePreviewDialog.vue'
import { useAuthStore } from '@/stores/auth'
import { accountAvatar } from '@/utils/avatar'
import { useDocStore } from '@/stores/doc'
import { useGitStore } from '@/stores/git'
import { useTreeStore } from '@/stores/tree'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'

const props = defineProps<{ id: string }>()
const router = useRouter()

const ui = useUiStore()
const auth = useAuthStore()
const workspace = useWorkspaceStore()
const tree = useTreeStore()
const doc = useDocStore()
const git = useGitStore()

const drawer = ref(false)
const sidebarWidth = ref(Number(localStorage.getItem('mdgn.sidebarWidth')) || 262)
// Collapsed state and the active sidebar tab are per-device layout choices, so
// they stay in the browser next to the width instead of in config.json.
const sidebarCollapsed = ref(localStorage.getItem('mdgn.sidebarCollapsed') === '1')
const sidebarTab = ref<'files' | 'outline'>(localStorage.getItem('mdgn.sidebarTab') === 'outline' ? 'outline' : 'files')
// Exposes the page-fullscreen command driven from the top bar.
const editorPane = ref<InstanceType<typeof EditorPane> | null>(null)

function onOutlineSelect(index: number) {
  void editorPane.value?.scrollToHeading(index)
  // On a phone the outline is a drawer; jumping should reveal the article.
  if (ui.isMobile) drawer.value = false
}

const imageOpen = ref(false)
const imageNode = ref<TreeNode | null>(null)

const promptOpen = ref(false)
const promptKind = ref<'doc' | 'dir' | 'renameDoc' | 'renameDir'>('doc')
const promptInitial = ref('')
const promptTargetDir = ref('')
const promptNode = ref<TreeNode | null>(null)

const confirmOpen = ref(false)
const confirmTitle = ref('')
const confirmMessage = ref('')
const deleteTarget = ref<TreeNode | null>(null)
const confirmMode = ref<'delete' | 'restore' | 'pull' | 'push' | 'reset'>('delete')

const moveOpen = ref(false)
const moveNode = ref<TreeNode | null>(null)

const accountOpen = ref(false)
const remoteOpen = ref(false)
const pullChoiceOpen = ref(false)

const conflictOpen = ref(false)
const conflictPath = ref('')
const conflictTitle = ref('')
const conflictLocal = ref('')
const conflictRemote = ref('')
const conflictBusy = ref(false)

const binding = computed<GitBinding | null>(() => git.status?.binding || workspace.current?.git || null)
const workspaceTitle = computed(() => workspace.current?.name || '工作区')
/** Shown under the title: the storage prefix is noise on a phone. */
const workspacePath = computed(() => prettyPath(workspace.current?.localPath || ''))

/** Recent folders offered in the title menu, minus the one already open. */
const recentOthers = computed(() =>
  workspace.recent.filter((w) => w.mode !== 'missing' && w.id !== workspace.currentId)
)

/** Jumps to another known workspace; boot() flushes the open note first. */
async function switchWorkspace(id: string) {
  if (!id || id === workspace.currentId) return
  await router.push(`/ws/${id}`)
}

/** Desktop / web: pick any folder and open it as the current workspace. */
async function openFolder() {
  // Unsaved edits belong to the folder being left, so they are written before
  // the store switches the current workspace.
  await doc.flush()
  const ws = await workspace.createLocal()
  if (ws && ws.id !== props.id) await router.push(`/ws/${ws.id}`)
}

const promptTitle = computed(() => {
  switch (promptKind.value) {
    case 'dir':
      return '新建目录'
    case 'renameDoc':
      return '重命名文章'
    case 'renameDir':
      return '重命名目录'
    default:
      return '新建文章'
  }
})

const promptLabel = computed(() => {
  switch (promptKind.value) {
    case 'doc':
      return '文章标题'
    case 'dir':
      return '目录名称'
    default:
      return '新名称'
  }
})

const promptPlaceholder = computed(() => (promptKind.value === 'doc' ? '例如：今天的想法' : ''))
const promptConfirmText = computed(() => (promptKind.value === 'doc' ? '创建' : '确定'))

const confirmActionText = computed(() => {
  switch (confirmMode.value) {
    case 'restore':
      return '还原'
    case 'pull':
      return '拉取'
    case 'push':
      return '推送'
    case 'reset':
      return '清空'
    default:
      return '删除'
  }
})

const promptHint = computed(() =>
  promptKind.value === 'doc' ? '标题即文件名，创建后自动打开，之后可随时重命名。' : ''
)

async function boot(id: string) {
  if (!id) return
  // Unsaved edits belong to the workspace being left, so they are written
  // before the editor state is cleared.
  await doc.flush()
  doc.reset()
  tree.reset()
  if (workspace.currentId !== id) {
    await workspace.activate(id)
  }
  doc.bind(id)
  // Phones check the folder before anything reads it: a folder left behind by
  // an install the system gave another owner answers "permission denied" on
  // every write, and the one repair that works is offered right here instead of
  // surfacing as a sync error later.
  await ensureNotesFolder()
  await Promise.all([tree.refresh(id), git.refresh(id)])
  void git.fetch(id, true)
  if (tree.allFiles.length > 0 && !doc.current) {
    // Reopen where the reader left off. The file may have been renamed or
    // deleted on another device, so a memory that no longer matches the tree
    // silently falls back to the first note.
    const first = tree.allFiles[0].path
    const remembered = lastDocPath(id)
    const target = remembered && tree.findNode(remembered)?.type === 'file' ? remembered : first
    const opened = await doc.open(id, target)
    if (!opened && target !== first) await doc.open(id, first)
  }
}

/**
 * Android launch check: when the fixed notes folder can no longer be written
 * into, offer to start it over (the old tree is renamed aside) and pull the
 * library back from the remote, so the reader never reaches the editor with a
 * folder that fails on the first save.
 */
async function ensureNotesFolder() {
  const wsId = workspace.currentId
  const path = workspace.current?.localPath
  if (!isAndroid || !wsId || !path) return
  let report: Awaited<ReturnType<typeof api.workspace.inspectFolder>>
  try {
    report = await api.workspace.inspectFolder(path)
  } catch {
    return
  }
  if (!report.needsReset) return
  const hasRemote = Boolean(workspace.current?.git)
  if (!(await offerFolderReset(report, hasRemote))) return
  if (hasRemote) await git.pull(wsId, false, 'remote')
  await workspace.refresh()
}

function onCommand(event: Event) {
  const detail = (event as CustomEvent<string>).detail
  switch (detail) {
    case 'new-doc':
      // New notes always land in the workspace root; folders are for
      // organising later (the tree's context menu still offers "在此新建文章").
      openNewDoc('')
      break
    case 'new-dir':
      openNewDir('')
      break
    case 'pull':
      void doPull()
      break
    case 'push':
      void doPush()
      break
  }
}

/** Android back: the drawer, when open, closes before anything else. */
function onBackUi(event: Event) {
  if (!drawer.value) return
  drawer.value = false
  event.preventDefault()
}

onMounted(() => {
  void boot(props.id)
  if (auth.accounts.length === 0) void auth.load()
  window.addEventListener('mdgn:command', onCommand)
  window.addEventListener('app:back-ui', onBackUi)
})

onUnmounted(() => {
  window.removeEventListener('mdgn:command', onCommand)
  window.removeEventListener('app:back-ui', onBackUi)
})

watch(
  () => props.id,
  (id) => {
    void boot(id)
  }
)

watch(
  () => doc.current?.path,
  () => {
    if (ui.isMobile) drawer.value = false
  }
)

watch(
  () => sidebarWidth.value,
  (value) => localStorage.setItem('mdgn.sidebarWidth', String(value))
)

watch(
  () => sidebarCollapsed.value,
  (value) => localStorage.setItem('mdgn.sidebarCollapsed', value ? '1' : '0')
)

watch(
  () => sidebarTab.value,
  (value) => localStorage.setItem('mdgn.sidebarTab', value)
)

/* ------------------------------- actions ------------------------------- */

function openNewDoc(dir: string) {
  promptKind.value = 'doc'
  promptTargetDir.value = dir
  promptInitial.value = ''
  promptOpen.value = true
}

function openNewDir(parent: string) {
  promptKind.value = 'dir'
  promptTargetDir.value = parent
  promptInitial.value = ''
  promptOpen.value = true
}

function openRename(node: TreeNode) {
  promptKind.value = node.type === 'dir' ? 'renameDir' : 'renameDoc'
  promptNode.value = node
  promptInitial.value = node.name
  promptOpen.value = true
}

async function onPromptConfirm(value: string) {
  const wsId = workspace.currentId
  if (!wsId) return
  if (promptKind.value === 'doc') {
    await doc.create(promptTargetDir.value, value)
  } else if (promptKind.value === 'dir') {
    try {
      await api.dir.create(wsId, promptTargetDir.value, value)
      await tree.refresh(wsId)
      tree.expand(promptTargetDir.value)
    } catch (err) {
      toastError(err)
    }
  } else if (promptKind.value === 'renameDoc' && promptNode.value) {
    await doc.rename(promptNode.value.path, value)
  } else if (promptKind.value === 'renameDir' && promptNode.value) {
    try {
      const res = await api.dir.rename(wsId, promptNode.value.path, value)
      await tree.refresh(wsId)
      tree.select(res.path)
    } catch (err) {
      toastError(err)
    }
  }
}

function countChildren(node: TreeNode): number {
  if (node.type === 'file') return 1
  let total = 0
  node.children?.forEach((child) => {
    total += countChildren(child)
  })
  return total
}

function askDelete(node: TreeNode) {
  deleteTarget.value = node
  confirmMode.value = 'delete'
  const isDir = node.type === 'dir'
  const isNote = node.path.toLowerCase().endsWith('.md')
  const count = countChildren(node)
  if (isDir) {
    confirmTitle.value = '删除目录'
    confirmMessage.value = `确定删除目录「${node.name}」及其中的 ${count} 个文件吗？删除后不可恢复。`
  } else if (isNote) {
    confirmTitle.value = '删除文章'
    confirmMessage.value = `确定删除文章「${node.name}」吗？删除后不可恢复。`
  } else {
    confirmTitle.value = '删除图片'
    confirmMessage.value = `确定删除图片「${node.name}」吗？文章中引用它的位置会失效。`
  }
  confirmOpen.value = true
}

async function doDelete() {
  const node = deleteTarget.value
  const wsId = workspace.currentId
  if (!node || !wsId) return
  if (node.type === 'dir') {
    try {
      await api.dir.remove(wsId, node.path)
      await tree.refresh(wsId)
      if (doc.current?.path.startsWith(`${node.path}/`)) doc.close()
    } catch (err) {
      toastError(err)
    }
  } else {
    await doc.remove(node.path)
  }
}

function askRestore() {
  if (!doc.current) {
    toast('info', '先打开一篇文章再还原')
    return
  }
  confirmMode.value = 'restore'
  confirmTitle.value = '还原到 Git 版本'
  confirmMessage.value = `将「${doc.current.title}」恢复为上次提交的内容？未提交的修改会丢失。`
  confirmOpen.value = true
}

async function doRestore() {
  const ok = await doc.restoreToGit()
  if (ok) await git.refreshQuiet(workspace.currentId)
}

/**
 * Emptying the workspace moves the whole tree aside and drops .git, so the
 * folder starts over from zero. The old content stays next to it under its
 * "-old-<time>" name; the remote binding goes away with the history it pointed
 * at, which is why the dialog says so explicitly.
 */
function askResetWorkspace() {
  if (!workspace.current) return
  confirmMode.value = 'reset'
  confirmTitle.value = '清空工作区'
  confirmMessage.value = `将清空「${workspace.current.name}」：原有内容整体改名保留为「目录-old-时间」，原目录重置为空仓库，Git 历史与远端绑定同时解除。`
  confirmOpen.value = true
}

async function doResetWorkspace() {
  const wsId = workspace.currentId
  if (!wsId) return
  try {
    await api.workspace.reset(wsId)
    doc.reset()
    tree.reset()
    await workspace.refresh()
    doc.bind(wsId)
    await Promise.all([tree.refresh(wsId), git.refresh(wsId)])
    toast('positive', '工作区已清空')
  } catch (err) {
    toastError(err)
  }
}

async function onConfirmAction() {
  switch (confirmMode.value) {
    case 'reset':
      await doResetWorkspace()
      return
    case 'restore':
      await doRestore()
      return
    case 'pull':
      await performPull()
      return
    case 'push':
      await performPush()
      return
    default:
      await doDelete()
  }
}

async function onMoveConfirm(dir: string) {
  if (!moveNode.value) return
  await doc.move(moveNode.value.path, dir)
}

function openMove(node: TreeNode) {
  moveNode.value = node
  moveOpen.value = true
}

/* -------------------------------- git --------------------------------- */

/** Both sync buttons ask first: a stray click must never move the branch. */
function doPull() {
  const wsId = workspace.currentId
  if (!wsId) return
  if (!git.hasRemote) {
    toast('info', '绑定远端仓库后可同步')
    remoteOpen.value = true
    return
  }
  if (git.hasConflicts) {
    toast('negative', '存在未解决的冲突，请先处理')
    return
  }
  if (git.offline) {
    toast('warning', '离线模式：可编辑，暂不能同步')
    return
  }
  const pending = git.pendingCount
  confirmMode.value = 'pull'
  confirmTitle.value = '从远端拉取'
  confirmMessage.value = pending
    ? `将拉取远端最新内容；本地 ${pending} 个未提交改动会先提交到本地，与远端自动合并。`
    : '将拉取远端最新内容并更新本地文章，确定继续吗？'
  confirmOpen.value = true
}

async function performPull() {
  const wsId = workspace.currentId
  if (!wsId) return
  await doc.flush()
  // Flush just wrote the open file to disk; refresh so pendingCount is fresh,
  // otherwise a just-saved doc could slip into a dirty merge.
  await git.refreshQuiet(wsId)
  if (git.pendingCount > 0) {
    pullChoiceOpen.value = true
    return
  }
  const res = await git.pull(wsId)
  if (res) await afterSync(res.updated)
}

/** 提交并拉取: commit local edits, then merge the remote (auto-resolve to local). */
async function pullOnly() {
  pullChoiceOpen.value = false
  const wsId = workspace.currentId
  if (!wsId) return
  await doc.flush()
  const res = await git.pull(wsId, true, 'local')
  if (res) await afterSync(res.updated)
}

/** 覆盖本地文件: discard uncommitted edits and rewrite everything to remote. */
async function overwriteWithRemote() {
  pullChoiceOpen.value = false
  const wsId = workspace.currentId
  if (!wsId) return
  const res = await git.resetRemote(wsId)
  if (!res) return
  await afterSync(res.updated)
  // Even when HEAD already matched the remote (nothing to rewrite on disk),
  // the editor buffer still holds the just-flushed-then-discarded edits:
  // force reload it so what you see is really the cloud version.
  if (doc.current) await doc.reloadIfCurrent(doc.current.path, true)
  // A stale autosave may land just after the reset; settle the badge once more
  // after the autosave window has passed.
  window.setTimeout(() => void git.refreshQuiet(wsId), 2200)
}

function doPush() {
  const wsId = workspace.currentId
  if (!wsId) return
  if (!git.hasRemote) {
    toast('info', '绑定远端仓库后可同步')
    remoteOpen.value = true
    return
  }
  if (git.hasConflicts) {
    toast('negative', '存在未解决的冲突')
    return
  }
  if (git.offline) {
    toast('warning', '离线模式：可编辑，暂不能同步')
    return
  }
  const pending = git.pendingCount
  confirmMode.value = 'push'
  confirmTitle.value = '提交并推送'
  confirmMessage.value = pending
    ? `将把 ${pending} 个本地改动提交并推送到远端（${git.status?.branch || 'main'}），确定继续吗？`
    : '本地没有待提交的改动，将把已有提交推送到远端，确定继续吗？'
  confirmOpen.value = true
}

async function performPush() {
  const wsId = workspace.currentId
  if (!wsId) return
  await doc.flush()
  const res = await git.push(wsId)
  if (res) await afterSync([])
}

async function afterSync(updated: string[]) {
  const wsId = workspace.currentId
  const open = doc.current
  if (!wsId || !open) return
  if (!updated.includes(open.path)) return
  // A note deleted on another machine arrives as a deletion, and the pull lists
  // it among the updated paths. Reopening it would only answer "文章不存在" —
  // the honest thing is to close the editor, the tree already lost the row.
  if (tree.tree && !tree.findNode(open.path)) {
    doc.close()
    return
  }
  // Only the open note needs to follow the fresh copy on disk: the git store
  // already refreshed the status and the tree for every sync.
  if (!doc.dirty) {
    await doc.open(wsId, open.path, true)
    toast('info', '当前文章已更新为远端版本')
  }
}

/** The Android WebView exposes its Java bridge on window.wails. */
type AndroidBridge = { exportFile?: (path: string, name: string) => void }

/**
 * Exports the whole library as one zip.
 *
 * Desktop opens the native "save as" dialog and the archive ends up exactly
 * where the reader points it. Android packs into the app sandbox and hands the
 * path to the system save dialog, so no storage permission is needed either
 * way. Every note and referenced image is included; git metadata and the local
 * index are not.
 */
async function doExport() {
  const wsId = workspace.currentId
  if (!wsId) return
  try {
    await doc.flush()
    const file = await api.workspace.export(wsId)
    // Closing the save dialog is a choice, not a failure: say nothing.
    if (file.cancelled) return
    if (file.files === 0) {
      toast('info', '笔记库还是空的，没有可导出的内容')
      return
    }
    if (isAndroid) {
      const bridge = (window as unknown as { wails?: AndroidBridge }).wails
      if (!bridge?.exportFile) {
        toast('negative', '当前系统不支持保存对话框')
        return
      }
      bridge.exportFile(file.path, file.name)
      return
    }
    toast('positive', `已导出 ${file.files} 个文件到 ${file.path}`)
  } catch (err) {
    toastError(err)
  }
}

async function openConflict(path: string) {
  const wsId = workspace.currentId
  if (!wsId) return
  const detail = await git.conflictDetail(wsId, path)
  if (!detail) return
  conflictPath.value = path
  conflictTitle.value = detail.title || ''
  conflictLocal.value = detail.local
  conflictRemote.value = detail.remote
  conflictOpen.value = true
}

async function resolveConflict(strategy: 'local' | 'remote') {
  const wsId = workspace.currentId
  if (!wsId || !conflictPath.value) return
  conflictBusy.value = true
  const ok = await git.resolveConflict(wsId, conflictPath.value, strategy)
  conflictBusy.value = false
  if (ok) {
    conflictOpen.value = false
    await tree.refresh(wsId)
    if (doc.current?.path === conflictPath.value) {
      await doc.open(wsId, conflictPath.value, true)
    }
  }
}

function openFirstConflict() {
  if (git.status?.conflicts.length) {
    void openConflict(git.status.conflicts[0])
  }
}

function openImage(node: TreeNode) {
  imageNode.value = node
  imageOpen.value = true
}

/** Manual refresh: rescan the disk tree, git status, and re-sync the open doc
   with what is on disk so editor / tree / git never disagree. */
async function refreshTree() {
  const wsId = workspace.currentId
  if (!wsId) return
  await Promise.all([tree.refresh(wsId), git.refreshQuiet(wsId)])
  if (doc.current && !doc.dirty) await doc.reloadIfCurrent(doc.current.path)
}

async function onRemoteBound() {
  const wsId = workspace.currentId
  if (!wsId) return
  await workspace.refresh()
  await Promise.all([tree.refresh(wsId), git.refresh(wsId)])
}

async function onRemoteUnbound() {
  const wsId = workspace.currentId
  if (!wsId) return
  await workspace.refresh()
  await git.refresh(wsId)
}

/**
 * Signing out detaches every remote in the backend, so the cached workspace
 * and its git status have to be reloaded: otherwise the sync buttons stay on
 * screen and every click ends in "认证失败".
 */
async function onLoggedOut() {
  const wsId = workspace.currentId
  await workspace.refresh()
  if (wsId) await git.refresh(wsId)
}

/** The small house in the top-left corner goes back to the home screen. */
function goHome() {
  void router.push('/onboarding')
}
</script>

<template>
  <LayoutShell
    v-model:drawer="drawer"
    v-model:collapsed="sidebarCollapsed"
    v-model:sidebar-width="sidebarWidth"
  >
    <template #toolbar>
      <!-- Home icon instead of the old logo lockup: the workspace title right
           next to it already names the app, so the mark only repeated it. -->
      <button class="icon-btn" type="button" title="返回首页" aria-label="返回首页" @click="goHome">
        <House :size="15" />
      </button>

      <q-btn flat dense no-caps class="ws-switch">
        <span class="truncate ws-name">{{ workspaceTitle }}</span>
        <ChevronDown :size="14" class="muted" style="margin-left: 4px" />
        <!-- The menu names the current folder, lets a PC reader jump to a
             recent one or pick a new folder, and can empty the current one.
             A phone keeps one fixed folder, so it only shows the danger
             action there. -->
        <q-menu anchor="bottom left" self="top left" :offset="[0, 6]">
        <q-list class="app-menu ws-menu">
          <q-item class="ws-path-row">
            <q-item-section>
              <div class="ws-path-line">
                <div class="ws-path" :title="workspacePath">{{ workspacePath || '尚未打开工作区' }}</div>
                <span class="ws-count" :title="`共 ${tree.allFiles.length} 篇文章`">{{ tree.allFiles.length }} 篇</span>
              </div>
            </q-item-section>
          </q-item>
          <template v-if="isDesktop">
            <q-separator spaced />
            <q-item v-close-popup clickable @click="openFolder">
              <q-item-section class="menu-item"><FolderOpen :size="15" /> 打开文件夹…</q-item-section>
            </q-item>
            <template v-if="recentOthers.length">
              <q-separator spaced />
              <q-item-label header class="ws-recent-label">最近打开</q-item-label>
              <q-item
                v-for="item in recentOthers"
                :key="item.id"
                v-close-popup
                clickable
                class="ws-recent"
                @click="switchWorkspace(item.id)"
              >
                <q-item-section>
                  <div class="ws-recent-name truncate">{{ item.name }}</div>
                  <div class="ws-recent-path truncate" :title="prettyPath(item.localPath)">
                    {{ prettyPath(item.localPath) }}
                  </div>
                </q-item-section>
              </q-item>
            </template>
          </template>
          <q-separator spaced />
          <q-item v-close-popup clickable :disable="!workspace.current" @click="askResetWorkspace">
            <q-item-section class="menu-item menu-item--danger"><Eraser :size="15" /> 清空文件</q-item-section>
          </q-item>
        </q-list>
        </q-menu>
      </q-btn>

      <!-- Sync commands sit right after the workspace switcher on every
           platform: the phone top bar shows the same three actions as the
           desktop one instead of hiding them behind a "more" menu. They only
           make sense once a remote is bound, so an unbound workspace keeps the
           bar clean instead of showing three disabled icons. -->
      <div v-if="git.hasRemote" class="sync-actions">
        <button
          class="icon-btn"
          :class="{ 'tool-btn--off': git.offline }"
          :aria-label="git.offline ? '离线模式：可编辑，暂不能同步' : '拉取'"
          :title="git.offline ? '离线模式：可编辑，暂不能同步' : '拉取'"
          @click="doPull"
        >
          <ArrowDownToLine :size="16" />
        </button>
        <button
          class="icon-btn"
          :class="{ 'tool-btn--off': git.hasConflicts || git.offline }"
          :aria-label="
            git.hasConflicts
              ? '存在未解决的冲突'
              : git.offline
                ? '离线模式：可编辑，暂不能同步'
                : '推送'
          "
          :title="
            git.hasConflicts
              ? '存在未解决的冲突'
              : git.offline
                ? '离线模式：可编辑，暂不能同步'
                : '推送'
          "
          @click="doPush"
        >
          <ArrowUpFromLine :size="16" />
        </button>
        <button
          class="icon-btn"
          :class="{ 'tool-btn--off': !doc.current }"
          :aria-label="doc.current ? '还原' : '打开一篇文章后可还原'"
          :title="doc.current ? '还原' : '打开一篇文章后可还原'"
          @click="askRestore"
        >
          <History :size="16" />
        </button>
      </div>

      <div class="topbar-spacer" />

      <!-- Read-only preview sits directly left of the theme toggle on every
           platform, so phones and desktop share one position. With no note
           open there is nothing to lock, so it only shows for a real file. -->
      <button
        v-if="doc.current"
        class="icon-btn"
        :class="{ 'icon-btn--active': editorPane?.previewOnlyOn }"
        :aria-label="editorPane?.previewOnlyOn ? '退出只读预览' : '只读预览'"
        :title="editorPane?.previewOnlyOn ? '退出只读预览' : '只读预览'"
        @click="editorPane?.setPreviewOnly(!editorPane?.previewOnlyOn)"
      >
        <Eye :size="16" />
      </button>
      <button
        class="icon-btn only-desktop"
        :class="{ 'icon-btn--active': editorPane?.pageFullOn }"
        :aria-label="editorPane?.pageFullOn ? '退出浏览器全屏' : '浏览器全屏'"
        :title="editorPane?.pageFullOn ? '退出浏览器全屏' : '浏览器全屏'"
        @click="editorPane?.setPageFull(!editorPane?.pageFullOn)"
      >
        <Minimize2 v-if="editorPane?.pageFullOn" :size="16" />
        <Maximize2 v-else :size="16" />
      </button>

      <q-btn
        v-if="git.hasConflicts"
        flat
        dense
        no-caps
        color="negative"
        class="conflict-btn"
        @click="openFirstConflict"
      >
        <AlertTriangle :size="15" style="margin-right: 5px" />
        冲突 {{ git.status?.conflicts.length }}
      </q-btn>

      <button
        class="icon-btn"
        :aria-label="ui.effectiveTheme === 'dark' ? '切换到浅色' : '切换到深色'"
        :title="ui.effectiveTheme === 'dark' ? '切换到浅色' : '切换到深色'"
        @click="ui.toggleTheme()"
      >
        <Sun v-if="ui.effectiveTheme === 'dark'" :size="16" />
        <MoonStar v-else :size="16" />
      </button>

      <q-btn flat dense round no-caps class="avatar-btn">
        <!-- Logged in: brand mark on the primary color (the remote default
             avatar is a gray image, so the photo itself read as "no change").
             Logged out: quiet gray person glyph. -->
        <span v-if="auth.primary" class="avatar-chip avatar-chip--logged">
          <BrandMark :provider="auth.primary.provider" :size="20" mono />
        </span>
        <div v-else class="avatar-fallback"><UserRound :size="15" /></div>
        <q-menu anchor="bottom right" self="top right" :offset="[0, 6]">
        <q-list class="app-menu" style="width: 208px">
          <template v-if="auth.accounts.length">
            <q-item v-for="acc in auth.accounts" :key="acc.provider + acc.login">
              <q-item-section avatar style="min-width: 26px">
                <span class="mini-avatar">
                  <img v-if="accountAvatar(acc)" :src="accountAvatar(acc)" alt="" />
                  <BrandMark v-else :provider="acc.provider" :size="14" mono />
                </span>
              </q-item-section>
              <q-item-section>
                <q-item-label style="font-size: 13px">{{ acc.login }}</q-item-label>
                <q-item-label caption>{{ acc.provider }}</q-item-label>
              </q-item-section>
            </q-item>
            <q-separator spaced />
          </template>
          <q-item v-close-popup clickable @click="accountOpen = true">
            <q-item-section class="menu-item"><UserRound :size="15" /> 账号设置</q-item-section>
          </q-item>
          <q-item v-close-popup clickable @click="remoteOpen = true">
            <q-item-section class="menu-item"><ArrowUpFromLine :size="15" /> 远端仓库</q-item-section>
          </q-item>
          <q-item v-close-popup clickable @click="doExport">
            <q-item-section class="menu-item"><Archive :size="15" /> 导出笔记</q-item-section>
          </q-item>
          <q-item v-close-popup clickable @click="router.push('/settings')">
            <q-item-section class="menu-item"><Settings :size="15" /> 设置</q-item-section>
          </q-item>
        </q-list>
        </q-menu>
      </q-btn>
    </template>

    <template #sidebar>
      <SidebarPane
        v-model:tab="sidebarTab"
        @refresh="refreshTree"
        @new-doc="openNewDoc"
        @new-dir="openNewDir"
        @rename="openRename"
        @delete="askDelete"
        @move-request="openMove"
        @resolve-conflict="openConflict"
        @open-image="openImage"
        @outline-select="onOutlineSelect"
      />
    </template>

    <div v-if="git.hasConflicts" class="conflict-banner">
      <AlertTriangle :size="15" />
      <span>存在 {{ git.status?.conflicts.length }} 个未解决的冲突，推送已禁用</span>
      <button class="banner-link" @click="openFirstConflict">立即处理</button>
    </div>

    <q-linear-progress
      v-if="git.busy"
      indeterminate
      color="primary"
      style="height: 2px"
    />

    <EditorPane
      ref="editorPane"
      @rename="doc.current && openRename({ path: doc.current.path, name: doc.current.title, type: 'file' } as TreeNode)"
      @open-sidebar="drawer = true"
      @new-doc="openNewDoc('')"
    />
  </LayoutShell>

  <ImagePreviewDialog
    v-model:open="imageOpen"
    :ws-id="workspace.currentId"
    :node="imageNode"
    :doc-path="doc.current?.path || ''"
  />

  <PromptDialog
    v-model:open="promptOpen"
    :title="promptTitle"
    :label="promptLabel"
    :initial="promptInitial"
    :placeholder="promptPlaceholder"
    :hint="promptHint"
    :confirm-text="promptConfirmText"
    @confirm="onPromptConfirm"
  />

  <ConfirmDialog
    v-model:open="confirmOpen"
    :title="confirmTitle"
    :message="confirmMessage"
    :confirm-text="confirmActionText"
    :danger="confirmMode === 'delete' || confirmMode === 'reset'"
    @confirm="onConfirmAction"
  />

  <MoveDialog
    v-model:open="moveOpen"
    :node-path="moveNode?.path || ''"
    :title="moveNode?.name || ''"
    :dirs="tree.dirPaths"
    @confirm="onMoveConfirm"
  />

  <AccountDialog v-model:open="accountOpen" @logged-out="onLoggedOut" />

  <RemoteDialog
    v-model:open="remoteOpen"
    :ws-id="workspace.currentId"
    :binding="binding"
    @bound="onRemoteBound"
    @unbound="onRemoteUnbound"
  />

  <ConflictDialog
    v-model:open="conflictOpen"
    :title="conflictTitle"
    :path="conflictPath"
    :local="conflictLocal"
    :remote="conflictRemote"
    :busy="conflictBusy"
    @resolve="resolveConflict"
  />

  <q-dialog v-model="pullChoiceOpen">
    <q-card class="dialog-card" style="width: 420px; max-width: 92vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="pullChoiceOpen = false">
        <X :size="16" />
      </button>
      <q-card-section>
        <div class="dialog-title">本地有未提交的改动</div>
        <div class="empty-text q-mt-sm" style="text-align: left">
          拉取前需要先处理本地改动，请选择这次同步的方式。
        </div>
      </q-card-section>
      <q-card-actions vertical style="align-items: stretch; padding: 0 18px 18px">
        <q-btn
          unelevated
          color="primary"
          no-caps
          label="提交后同步（保留本地改动，自动合并云端）"
          style="width: 100%"
          @click="pullOnly"
        />
        <q-btn
          outline
          color="negative"
          no-caps
          label="云端覆盖本地（丢弃本地改动，还原为云端版本）"
          style="width: 100%"
          @click="overwriteWithRemote"
        />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.ws-switch {
  max-width: 240px;
}
/* Workspace menu: wide enough for a path, narrow enough to float on a phone. */
.ws-menu {
  width: min(80vw, 272px);
}
.ws-path-row {
  min-height: 0;
  padding: 6px 6px 2px;
}
/* Path and note count share one row: the count used to sit in the sidebar
   header, which now belongs to the 文件 / 大纲 tabs. */
.ws-path-line {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: 100%;
}
.ws-count {
  flex: none;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--surface-2);
  color: var(--muted);
  font-size: 11px;
  line-height: 1.5;
  white-space: nowrap;
}
/* The full path wraps instead of truncating: it is the only place that tells
   the reader where the notes actually live. */
.ws-path {
  flex: 1;
  min-width: 0;
  font-size: 11.5px;
  line-height: 1.5;
  color: var(--muted);
  word-break: break-all;
}
/* Recent folders: name on top, path underneath, both on one clickable row. */
.ws-recent {
  min-height: 0;
  padding: 5px 10px;
}
/* q-item-section defaults to min-width:auto, which lets a long path push the
   menu wider instead of truncating inside it. */
.ws-recent :deep(.q-item__section) {
  min-width: 0;
}
/* q-item-section defaults to min-width:auto, which lets a long path push the
   menu wider instead of truncating inside it. */
.ws-recent :deep(.q-item__section) {
  min-width: 0;
}
.ws-recent-name,
.ws-recent-path {
  /* q-item-section aligns its children to the start, so a nowrap block keeps
     its full intrinsic width unless it is capped to the section. */
  max-width: 100%;
  min-width: 0;
}
.ws-recent-name,
.ws-recent-path {
  /* q-item-section aligns its children to the start, so a nowrap block keeps
     its full intrinsic width unless it is capped to the section. */
  max-width: 100%;
  min-width: 0;
}
.ws-recent-name {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.45;
  color: var(--text);
}
.ws-recent-path {
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--muted);
}
.ws-recent-label {
  min-height: 0;
  padding: 2px 10px 4px;
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.4px;
  color: var(--muted);
}
.ws-name {
  max-width: 170px;
}
.ws-switch :deep(.q-btn__content) {
  font-weight: 600;
  font-size: 13px;
}
.avatar-fallback {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background: var(--surface-2);
  color: var(--muted);
}
/* Logged-in chip: the primary color tells login state at a glance. */
.avatar-chip {
  display: grid;
  place-items: center;
  width: 26px;
  height: 26px;
  border-radius: 50%;
  overflow: hidden;
  background: var(--surface-2);
}
.avatar-chip--logged {
  background: var(--primary);
  color: #fff;
}
/* Account row inside the menu: same chip as the toolbar so the two never
   disagree (a gray provider placeholder used to read as "not logged in"). */
.mini-avatar {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  overflow: hidden;
  background: var(--primary);
  color: #fff;
}
.mini-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
/* Sync buttons share the icon-btn look; this modifier only dims them when the
   action is unavailable — still clickable so the tooltip can explain why. */
.tool-btn--off {
  color: var(--muted);
  opacity: 0.55;
}
.menu-item--off {
  opacity: 0.45;
}
.conflict-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 14px;
  font-size: 12.5px;
  color: var(--danger);
  background: rgba(229, 72, 77, 0.08);
  border-bottom: 1px solid rgba(229, 72, 77, 0.2);
}
.banner-link {
  margin-left: auto;
  background: none;
  border: none;
  color: var(--danger);
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  text-decoration: underline;
}
.bg-primary-soft {
  background: var(--primary-soft);
  color: var(--primary);
}
.sync-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  flex: none;
}
/* Phones: the top bar now carries the sync trio as well, so the workspace name
   gets a tighter ceiling and the gap shrinks to keep everything on one row. */
@media (max-width: 767px) {
  .ws-switch {
    max-width: 36vw;
    min-width: 0;
    padding-left: 2px;
    padding-right: 2px;
  }
  .ws-name {
    max-width: 28vw;
  }
}
</style>
