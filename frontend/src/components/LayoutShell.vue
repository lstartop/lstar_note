<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Menu } from 'lucide-vue-next'

/**
 * Responsive frame: three columns on desktop, single column + drawer on mobile
 * (spec section 8). The sidebar width is draggable and remembered.
 */
const props = defineProps<{
  drawer: boolean
  asideVisible?: boolean
  sidebarWidth: number
}>()

const emit = defineEmits<{
  (e: 'update:drawer', value: boolean): void
  (e: 'update:sidebarWidth', value: number): void
}>()

const resizing = ref(false)
const viewportWidth = ref(window.innerWidth)

// Collapse the tree pane entirely; remembered across sessions like the width.
const collapsed = ref(localStorage.getItem('mdgn.sidebarCollapsed') === '1')
function toggleCollapsed() {
  collapsed.value = !collapsed.value
  localStorage.setItem('mdgn.sidebarCollapsed', collapsed.value ? '1' : '0')
}
const effectiveWidth = computed(() => (collapsed.value ? 0 : props.sidebarWidth))
// Mobile drawer: a phone panel, not a second screen. Capped so a file tree
// still leaves the page visible behind it, and never wider than ~3/4 of the
// viewport on small handsets.
const drawerWidth = computed(() => Math.min(272, Math.round(viewportWidth.value * 0.76)))

function onResize() {
  viewportWidth.value = window.innerWidth
}

onMounted(() => window.addEventListener('resize', onResize))
onUnmounted(() => window.removeEventListener('resize', onResize))

const widthStyle = computed(() => ({ width: `${effectiveWidth.value}px` }))

function startResize(event: MouseEvent) {
  event.preventDefault()
  resizing.value = true
  const startX = event.clientX
  const startWidth = props.sidebarWidth

  const onMove = (moveEvent: MouseEvent) => {
    const next = Math.min(340, Math.max(220, startWidth + (moveEvent.clientX - startX)))
    emit('update:sidebarWidth', next)
  }
  const onUp = () => {
    resizing.value = false
    window.removeEventListener('mousemove', onMove)
    window.removeEventListener('mouseup', onUp)
    localStorage.setItem('mdgn.sidebarWidth', String(props.sidebarWidth))
  }
  window.addEventListener('mousemove', onMove)
  window.addEventListener('mouseup', onUp)
}
</script>

<template>
  <div class="app-shell" :class="{ 'sidebar--resizing': resizing }">
    <div class="topbar">
      <!-- The drawer now starts below the top bar, so this button stays
           reachable: tapping it again closes the drawer. -->
      <button
        class="icon-btn only-mobile"
        :aria-label="drawer ? '关闭文件列表' : '打开文件列表'"
        :aria-expanded="drawer"
        @click="emit('update:drawer', !drawer)"
      >
        <Menu :size="18" />
      </button>
      <slot name="toolbar" />
    </div>

    <div class="content-row">
      <aside class="sidebar only-desktop" :class="{ 'sidebar--collapsed': collapsed }" :style="widthStyle">
        <slot name="sidebar" />
      </aside>
      <div class="resize-handle only-desktop" role="separator" @mousedown="startResize">
        <button
          class="collapse-btn"
          type="button"
          :aria-label="collapsed ? '展开文件列表' : '收起文件列表'"
          :title="collapsed ? '展开文件列表' : '收起文件列表'"
          @mousedown.stop
          @click="toggleCollapsed"
        >
          <!-- Tall thin chevron drawn by hand: lucide icons cannot stretch. -->
          <svg v-if="collapsed" viewBox="0 0 10 24" width="9" height="22" aria-hidden="true">
            <path d="M2.5 2 L7.5 12 L2.5 22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
          <svg v-else viewBox="0 0 10 24" width="9" height="22" aria-hidden="true">
            <path d="M7.5 2 L2.5 12 L7.5 22" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
      </div>
      <div class="main-pane">
        <slot />
      </div>
      <aside v-if="asideVisible" class="catalog-pane only-desktop">
        <slot name="aside" />
      </aside>

      <!-- The drawer lives inside the content row on purpose: the safe-area
           shell already keeps this box clear of the status and navigation bars,
           so the panel can never slide under them (a fixed overlay used to). -->
      <transition name="drawer-slide">
        <div v-if="drawer" class="mobile-drawer-root">
          <div class="mobile-drawer-mask" @click="emit('update:drawer', false)" />
          <aside class="mobile-drawer-panel" :style="{ width: `${drawerWidth}px` }">
            <slot name="sidebar" />
          </aside>
        </div>
      </transition>
    </div>
  </div>
</template>

<style scoped>
/* Positioning context for the drawer, so it stops at the top bar instead of
   the viewport edge (and thus never overlaps the status bar). */
.content-row {
  position: relative;
}
</style>
