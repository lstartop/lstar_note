<script setup lang="ts">
import { computed } from 'vue'
import { useDocStore } from '@/stores/doc'
import { useUiStore } from '@/stores/ui'

/**
 * 「查找」tab of the search window, laid out after Notepad++'s find
 * window: the target field and options on the left, the step buttons on the
 * right, and the tally / current position on the bottom line.
 *
 * It owns no matching logic: the editor pane listens to the store's keyword,
 * step and count requests, runs them against the surface on screen
 * (CodeMirror in edit / split, the rendered preview in read-only / HTML
 * preview) and writes the outcome into `ui.findState`.
 */
const ui = useUiStore()
const doc = useDocStore()

const statusText = computed(() => {
  const s = ui.findState
  if (!ui.findKeyword) {
    const title = doc.current?.title
    return title ? `在当前文章「${title}」中输入关键词，按 Enter 开始查找` : '输入关键词后按 Enter 开始查找'
  }
  if (!s.total) return '未找到匹配内容'
  if (ui.findCounted) return `计数：共 ${s.total} 个匹配`
  if (s.missed) {
    const end = ui.findStepDir === 'previous' ? '开头' : '末尾'
    return `已到${end}，没有更多匹配（未开启循环查找）`
  }
  if (s.index > 0) {
    const head = `第 ${s.index} 个，共 ${s.total} 个`
    // Preview find has no source line to point at, so only the source view
    // appends「第 L 行」.
    return s.line > 0 ? `${head} · 第 ${s.line} 行` : head
  }
  return `共 ${s.total} 个匹配`
})

const statusDanger = computed(() => !!ui.findKeyword && ui.findState.total === 0)
const noMatch = computed(() => !ui.findKeyword.trim())

function onInput(event: Event) {
  ui.findKeyword = (event.target as HTMLInputElement).value
}

function onKeydown(event: KeyboardEvent) {
  if (event.key !== 'Enter') return
  event.preventDefault()
  event.stopPropagation()
  if (noMatch.value) return
  ui.requestFindStep(event.shiftKey ? 'previous' : 'next')
}

function next() {
  if (!noMatch.value) ui.requestFindStep('next')
}

function previous() {
  if (!noMatch.value) ui.requestFindStep('previous')
}

function count() {
  if (!noMatch.value) ui.requestFindCount()
}
</script>

<template>
  <div class="note-find" role="tabpanel" aria-label="查找">
    <div class="nf-main">
      <div class="nf-row">
        <label class="nf-label" for="note-find-input">查找目标:</label>
        <div class="nf-field">
          <input
            id="note-find-input"
            class="nf-input"
            type="text"
            :value="ui.findKeyword"
            placeholder="在当前文章中查找…"
            spellcheck="false"
            autocomplete="off"
            @input="onInput"
            @keydown="onKeydown"
          />
        </div>
      </div>
      <div class="nf-options">
        <label class="nf-check">
          <input v-model="ui.findOptions.caseSensitive" type="checkbox" />
          <span>区分大小写</span>
        </label>
        <label class="nf-check">
          <input v-model="ui.findOptions.wholeWord" type="checkbox" />
          <span>全词匹配</span>
        </label>
        <label class="nf-check">
          <input v-model="ui.findOptions.wrap" type="checkbox" />
          <span>循环查找</span>
        </label>
      </div>
      <div class="nf-status" :class="{ 'nf-status--danger': statusDanger }" role="status" aria-live="polite">
        {{ statusText }}
      </div>
    </div>
    <div class="nf-side">
      <button
        class="nf-btn nf-btn--primary"
        type="button"
        title="查找下一个 (Enter)"
        :disabled="noMatch"
        @click="next"
      >
        查找下一个
      </button>
      <button
        class="nf-btn"
        type="button"
        title="查找上一个 (Shift+Enter)"
        :disabled="noMatch"
        @click="previous"
      >
        查找上一个
      </button>
      <button class="nf-btn" type="button" title="统计匹配数量，不移动光标" :disabled="noMatch" @click="count">
        计数
      </button>
    </div>
  </div>
</template>

<style scoped>
.note-find {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 132px;
  gap: 16px;
  padding: 16px 16px 18px;
  font-family: var(--ui-font);
}
.nf-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.nf-row {
  display: flex;
  align-items: center;
  gap: 10px;
}
.nf-label {
  flex: none;
  font-size: 13px;
  color: var(--text);
  white-space: nowrap;
}
.nf-field {
  flex: 1;
  min-width: 0;
  height: 34px;
  display: flex;
  align-items: center;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface);
  transition:
    border-color 0.15s ease,
    box-shadow 0.15s ease;
}
.nf-field:focus-within {
  border-color: var(--primary);
  box-shadow: 0 0 0 2px var(--primary-soft);
}
.nf-input {
  flex: 1;
  min-width: 0;
  height: 100%;
  border: none;
  outline: none;
  background: transparent;
  color: var(--text);
  font-family: var(--ui-font);
  font-size: 13px;
}
.nf-input::placeholder {
  color: var(--muted);
}
.nf-options {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 16px;
}
.nf-check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--text);
  cursor: pointer;
  user-select: none;
}
.nf-check input[type='checkbox'] {
  appearance: none;
  -webkit-appearance: none;
  display: grid;
  place-items: center;
  width: 14px;
  height: 14px;
  margin: 0;
  border: 1px solid var(--muted);
  border-radius: 3px;
  background: var(--surface);
  cursor: pointer;
  transition:
    background-color 0.12s ease,
    border-color 0.12s ease;
}
.nf-check input[type='checkbox']:hover {
  border-color: var(--primary);
}
.nf-check input[type='checkbox']:checked {
  border-color: var(--primary);
  background: var(--primary);
}
.nf-check input[type='checkbox']:checked::after {
  content: '';
  width: 7px;
  height: 4px;
  border-left: 2px solid #fff;
  border-bottom: 2px solid #fff;
  transform: translateY(-1px) rotate(-45deg);
}
.nf-status {
  min-height: 18px;
  font-size: 12px;
  line-height: 18px;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nf-status--danger {
  color: var(--danger);
}
.nf-side {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.nf-btn {
  height: 32px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 6px;
  background: var(--surface);
  color: var(--text);
  font-family: var(--ui-font);
  font-size: 13px;
  cursor: pointer;
  white-space: nowrap;
  transition:
    background-color 0.15s ease,
    border-color 0.15s ease,
    color 0.15s ease;
}
.nf-btn:hover:not(:disabled) {
  background: var(--surface-2);
  border-color: var(--muted);
}
.nf-btn:active:not(:disabled) {
  background: var(--surface-3);
}
.nf-btn--primary {
  border-color: var(--primary);
  background: var(--primary);
  color: #fff;
}
.nf-btn--primary:hover:not(:disabled) {
  background: var(--primary);
  border-color: var(--primary);
  filter: brightness(1.06);
}
.nf-btn--primary:active:not(:disabled) {
  background: var(--primary);
  filter: brightness(0.95);
}
.nf-btn:disabled {
  opacity: 0.45;
  cursor: default;
}
@media (max-width: 600px) {
  .note-find {
    grid-template-columns: minmax(0, 1fr);
    gap: 12px;
    padding: 14px;
  }
  .nf-side {
    flex-direction: row;
    flex-wrap: wrap;
  }
  .nf-side .nf-btn {
    flex: 1;
    min-width: 96px;
  }
  .nf-status {
    white-space: normal;
  }
}
</style>
