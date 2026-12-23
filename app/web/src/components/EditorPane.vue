<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { LocalStorage } from 'quasar'
import { MdEditor, type ExposeParam, type ToolbarNames } from 'md-editor-v3'
import { ExportPDF, Mark } from '@vavt/v3-extension'
import {
  ArrowUp,
  Check,
  Columns2,
  FileCode2,
  FilePlus2,
  FileText,
  ListTree,
  Pencil,
  Printer,
  Save
} from 'lucide-vue-next'
import { api } from '@/api/client'
import { noteRelativeAsset, setAssetContext } from '@/markdown'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useDocStore } from '@/stores/doc'
import { useGitStore } from '@/stores/git'
import { useTreeStore } from '@/stores/tree'
import { useWorkspaceStore } from '@/stores/workspace'

const emit = defineEmits<{
  (e: 'rename'): void
  (e: 'open-sidebar'): void
  (e: 'new-doc'): void
}>()

const ui = useUiStore()
const doc = useDocStore()
const git = useGitStore()
const tree = useTreeStore()
const workspace = useWorkspaceStore()

const editorRef = ref<ExposeParam | null>(null)

/**
 * Formatting lives in the toolbar and fills it from the left; the document
 * commands (save / export / preview / catalog) sit in the document header.
 * `0` is the official Mark widget (highlight) from @vavt/v3-extension; `1`
 * (ExportPDF) stays mounted at the end but is visually hidden — the header's
 * export button clicks it programmatically so its preview dialog opens.
 */
const desktopToolbars: ToolbarNames[] = [
  'bold',
  'underline',
  'italic',
  'strikeThrough',
  0,
  '-',
  'title',
  'sub',
  'sup',
  'quote',
  'unorderedList',
  'orderedList',
  'task',
  '-',
  'codeRow',
  'code',
  'link',
  'image',
  'table',
  'mermaid',
  'katex',
  '-',
  'revoke',
  'next',
  'prettier',
  1
]

/**
 * Phones get exactly the same formatting toolbar as the desktop build: the bar
 * scrolls horizontally, so keeping the two in sync costs nothing and avoids a
 * second, drifting definition of "the everyday commands". The preview toggles
 * that used to be appended here now live in the document header, where the
 * desktop build already puts them.
 */
const toolbars = desktopToolbars

const content = computed({
  get: () => doc.content,
  set: (value: string) => doc.setContent(value)
})

const title = computed(() => doc.current?.title || '')
// The header must never expose the timestamp suffix, so only the folder is shown.
const docLocation = computed(() => {
  const p = doc.current?.path || ''
  const idx = p.lastIndexOf('/')
  return idx < 0 ? '根目录' : p.slice(0, idx)
})
const dirtyMark = computed(() => (doc.dirty ? '•' : ''))

/* ------------------------------ view state ------------------------------ */

/** Editing / split / read-only / HTML preview — the four modes the header offers. */
type ViewMode = 'edit' | 'split' | 'read' | 'html'
const VIEW_MODE_KEY = 'mdgn.viewMode'

/** The reading mode is a per-device preference, so it survives a restart.
 *  Unknown or missing values fall back to the platform default below. */
function savedViewMode(): ViewMode | '' {
  const raw = LocalStorage.getItem(VIEW_MODE_KEY)
  return raw === 'edit' || raw === 'split' || raw === 'read' || raw === 'html' ? raw : ''
}

const initialMode = savedViewMode()
const defaultPreview = initialMode ? initialMode !== 'edit' : !ui.isMobile

const previewOn = ref(defaultPreview)
const previewOnlyOn = ref(initialMode === 'read')
const htmlPreviewOn = ref(initialMode === 'html')
const catalogOn = ref(false)
const pageFullOn = ref(false)

/** Code blocks longer than this fold on their own; the reader can still open
 *  them from the block header. 100 lines keeps everyday snippets fully visible
 *  instead of hiding most of them behind a fold. */
const CODE_FOLD_THRESHOLD = 100

/** What the reader picked. md-editor re-creates its content component whenever
 *  the document changes, which resets its own flags, so the intent lives here
 *  and is replayed after every remount. */
const want = reactive({
  preview: defaultPreview,
  previewOnly: initialMode === 'read',
  html: initialMode === 'html',
  catalog: false
})
let viewRestoring = false

