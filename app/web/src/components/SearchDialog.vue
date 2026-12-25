<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { FileText, Search, TextSearch, X } from 'lucide-vue-next'
import { api } from '@/api/client'
import type { SearchHit } from '@/api/types'
import { useDocStore } from '@/stores/doc'
import { toastError, useUiStore, type SearchTab } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'
import NoteFindPanel from '@/components/NoteFindPanel.vue'

const ui = useUiStore()
const workspace = useWorkspaceStore()
const doc = useDocStore()
const router = useRouter()

/* ------------------------------ 文件查找 ------------------------------ */

const keyword = ref('')
const hits = ref<SearchHit[]>([])
const loading = ref(false)
const searched = ref(false)
let timer: number | undefined

const wsId = computed(() => workspace.currentId)
const globalInputRef = ref<{ focus: () => void; select?: () => void } | null>(null)

// The UI never exposes file names (they carry the timestamp), only the folder.
function dirOf(relPath: string) {
  const cut = relPath.lastIndexOf('/')
  return cut < 0 ? '根目录' : relPath.slice(0, cut)
}

function switchTab(tab: SearchTab) {
  ui.setSearchTab(tab)
}

function close() {
  ui.openSearch(false)
}

/* --------------------------- floating window --------------------------- */

/**
 * The finder is a modeless floating window, like Notepad++'s find dialog:
 * it sits above the note without a backdrop, can be dragged by its header,
 * only closes from its × button (Escape also works), and turns translucent
 * while the note has focus so the text behind stays readable.
 */
const PANEL_WIDTH = 620
const EDGE = 8
const FALLBACK_HEIGHT = 300

const panelRef = ref<HTMLElement | null>(null)
const headerRef = ref<HTMLElement | null>(null)
const viewport = reactive({ w: window.innerWidth, h: window.innerHeight })
const pos = reactive({ x: EDGE, y: EDGE })
const focused = ref(false)
const dragging = ref(false)
let placed = false
let dragOffset = { x: 0, y: 0 }
let dragPointer = -1
let lastInsidePointer = 0

const panelW = computed(() => Math.min(PANEL_WIDTH, Math.max(240, viewport.w - EDGE * 2)))
const dimmed = computed(() => !focused.value)

const panelStyle = computed(() => ({
  left: `${pos.x}px`,
  top: `${pos.y}px`,
  width: `${panelW.value}px`
}))

function clampPos(x: number, y: number) {
  const height = panelRef.value?.offsetHeight || FALLBACK_HEIGHT
  const maxX = Math.max(EDGE, viewport.w - panelW.value - EDGE)
  const maxY = Math.max(EDGE, viewport.h - height - EDGE)
  return {
    x: Math.min(Math.max(x, EDGE), maxX),
    y: Math.min(Math.max(y, EDGE), maxY)
  }
}

function reflow() {
  Object.assign(pos, clampPos(pos.x, pos.y))
}

function placeInitially() {
  const x = Math.round((viewport.w - panelW.value) / 2)
  const y = Math.round(Math.max(EDGE, viewport.h * 0.11))
  Object.assign(pos, clampPos(x, y))
}

function onResize() {
  viewport.w = window.innerWidth
  viewport.h = window.innerHeight
  if (ui.searchOpen) reflow()
}

function onHeaderPointerDown(event: PointerEvent) {
  if (event.pointerType === 'mouse' && event.button !== 0) return
  const target = event.target as HTMLElement | null
  // Tabs and the close button stay clickable; the rest of the header drags.
  if (target?.closest('button, input, a, select, textarea')) return
  const panel = panelRef.value
  if (!panel) return
  const rect = panel.getBoundingClientRect()
  dragOffset = { x: event.clientX - rect.left, y: event.clientY - rect.top }
  dragPointer = event.pointerId
  dragging.value = true
  headerRef.value?.setPointerCapture(event.pointerId)
  event.preventDefault()
}

function onHeaderPointerMove(event: PointerEvent) {
  if (!dragging.value || event.pointerId !== dragPointer) return
  Object.assign(pos, clampPos(event.clientX - dragOffset.x, event.clientY - dragOffset.y))
}

function onHeaderPointerEnd(event: PointerEvent) {
  if (!dragging.value || event.pointerId !== dragPointer) return
  dragging.value = false
  dragPointer = -1
  if (headerRef.value?.hasPointerCapture(event.pointerId)) {
    headerRef.value.releasePointerCapture(event.pointerId)
  }
}

