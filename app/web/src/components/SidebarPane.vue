<script setup lang="ts">
import { ref } from 'vue'
import { FilePlus2, FolderPlus, RefreshCw } from 'lucide-vue-next'
import type { TreeNode } from '@/api/types'
import FileTree from './FileTree.vue'
import OutlinePane from './OutlinePane.vue'

/**
 * Left sidebar: two tabs like Typora — the file tree and the outline of the
 * open note share the same pane instead of competing for horizontal space.
 */
const props = defineProps<{
  tab: 'files' | 'outline'
}>()

const emit = defineEmits<{
  (e: 'update:tab', value: 'files' | 'outline'): void
  (e: 'refresh'): void
  (e: 'new-doc', dir: string): void
  (e: 'new-dir', parent: string): void
  (e: 'rename', node: TreeNode): void
  (e: 'delete', node: TreeNode): void
  (e: 'move-request', node: TreeNode): void
  (e: 'resolve-conflict', path: string): void
  (e: 'open-image', node: TreeNode): void
  (e: 'outline-select', index: number): void
}>()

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
  <div class="sidebar-pane">
    <div class="pane-header sidebar-head">
      <div class="sidebar-tabs" role="tablist" aria-label="侧边栏">
        <button
          type="button"
          role="tab"
          class="sidebar-tab"
          :class="{ 'is-active': props.tab === 'files' }"
          :aria-selected="props.tab === 'files'"
          @click="emit('update:tab', 'files')"
        >
          文件
        </button>
        <button
          type="button"
          role="tab"
          class="sidebar-tab"
          :class="{ 'is-active': props.tab === 'outline' }"
          :aria-selected="props.tab === 'outline'"
          @click="emit('update:tab', 'outline')"
        >
          大纲
        </button>
      </div>
      <div class="topbar-spacer" />
      <template v-if="props.tab === 'files'">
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
      </template>
    </div>

    <FileTree
      v-if="props.tab === 'files'"
      @new-doc="emit('new-doc', $event)"
      @new-dir="emit('new-dir', $event)"
      @rename="emit('rename', $event)"
      @delete="emit('delete', $event)"
      @move-request="emit('move-request', $event)"
      @resolve-conflict="emit('resolve-conflict', $event)"
      @open-image="emit('open-image', $event)"
    />
    <OutlinePane v-else @select="emit('outline-select', $event)" />
  </div>
</template>

<style scoped>
.sidebar-pane {
  flex: 1;
  min-height: 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
}

.sidebar-head {
  padding-left: 12px;
  padding-right: 8px;
  gap: 4px;
}

.sidebar-tabs {
  display: flex;
  align-items: stretch;
  gap: 20px;
  height: 100%;
}

/* Typora-style tab: quiet when idle, bold with a bar under it when active. */
.sidebar-tab {
  position: relative;
  height: 100%;
  padding: 0 1px;
  border: none;
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: color 0.15s ease;
}

.sidebar-tab:hover {
  color: var(--text);
}

.sidebar-tab.is-active {
  color: var(--text);
  font-weight: 650;
}

.sidebar-tab.is-active::after {
  content: '';
  position: absolute;
  left: -2px;
  right: -2px;
  bottom: 7px;
  height: 2.5px;
  border-radius: 2px;
  background: var(--text);
}

.is-spinning svg {
  animation: sidebar-refresh-spin 0.7s ease;
}

@keyframes sidebar-refresh-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
</style>