/** Records the mode the editor is actually in, so the next launch starts there. */
function rememberViewMode() {
  const mode: ViewMode = want.html
    ? 'html'
    : want.previewOnly
      ? 'read'
      : want.preview
        ? 'split'
        : 'edit'
  LocalStorage.set(VIEW_MODE_KEY, mode)
}

/** Every view command is driven with an explicit target state, so the button
 *  highlight never desyncs from what the editor actually shows. */
function setPreview(next: boolean) {
  want.preview = next
  editorRef.value?.togglePreview(next)
  previewOn.value = next
}
function setPreviewOnly(next: boolean) {
  want.previewOnly = next
  editorRef.value?.togglePreviewOnly(next)
  previewOnlyOn.value = next
  if (next) previewOn.value = true
}
function setHtmlPreview(next: boolean) {
  want.html = next
  // HTML preview lives in the rendered half, so that half must be on screen.
  if (next && !want.preview) setPreview(true)
  editorRef.value?.toggleHtmlPreview(next)
  htmlPreviewOn.value = next
  // Leaving HTML preview returns to the reader's split / edit choice; without
  // this the editor would stay on the html half with no preview at all.
  if (!next) setPreview(want.preview)
}
function setCatalog(next: boolean) {
  want.catalog = next
  editorRef.value?.toggleCatalog(next)
  catalogOn.value = next
}
function setPageFull(next: boolean) {
  editorRef.value?.togglePageFullscreen(next)
  pageFullOn.value = next
}

/* ----------------------------- mode persistence ---------------------------- */

const wait = (ms: number) => new Promise((resolve) => window.setTimeout(resolve, ms))

/**
 * Replays the reader's mode onto whatever editor instance is on screen. Called
 * after every content remount so a fresh instance never paints in the wrong
 * mode for a frame (a flash from split to read-only looked like a double click).
 */
function applyViewMode() {
  const editor = editorRef.value
  if (!editor) return
  if (want.previewOnly) {
    editor.togglePreviewOnly(true)
    previewOn.value = true
    previewOnlyOn.value = true
    return
  }
  editor.togglePreviewOnly(false)
  previewOnlyOn.value = false
  if (want.html) {
    editor.toggleHtmlPreview(true)
    htmlPreviewOn.value = true
    return
  }
  editor.toggleHtmlPreview(false)
  htmlPreviewOn.value = false
  editor.togglePreview(want.preview)
  previewOn.value = want.preview
}

/**
 * The editor is keyed by document path, so opening another note builds a fresh
 * instance with fresh content (md-editor's incremental swap loses the preview
 * text and scroll box in read-only mode). `onRemount` re-applies the mode as
 * soon as that instance exists; this loop only covers the rare case where the
 * flags are reset once the content lands.
 */
async function restoreViewMode() {
  if (!doc.current) return
  viewRestoring = true
  try {
    for (let attempt = 0; attempt < 3; attempt++) {
      await wait(attempt === 0 ? 0 : 90)
      applyViewMode()
    }
  } finally {
    if (want.catalog) {
      editorRef.value?.toggleCatalog(true)
      catalogOn.value = true
    }
    // Let the freshly mounted instance finish emitting its default state before
    // the mirroring handlers are allowed to overwrite the reader's choice again.
    window.setTimeout(() => (viewRestoring = false), 200)
  }
}

watch(
  () => doc.current?.path,
  () => {
    void restoreViewMode()
  }
)

/* ------------------------------ first paint ------------------------------ */

/**
 * The very first editor of a session is the only one that can still show the
 * wrong half: the restored mode is replayed by `onRemount`, and the preview
 * itself only renders after md-editor's render delay. Keep the pane invisible
 * until both have happened, so the first frame the reader sees is already the
 * mode they left the app in. Later note switches are handled by the read-only
 * CSS alone, so this gate never hides a switch.
 */
const paneReady = ref(false)
let paneFrame = 0

function revealFirstPaint() {
  if (paneReady.value) return
  const started = performance.now()
  const tick = () => {
    if (paneReady.value) return
    const preview = document.querySelector<HTMLElement>('.editor-host .md-editor-preview')
    const rendered = !!preview && preview.childElementCount > 0
    if (rendered || performance.now() - started > 600) {
      // Two frames: let the replayed mode and the first layout settle before
      // the pane becomes visible, so no intermediate state is ever painted.
      paneFrame = requestAnimationFrame(() => {
        paneFrame = requestAnimationFrame(() => (paneReady.value = true))
      })
      return
    }
    paneFrame = requestAnimationFrame(tick)
  }
  paneFrame = requestAnimationFrame(tick)
}