function onFocusOut(event: FocusEvent) {
  const next = event.relatedTarget as Node | null
  if (next && panelRef.value?.contains(next)) return
  // Clicking a non-focusable part of the panel (header, gaps) blurs the input
  // without moving focus anywhere; that is still interaction with the panel.
  if (!next && performance.now() - lastInsidePointer < 200) return
  focused.value = false
}

function onPanelPointerDown() {
  lastInsidePointer = performance.now()
  focused.value = true
}

// Clicking the note (or any non-focusable surface) leaves the panel; dim it
// even when the browser does not move focus anywhere.
function onDocPointerDown(event: PointerEvent) {
  if (!ui.searchOpen) return
  const target = event.target as Node | null
  if (target && panelRef.value?.contains(target)) return
  focused.value = false
}

watch(
  () => ui.searchOpen,
  (open) => {
    if (!open) {
      if (timer) window.clearTimeout(timer)
      focused.value = false
      dragging.value = false
      dragPointer = -1
      return
    }
    if (!placed) {
      placeInitially()
      placed = true
    }
    focused.value = true
    // The workspace search starts clean every time the dialog opens; the
    // in-note finder keeps its keyword so a reopened dialog can resume.
    keyword.value = ''
    hits.value = []
    searched.value = false
    void nextTick(() => reflow())
  }
)

// Focus and select the field of the active tab whenever the dialog opens,
// changes tab, or is summoned again while already open (Ctrl+F etc.).
watch(
  () => [ui.searchOpen, ui.searchTab, ui.searchFocus] as const,
  async ([open]) => {
    if (!open) return
    await nextTick()
    focused.value = true
    if (ui.searchTab === 'global') {
      globalInputRef.value?.focus()
      globalInputRef.value?.select?.()
    } else {
      const input = document.getElementById('note-find-input') as HTMLInputElement | null
      input?.focus()
      input?.select()
    }
    reflow()
  },
  { flush: 'post' }
)

onMounted(() => {
  window.addEventListener('resize', onResize)
  document.addEventListener('pointerdown', onDocPointerDown, true)
})

onUnmounted(() => {
  window.removeEventListener('resize', onResize)
  document.removeEventListener('pointerdown', onDocPointerDown, true)
  if (timer) window.clearTimeout(timer)
})

watch(keyword, () => {
  if (timer) window.clearTimeout(timer)
  const q = keyword.value.trim()
  if (!q) {
    hits.value = []
    searched.value = false
    return
  }
  timer = window.setTimeout(() => {
    void runSearch(q)
  }, 220)
})

