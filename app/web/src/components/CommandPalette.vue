<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  ArrowDownToLine,
  ArrowUpFromLine,
  FileDown,
  FilePlus2,
  FolderOpen,
  FolderPlus,
  MoonStar,
  Search,
  Settings,
  Sun,
  TextSearch,
  X
} from 'lucide-vue-next'
import type { Component } from 'vue'
import { useDocStore } from '@/stores/doc'
import { useUiStore } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'

interface Command {
  id: string
  label: string
  hint: string
  icon: Component
  run: () => void
}

const ui = useUiStore()
const doc = useDocStore()
const workspace = useWorkspaceStore()
const router = useRouter()

const query = ref('')
const active = ref(0)
const inputRef = ref<{ focus: () => void } | null>(null)

function dispatch(name: string) {
  window.dispatchEvent(new CustomEvent('mdgn:command', { detail: name }))
}

const commands = computed<Command[]>(() => [
  {
    id: 'new-doc',
    label: '新建文章',
    hint: '在当前目录创建 Markdown',
    icon: FilePlus2,
    run: () => dispatch('new-doc')
  },
  {
    id: 'new-dir',
    label: '新建目录',
    hint: '在根目录创建文件夹',
    icon: FolderPlus,
    run: () => dispatch('new-dir')
  },
  {
    id: 'search',
    label: '搜索全部笔记',
    hint: '文件名与正文 (Ctrl+Shift+F)',
    icon: Search,
    run: () => ui.openSearch(true, 'global')
  },
  {
    id: 'find-in-doc',
    label: '在当前文章中查找',
    hint: '定位到匹配行 (Ctrl+F)',
    icon: TextSearch,
    run: () => ui.openSearch(true, doc.current ? 'note' : 'global')
  },
  {
    id: 'export-pdf',
    label: '导出 PDF',
    hint: '在打印窗口选择「另存为 PDF」',
    icon: FileDown,
    run: () => window.dispatchEvent(new Event('mdgn:export-pdf'))
  },
  {
    id: 'pull',
    label: '拉取远端',
    hint: 'fetch + merge',
    icon: ArrowDownToLine,
    run: () => dispatch('pull')
  },
  {
    id: 'push',
    label: '推送到远端',
    hint: '自动生成提交信息',
    icon: ArrowUpFromLine,
    run: () => dispatch('push')
  },
  {
    id: 'theme',
    label: ui.effectiveTheme === 'dark' ? '切换到浅色主题' : '切换到深色主题',
    hint: '同步编辑器与界面',
    icon: ui.effectiveTheme === 'dark' ? Sun : MoonStar,
    run: () => ui.toggleTheme()
  },
  {
    id: 'open-folder',
    label: '打开本地文件夹',
    hint: '作为工作区打开',
    icon: FolderOpen,
    run: () => void workspace.createLocal()
  },
  {
    id: 'settings',
    label: '打开设置',
    hint: '主题、字号、分支',
    icon: Settings,
    run: () => void router.push('/settings')
  }
])

const filtered = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return commands.value
  return commands.value.filter((c) => c.label.toLowerCase().includes(q) || c.hint.toLowerCase().includes(q))
})

watch(query, () => {
  active.value = 0
})

watch(
  () => ui.paletteOpen,
  async (open) => {
    if (!open) return
    query.value = ''
    active.value = 0
    await nextTick()
    inputRef.value?.focus()
  }
)

function execute(cmd: Command) {
  ui.openPalette(false)
  setTimeout(cmd.run, 60)
}

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    active.value = (active.value + 1) % Math.max(filtered.value.length, 1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    active.value = (active.value - 1 + filtered.value.length) % Math.max(filtered.value.length, 1)
  } else if (event.key === 'Enter') {
    const cmd = filtered.value[active.value]
    if (cmd) execute(cmd)
  }
}
</script>

<template>
  <q-dialog v-model="ui.paletteOpen" position="top" transition-show="fade" transition-hide="fade">
    <q-card class="dialog-card palette" style="width: 560px; max-width: 94vw; margin-top: 11vh">
      <q-input
        ref="inputRef"
        v-model="query"
        borderless
        dense
        autofocus
        placeholder="输入命令，回车执行"
        class="palette-input"
        @keydown="onKeydown"
      >
        <template #prepend><Search :size="16" class="muted" /></template>
        <template #append>
          <button class="icon-btn" type="button" aria-label="关闭" title="关闭" @click="ui.openPalette(false)">
            <X :size="16" />
          </button>
        </template>
      </q-input>
      <q-separator />
      <div class="palette-list">
        <button
          v-for="(cmd, index) in filtered"
          :key="cmd.id"
          class="palette-item"
          :class="{ active: index === active }"
          @mouseenter="active = index"
          @click="execute(cmd)"
        >
          <component :is="cmd.icon" :size="16" class="palette-icon" />
          <span class="palette-label">{{ cmd.label }}</span>
          <span class="palette-hint">{{ cmd.hint }}</span>
        </button>
        <div v-if="!filtered.length" class="empty-text" style="padding: 18px">没有匹配的命令</div>
      </div>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.palette {
  border-radius: 14px !important;
  overflow: hidden;
  padding: 0;
}
.palette-input {
  padding: 10px 14px;
  font-size: 14px;
}
.palette-list {
  max-height: 380px;
  overflow: auto;
  padding: 6px;
}
.palette-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 38px;
  padding: 0 10px;
  border: none;
  border-radius: 8px;
  background: transparent;
  color: var(--text);
  cursor: pointer;
  text-align: left;
  font-size: 13px;
}
.palette-item.active {
  background: var(--primary-soft);
  color: var(--primary);
}
.palette-icon {
  flex-shrink: 0;
}
.palette-label {
  font-weight: 550;
  white-space: nowrap;
}
.palette-hint {
  margin-left: auto;
  font-size: 11.5px;
  color: var(--muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
kbd {
  font-family: var(--mono-font);
  font-size: 10.5px;
  padding: 1px 5px;
  border: 1px solid var(--border);
  border-radius: 4px;
  color: var(--muted);
}
</style>