/* ------------------------------ scroll helpers ---------------------------- */

const showBackTop = ref(false)

let scrollSyncSource: 'editor' | 'preview' | '' = ''
let scrollSyncUntil = 0

/**
 * Split view keeps the editor and the preview at the same reading position.
 * md-editor's own `scrollAuto` cannot be used for this: its content component
 * copies the prop once at mount, so turning it off at runtime leaves the sync
 * listener attached. In read-only mode that listener measures the hidden
 * editor (0px tall) and drags the preview back to the top on every wheel.
 */
function syncPaneScroll(el: HTMLElement) {
  if (!want.preview || want.html || want.previewOnly) return
  const isEditor = el.classList.contains('cm-scroller')
  const isPreview = el.classList.contains('md-editor-preview-wrapper')
  if (!isEditor && !isPreview) return
  const which = isEditor ? 'editor' : 'preview'
  const now = performance.now()
  // The mirrored scroll event fired by this sync must not bounce back.
  if (scrollSyncSource && scrollSyncSource !== which && now < scrollSyncUntil) return
  const host = el.closest('.editor-host')
  if (!host) return
  const other = host.querySelector<HTMLElement>(
    isEditor ? '.md-editor-preview-wrapper' : '.cm-scroller'
  )
  if (!other) return
  const fromMax = el.scrollHeight - el.clientHeight
  const toMax = other.scrollHeight - other.clientHeight
  if (fromMax <= 0 || toMax <= 0) return
  const top = Math.round((el.scrollTop / fromMax) * toMax)
  if (Math.abs(other.scrollTop - top) <= 1) return
  scrollSyncSource = which
  scrollSyncUntil = now + 80
  other.scrollTop = top
}

/** Tracks the active scroller so the back-to-top button only appears on demand. */
function onPaneScroll(event: Event) {
  const el = event.target as HTMLElement
  if (!el?.classList) return
  if (el.classList.contains('md-editor-preview-wrapper') || el.classList.contains('cm-scroller')) {
    showBackTop.value = el.scrollTop > 280
    syncPaneScroll(el)
  }
}

function backToTop() {
  const scrollers = document.querySelectorAll<HTMLElement>(
    '.editor-host .md-editor-preview-wrapper, .editor-host .cm-scroller'
  )
  scrollers.forEach((el) => {
    if (el.scrollTop > 0) el.scrollTo({ top: 0, behavior: 'smooth' })
  })
  showBackTop.value = false
}

// Previews resolve relative image paths against the note folder, so keep the
// renderer's asset context in sync with the open document.
watch(
  () => [workspace.currentId, doc.current?.path] as const,
  ([wsId, path]) => setAssetContext(wsId, path || ''),
  { immediate: true }
)
const conflict = computed(() => doc.current?.gitState === 'conflict')

let boundEditor: ExposeParam | null = null

/**
 * The editor only exists once a document is open (and is rebuilt for every
 * document), so the event mirroring has to be attached to each new instance.
 */
function bindEditorApi() {
  const editor = editorRef.value
  if (!editor || editor === boundEditor) return
  boundEditor = editor
  // Mirror state changed from the outside (mobile toolbar, ESC from fullscreen).
  // While a remount is being repaired, the reported state is the editor's own
  // reset and must not overwrite what the reader picked.
  editor.on('preview', (status) => {
    previewOn.value = status
    if (viewRestoring) return
    want.preview = status
    rememberViewMode()
  })
  editor.on('previewOnly', (status) => {
    previewOnlyOn.value = status
    if (viewRestoring) return
    want.previewOnly = status
    rememberViewMode()
  })
  editor.on('htmlPreview', (status) => {
    htmlPreviewOn.value = status
    if (viewRestoring) return
    want.html = status
    rememberViewMode()
  })
  editor.on('catalog', (status) => {
    catalogOn.value = status
    if (!viewRestoring) want.catalog = status
  })
  editor.on('pageFullscreen', (status) => (pageFullOn.value = status))
  // The fresh instance starts in md-editor's own default mode; replay the
  // reader's choice right away instead of waiting for the first remount event.
  applyViewMode()
  watchPreviewHeight()
}

