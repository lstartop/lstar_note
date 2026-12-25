<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { ListTree } from 'lucide-vue-next'
import { useDocStore } from '@/stores/doc'
import { useOutlineStore } from '@/stores/outline'

const emit = defineEmits<{
  (e: 'select', index: number): void
}>()

const doc = useDocStore()
const outline = useOutlineStore()
const listEl = ref<HTMLElement | null>(null)

/**
 * Keeps the highlighted heading inside the visible part of a long outline
 * while the article scrolls, without touching the editor's own scroll box.
 */
watch(
  () => outline.active,
  async (index) => {
    await nextTick()
    const list = listEl.value
    if (!list || index < 0) return
    const el = list.querySelector<HTMLElement>(`[data-outline-index="${index}"]`)
    if (!el) return
    const top = el.offsetTop
    const bottom = top + el.offsetHeight
    if (top < list.scrollTop) list.scrollTop = top - 6
    else if (bottom > list.scrollTop + list.clientHeight) list.scrollTop = bottom - list.clientHeight + 6
  }
)
</script>

<template>
  <div v-if="!doc.current" class="outline-empty">
    <div class="empty-card" style="padding: 28px 10px">
      <div class="empty-icon"><ListTree :size="22" /></div>
      <div class="empty-title">还没有打开的文章</div>
      <div class="empty-text">打开一篇文章后，它的标题会列在这里。</div>
    </div>
  </div>

  <div v-else-if="outline.items.length === 0" class="outline-empty">
    <div class="empty-card" style="padding: 28px 10px">
      <div class="empty-icon"><ListTree :size="22" /></div>
      <div class="empty-title">这篇文章还没有标题</div>
      <div class="empty-text">用「# 标题」写下的行会出现在大纲里，点击即可跳转。</div>
    </div>
  </div>

  <nav v-else ref="listEl" class="outline-scroll" aria-label="文章大纲">
    <button
      v-for="(item, index) in outline.items"
      :key="`${index}-${item.text}`"
      type="button"
      class="outline-item"
      :class="{ 'is-active': outline.active === index }"
      :style="{ paddingLeft: `${10 + (item.level - 1) * 14}px` }"
      :title="item.text"
      :data-outline-index="index"
      @click="emit('select', index)"
    >
      <span class="outline-text">{{ item.text }}</span>
    </button>
  </nav>
</template>

<style scoped>
.outline-empty {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  padding: 0 8px;
  overflow-y: auto;
}

.outline-scroll {
  position: relative;
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  padding: 8px 8px 16px;
}

.outline-item {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: 30px;
  padding: 4px 8px 4px 10px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--muted);
  font: inherit;
  font-size: 13px;
  line-height: 1.45;
  text-align: left;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}

.outline-item:hover {
  background: var(--surface-2);
  color: var(--text);
}

.outline-item.is-active {
  background: var(--primary-soft);
  color: var(--primary);
  font-weight: 600;
}

.outline-text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
