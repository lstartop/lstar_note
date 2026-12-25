<script setup lang="ts">
import { nextTick, onUnmounted, ref, watch, type Component } from 'vue'
import { Bold, Code, Highlighter, List, ListOrdered } from 'lucide-vue-next'

/**
 * Right-click menu for text selected in the editor. A browser would show its
 * own menu here (back / reload / inspect), which is useless while writing;
 * this one keeps the five formatting commands used most while writing and
 * leaves the rest to the toolbar. The action ids match md-editor's
 * ToolDirective names, so the owner can forward them straight to
 * `execCommand`.
 */
const props = defineProps<{
  open: boolean
  x: number
  y: number
}>()

const emit = defineEmits<{
  (e: 'select', action: string): void
  (e: 'close'): void
}>()

interface MenuItem {
  id: string
  label: string
  hint?: string
  icon: Component
}

const groups: MenuItem[][] = [
  [
    { id: 'bold', label: '加粗', hint: 'Ctrl+B', icon: Bold },
    { id: 'mark', label: '高亮', icon: Highlighter },
    { id: 'codeRow', label: '行内代码', icon: Code }
  ],
  [
    { id: 'unorderedList', label: '无序列表', icon: List },
    { id: 'orderedList', label: '有序列表', icon: ListOrdered }
  ]
]

const menuEl = ref<HTMLElement | null>(null)
const pos = ref({ left: 0, top: 0 })

/** Keep the whole menu inside the window, flipping towards the cursor when
 *  the click is close to the right or bottom edge. */
async function place() {
  await nextTick()
  const el = menuEl.value
  const pad = 8
  const w = el?.offsetWidth ?? 220
  const h = el?.offsetHeight ?? 320
  let left = props.x
  let top = props.y
  if (left + w + pad > window.innerWidth) left = Math.max(pad, props.x - w)
  if (top + h + pad > window.innerHeight) top = Math.max(pad, window.innerHeight - h - pad)
  pos.value = { left, top }
}

function onDocMouseDown(event: MouseEvent) {
  const el = menuEl.value
  if (el && event.target instanceof Node && el.contains(event.target)) return
  emit('close')
}
function onDocKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.stopPropagation()
    emit('close')
  }
}
function onDismiss() {
  emit('close')
}

function bindDismiss() {
  window.addEventListener('mousedown', onDocMouseDown, true)
  window.addEventListener('keydown', onDocKeyDown, true)
  window.addEventListener('scroll', onDismiss, true)
  window.addEventListener('resize', onDismiss)
  window.addEventListener('blur', onDismiss)
}
function unbindDismiss() {
  window.removeEventListener('mousedown', onDocMouseDown, true)
  window.removeEventListener('keydown', onDocKeyDown, true)
  window.removeEventListener('scroll', onDismiss, true)
  window.removeEventListener('resize', onDismiss)
  window.removeEventListener('blur', onDismiss)
}

watch(
  () => [props.open, props.x, props.y] as const,
  ([open]) => {
    if (open) {
      void place()
      bindDismiss()
    } else {
      unbindDismiss()
    }
  }
)

onUnmounted(unbindDismiss)

function pick(id: string) {
  emit('select', id)
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      ref="menuEl"
      class="selection-menu"
      role="menu"
      :style="{ left: `${pos.left}px`, top: `${pos.top}px` }"
      @contextmenu.prevent
    >
      <template v-for="(group, gi) in groups" :key="gi">
        <div v-if="gi" class="selection-menu-sep" />
        <button
          v-for="item in group"
          :key="item.id"
          class="selection-menu-item"
          type="button"
          role="menuitem"
          @click="pick(item.id)"
        >
          <component :is="item.icon" :size="15" />
          <span class="selection-menu-label">{{ item.label }}</span>
          <span v-if="item.hint" class="selection-menu-hint">{{ item.hint }}</span>
        </button>
      </template>
    </div>
  </Teleport>
</template>

<style scoped>
.selection-menu {
  position: fixed;
  z-index: 5800;
  min-width: 212px;
  max-height: min(72vh, 540px);
  overflow-y: auto;
  padding: 6px;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: 12px;
  box-shadow: 0 12px 32px rgba(0, 0, 0, 0.18);
  font-family: var(--ui-font);
}
.selection-menu-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 30px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--text);
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
}
.selection-menu-item:hover,
.selection-menu-item:focus-visible {
  background: var(--surface-2);
  outline: none;
}
.selection-menu-item svg {
  flex: none;
  color: var(--muted);
}
.selection-menu-label {
  flex: 1;
  white-space: nowrap;
}
.selection-menu-hint {
  flex: none;
  color: var(--muted);
  font-size: 11px;
}
.selection-menu-sep {
  height: 1px;
  margin: 4px 6px;
  background: var(--border);
}
</style>