let previewObserver: ResizeObserver | null = null
let previewFrame = 0

/**
 * md-editor only recalculates its custom scrollbar on scroll and on window
 * resize, so content that grows in place — a folded code block opened from its
 * header, a picture finishing its load — leaves a stale thumb. On a phone that
 * looks like a scrollbar that cannot be dragged. Nudge the scrollbar's own
 * listener once per frame whenever the preview changes height.
 */
function watchPreviewHeight() {
  previewObserver?.disconnect()
  previewObserver = null
  const preview = document.querySelector<HTMLElement>('.editor-host .md-editor-preview')
  if (!preview || typeof ResizeObserver === 'undefined') return
  previewObserver = new ResizeObserver(() => {
    if (previewFrame) return
    previewFrame = requestAnimationFrame(() => {
      previewFrame = 0
      const wrapper = document.querySelector<HTMLElement>('.editor-host .md-editor-preview-wrapper')
      // The custom scrollbar listens for `scroll` on the wrapper it wraps, and
      // recalculates the thumb there — no scroll position is touched.
      wrapper?.dispatchEvent(new Event('scroll'))
    })
  })
  previewObserver.observe(preview)
}

watch(editorRef, () => {
  bindEditorApi()
  revealFirstPaint()
}, { flush: 'post' })

onMounted(() => {
  bindEditorApi()
  // Phones have no room for a split view, so start in edit-only mode there —
  // unless the reader already chose a mode that is being restored.
  if (!initialMode && ui.isMobile) setPreview(false)
  window.addEventListener('mdgn:export-pdf', openExportPdf)
  window.addEventListener('keydown', onKeydown, true)
})

onUnmounted(() => {
  window.removeEventListener('mdgn:export-pdf', openExportPdf)
  window.removeEventListener('keydown', onKeydown, true)
  previewObserver?.disconnect()
  if (previewFrame) cancelAnimationFrame(previewFrame)
  if (paneFrame) cancelAnimationFrame(paneFrame)
})

/** Escape leaves both the in-window and the native fullscreen view. */
function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  if (!pageFullOn.value) return
  const target = event.target as HTMLElement | null
  // A dialog / menu owns Escape while it is open.
  if (target?.closest?.('.q-dialog, .q-menu, .md-editor-dropdown, .md-editor-modal')) return
  if (pageFullOn.value) setPageFull(false)
}

/**
 * The command palette dispatches this event; forward it to the official
 * ExportPDF widget so its preview dialog opens. That widget owns the whole
 * export flow (preview -> print -> save as PDF), exactly like the upstream demo.
 */
function openExportPdf() {
  const button = document.querySelector<HTMLElement>(
    '.editor-host .md-editor-toolbar-item[title="导出为PDF"]'
  )
  button?.click()
}

function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

/** Uploads pictures through the asset service and inserts relative references. */
async function onUploadImg(files: File[], callback: (urls: string[]) => void) {
  const wsId = workspace.currentId
  if (!wsId) {
    callback([])
    return
  }
  const docPath = doc.current?.path || ''
  const urls: string[] = []
  for (const file of files) {
    if (file.size > 10 * 1024 * 1024) {
      toast('negative', `${file.name} 超过 10MB，已跳过`)
      continue
    }
    try {
      const base64 = await fileToBase64(file)
      // The backend mirrors the note folder and prefixes the image name with the
      // note id, so an image always sits next to (and is named after) its note.
      const res = await api.asset.save(wsId, docPath, file.name, base64)
      urls.push(noteRelativeAsset(docPath, res.path))
    } catch (err) {
      toastError(err)
    }
  }
  callback(urls)
  if (urls.length) {
    toast('positive', `已插入 ${urls.length} 张图片`)
    void tree.refresh(wsId)
    void git.refreshQuiet(wsId)
  }
}

/** The toolbar's save button always writes, even when nothing is dirty. */
function onSaveClick() {
  void doc.saveNow(true)
}

// The workspace top bar hosts the page-fullscreen command and the read-only
// preview toggle; expose them so it can drive them and mirror their state on
// its own buttons.
defineExpose({ setPageFull, pageFullOn, setPreviewOnly, previewOnlyOn })