async function runSearch(q: string) {
  if (!wsId.value) return
  loading.value = true
  try {
    hits.value = await api.doc.search(wsId.value, q, 50)
    searched.value = true
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function openHit(hit: SearchHit) {
  if (!wsId.value) return
  const q = keyword.value.trim()
  ui.openSearch(false)
  if (router.currentRoute.value.path !== `/ws/${wsId.value}`) {
    await router.push(`/ws/${wsId.value}`)
  }
  const opened = await doc.open(wsId.value, hit.path)
  // Body hits carry the line; title-only hits open the note at the top.
  if (opened && hit.line > 0) ui.revealLine(hit.path, hit.line, q)
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="ui.searchOpen"
      ref="panelRef"
      class="search-finder"
      :class="{ 'search-finder--dim': dimmed }"
      :style="panelStyle"
      role="dialog"
      aria-label="查找"
      @pointerdown="onPanelPointerDown"
      @focusin="focused = true"
      @focusout="onFocusOut"
    >
      <div class="dialog-card search-card" :class="{ 'search-card--dragging': dragging }">
        <div
          ref="headerRef"
          class="search-tabs"
          :class="{ 'search-tabs--dragging': dragging }"
          @pointerdown="onHeaderPointerDown"
          @pointermove="onHeaderPointerMove"
          @pointerup="onHeaderPointerEnd"
          @pointercancel="onHeaderPointerEnd"
        >
          <button
            class="search-tab"
            :class="{ 'search-tab--active': ui.searchTab === 'note' }"
            type="button"
            role="tab"
            :aria-selected="ui.searchTab === 'note'"
            @click="switchTab('note')"
          >
            <TextSearch :size="14" />
            <span>查找</span>
          </button>
          <button
            class="search-tab"
            :class="{ 'search-tab--active': ui.searchTab === 'global' }"
            type="button"
            role="tab"
            :aria-selected="ui.searchTab === 'global'"
            @click="switchTab('global')"
          >
            <Search :size="14" />
            <span>文件查找</span>
          </button>
          <span class="search-tabs-spacer" />
          <span v-if="loading" class="search-loading">搜索中…</span>
          <button class="icon-btn" type="button" aria-label="关闭" title="关闭 (Esc)" @click="close">
            <X :size="16" />
          </button>
        </div>

        <template v-if="ui.searchTab === 'global'">
          <q-input
            ref="globalInputRef"
            v-model="keyword"
            borderless
            dense
            placeholder="搜索全部笔记的文件名或正文…"
            style="padding: 4px 6px 4px 12px"
          >
            <template #prepend><Search :size="16" class="muted" /></template>
          </q-input>
          <q-separator />
          <div class="search-results">
            <button v-for="hit in hits" :key="hit.path" class="search-hit" @click="openHit(hit)">
              <FileText :size="15" class="muted" />
              <div class="hit-body">
                <div class="hit-title truncate">{{ hit.title }}</div>
                <div class="hit-snippet truncate">{{ hit.snippet }}</div>
                <div class="hit-path truncate">{{ dirOf(hit.path) }}</div>
              </div>
            </button>
            <div v-if="searched && !hits.length && !loading" class="empty-text" style="padding: 22px">
              没有找到匹配的内容
            </div>
            <div v-else-if="!keyword" class="empty-text" style="padding: 22px; font-size: 12px">
              输入关键词搜索全部笔记；切换到「查找」可在当前文章中定位到行
            </div>
          </div>
        </template>

        <template v-else>
          <NoteFindPanel v-if="doc.current" />
          <div v-else class="empty-text" style="padding: 28px 22px; font-size: 12.5px">
            请先打开一篇文章，再使用查找
          </div>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.search-finder {
  position: fixed;
  z-index: 5500;
  pointer-events: auto;
  transition: opacity 0.16s ease;
}
/* Unfocused: ghost through the window so the note stays readable; hovering
   brings it back to almost full strength. */
.search-finder--dim {
  opacity: 0.45;
}
.search-finder--dim:hover {
  opacity: 0.92;
}

.search-card {
  padding: 0;
  overflow: hidden;
}
.search-card--dragging {
  user-select: none;
}

.search-tabs {
  display: flex;
  align-items: center;
  gap: 2px;
  height: 42px;
  padding: 0 6px 0 8px;
  border-bottom: 1px solid var(--border);
  font-family: var(--ui-font);
  cursor: grab;
  user-select: none;
  touch-action: none;
}
.search-tabs--dragging {
  cursor: grabbing;
}
.search-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 40px;
  padding: 0 12px;
  margin-bottom: -1px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--muted);
  font-family: var(--ui-font);
  font-size: 13px;
  cursor: pointer;
  transition:
    color 0.15s ease,
    border-color 0.15s ease,
    background-color 0.15s ease;
}
.search-tab:hover {
  color: var(--text);
  background: var(--surface-2);
}
.search-tab--active {
  color: var(--primary);
  border-bottom-color: var(--primary);
  font-weight: 600;
}
.search-tab--active:hover {
  color: var(--primary);
}
.search-tabs-spacer {
  flex: 1;
  align-self: stretch;
}
.search-loading {
  margin-right: 6px;
  font-size: 11.5px;
  color: var(--muted);
}
.search-results {
  max-height: 52vh;
  overflow: auto;
  padding: 6px;
}
.search-hit {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  width: 100%;
  padding: 9px 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  text-align: left;
  color: var(--text);
  cursor: pointer;
}
.search-hit:hover {
  background: var(--surface-2);
}
.hit-body {
  min-width: 0;
  flex: 1;
}
.hit-title {
  font-size: 13px;
  font-weight: 600;
}
.hit-snippet {
  font-size: 12px;
  color: var(--muted);
  margin-top: 2px;
}
.hit-path {
  font-size: 11px;
  color: var(--muted);
  opacity: 0.8;
  margin-top: 1px;
}
</style>