const saveHint = computed(() => {
  if (!doc.current) return ''
  if (doc.saveError) return `保存失败·${doc.saveError}`
  if (doc.saving) return '保存中…'
  if (doc.dirty) return '未保存'
  if (doc.lastSavedAt) {
    const d = new Date(doc.lastSavedAt)
    return `已保存 ${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  }
  return ''
})
</script>

<template>
  <div class="editor-pane">
    <!-- Nothing is auto-created: the reader names the note in a dialog first,
         so an empty folder never leaves "未命名" files behind. -->
    <div v-if="!doc.current" class="empty-state">
      <div class="empty-card">
        <div class="empty-icon"><FileText :size="24" /></div>
        <div class="empty-title">还没有打开的文章</div>
        <div class="empty-text">新建一篇 Markdown，文件会直接写入本地文件夹。</div>
        <div class="empty-actions">
          <q-btn unelevated color="primary" no-caps @click="emit('new-doc')">
            <FilePlus2 :size="15" style="margin-right: 6px" />
            新建文章
          </q-btn>
          <q-btn
            flat
            color="primary"
            no-caps
            class="only-mobile"
            @click="emit('open-sidebar')"
          >
            打开文件列表
          </q-btn>
        </div>
      </div>
    </div>

    <template v-else>
      <div class="pane-header doc-header">
        <div class="doc-heading">
          <span class="doc-title truncate">{{ title }}{{ dirtyMark }}</span>
          <span class="doc-path truncate" :title="docLocation">{{ docLocation }}</span>
          <button
            class="icon-btn doc-rename only-desktop"
            aria-label="重命名"
            title="重命名"
            @click="emit('rename')"
          >
            <Pencil :size="13" />
          </button>
        </div>
        <span v-if="conflict" class="branch-chip" style="border-color: var(--danger); color: var(--danger)">
          冲突待处理
        </span>
        <span class="topbar-spacer" />

        <div class="doc-tools">
          <button
            v-show="!previewOnlyOn"
            class="icon-btn"
            aria-label="保存"
            title="保存"
            @click="onSaveClick"
          >
            <Save :size="16" />
          </button>
          <button
            v-show="!previewOnlyOn"
            class="icon-btn"
            :class="{ 'icon-btn--active': previewOn }"
            :aria-label="previewOn ? '关闭预览' : '打开预览'"
            :title="previewOn ? '关闭预览' : '打开预览'"
            @click="setPreview(!previewOn)"
          >
            <Columns2 :size="16" />
          </button>
          <button
            v-show="!previewOnlyOn"
            class="icon-btn only-desktop"
            :class="{ 'icon-btn--active': htmlPreviewOn }"
            :aria-label="htmlPreviewOn ? '关闭 HTML 预览' : 'HTML 预览'"
            :title="htmlPreviewOn ? '关闭 HTML 预览' : 'HTML 预览'"
            @click="setHtmlPreview(!htmlPreviewOn)"
          >
            <FileCode2 :size="16" />
          </button>
          <button
            v-show="!previewOnlyOn"
            class="icon-btn only-desktop"
            aria-label="导出为PDF"
            title="导出为PDF"
            @click="openExportPdf"
          >
            <Printer :size="16" />
          </button>
          <button
            class="icon-btn"
            :class="{ 'icon-btn--active': catalogOn }"
            :aria-label="catalogOn ? '关闭目录' : '目录'"
            :title="catalogOn ? '关闭目录' : '目录'"
            @click="setCatalog(!catalogOn)"
          >
            <ListTree :size="16" />
          </button>
        </div>
      </div>

      <div
        class="editor-host"
        :class="{ 'is-readonly': want.previewOnly, 'is-booting': !paneReady }"
        @scroll.capture="onPaneScroll"
      >
        <!-- md-editor's built-in scroll sync is disabled: its prop is only
             read when the content mounts, so disabling it later leaves a
             stale handler that locks the read-only preview. EditorPane syncs
             the editor and preview itself only in split view. -->
        <MdEditor
          id="md-editor"
          ref="editorRef"
          :key="doc.current?.path || 'no-doc'"
          v-model="content"
          :theme="ui.effectiveTheme"
          :preview-theme="ui.previewTheme"
          :code-theme="ui.codeTheme"
          :preview="want.html ? false : want.preview"
          :html-preview="want.html"
          :auto-fold-threshold="CODE_FOLD_THRESHOLD"
          :scroll-auto="false"
          :toolbars="toolbars"
          :footers="[]"
          :no-prettier="false"
          :no-upload-img="false"
          :show-code-row-number="false"
          :on-save="onSaveClick"
          language="zh-CN"
          :placeholder="'开始写点什么…'"
          @on-upload-img="onUploadImg"
          @on-save="onSaveClick"
          @on-remount="applyViewMode"
        >
          <template #defToolbars>
            <Mark title="高亮" />
            <ExportPDF :model-value="content" />
          </template>
        </MdEditor>
      </div>

      <transition name="back-top">
        <button
          v-if="showBackTop"
          class="back-to-top"
          type="button"
          aria-label="回到顶部"
          title="回到顶部"
          @click="backToTop"
        >
          <ArrowUp :size="16" />
        </button>
      </transition>

      <div class="status-line">
        <span>{{ doc.content.length }} 字符</span>
        <span>·</span>
        <span>{{ (doc.content.match(/^#+\s/gm) || []).length }} 个标题</span>
        <span class="topbar-spacer" />
        <span v-if="saveHint" class="save-hint" :class="{ 'text-negative': doc.saveError }">
          <Check v-if="!doc.dirty && !doc.saving && !doc.saveError" :size="13" />
          {{ saveHint }}
        </span>
      </div>
    </template>
  </div>
</template>

<style scoped>
/* The ExportPDF widget must stay mounted for the header's export button to
   trigger its preview dialog, but its toolbar slot is hidden from view
   (visibility, not display, so programmatic clicks still position right). */
.editor-host :deep(.md-editor-toolbar-item[title='导出为PDF']) {
  visibility: hidden;
  pointer-events: none;
}
.doc-header {
  gap: 6px;
}
/* The heading owns whatever the tools leave over: the title gets the full
   width it needs and the path gives way first (it is belt-and-braces anyway —
   the sidebar already shows the tree). */
.doc-header .topbar-spacer {
  flex: 0 0 auto;
  width: 2px;
}
.doc-heading {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  flex: 1 1 auto;
}
.doc-title {
  font-size: 16px;
  font-weight: 650;
  line-height: 1.2;
  flex: 0 1 auto;
  min-width: 0;
  max-width: 100%;
}
/* Nothing exists on disk yet, so the way in is one explicit, named action. */
.empty-actions {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  margin-top: 4px;
}
/* Rename is a title-level action, so it only shows while the heading is hovered
   and keeps its slot to avoid shifting the path when it appears. */
.doc-rename {
  width: 22px;
  height: 22px;
  opacity: 0;
  flex-shrink: 0;
}
.doc-heading:hover .doc-rename,
.doc-rename:focus-visible {
  opacity: 1;
}
.doc-path {
  font-size: 11.5px;
  color: var(--muted);
  min-width: 0;
  flex: 0 1 auto;
  max-width: 42%;
}
.save-hint {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-size: 12px;
  margin-right: 4px;
  white-space: nowrap;
}
.doc-tools {
  display: inline-flex;
  align-items: center;
  gap: 1px;
}
/* Phones: the header also holds save / split / catalog, so the path is dropped
   to a short tail and the title keeps the rest of the row. */
@media (max-width: 767px) {
  .doc-heading {
    gap: 5px;
  }
  .doc-title {
    font-size: 15px;
  }
  .doc-path {
    font-size: 11px;
    max-width: 34%;
  }
}
/* Floating "back to top" sits above the status line, out of the text column. */
.back-to-top {
  position: absolute;
  right: 26px;
  bottom: 42px;
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--muted);
  cursor: pointer;
  box-shadow: var(--shadow-card);
  z-index: 30;
  transition: color 0.15s ease, border-color 0.15s ease, transform 0.15s ease;
}
.back-to-top:hover {
  color: var(--primary);
  border-color: var(--primary);
  transform: translateY(-1px);
}
.back-top-enter-active,
.back-top-leave-active {
  transition: opacity 0.16s ease, transform 0.16s ease;
}
.back-top-enter-from,
.back-top-leave-to {
  opacity: 0;
  transform: translateY(4px);
}
</style>
