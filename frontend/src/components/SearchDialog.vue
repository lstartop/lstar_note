<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { FileText, Search, X } from 'lucide-vue-next'
import { api } from '@/api/client'
import type { SearchHit } from '@/api/types'
import { useDocStore } from '@/stores/doc'
import { toastError, useUiStore } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'

const ui = useUiStore()
const workspace = useWorkspaceStore()
const doc = useDocStore()
const router = useRouter()

const keyword = ref('')
const hits = ref<SearchHit[]>([])
const loading = ref(false)
const searched = ref(false)
let timer: number | undefined

const wsId = computed(() => workspace.currentId)

// The UI never exposes file names (they carry the timestamp), only the folder.
function dirOf(relPath: string) {
  const cut = relPath.lastIndexOf('/')
  return cut < 0 ? '根目录' : relPath.slice(0, cut)
}

watch(
  () => ui.searchOpen,
  (open) => {
    if (!open) return
    keyword.value = ''
    hits.value = []
    searched.value = false
  }
)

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
  ui.openSearch(false)
  if (router.currentRoute.value.path !== `/ws/${wsId.value}`) {
    await router.push(`/ws/${wsId.value}`)
  }
  await doc.open(wsId.value, hit.path)
}
</script>

<template>
  <q-dialog v-model="ui.searchOpen" position="top" transition-show="fade" transition-hide="fade">
    <q-card
      class="dialog-card"
      style="width: 620px; max-width: 94vw; padding: 0; overflow: hidden; margin-top: 11vh"
    >
      <q-input
        v-model="keyword"
        borderless
        dense
        autofocus
        placeholder="搜索文件名或正文…"
        style="padding: 12px 14px"
      >
        <template #prepend><Search :size="16" class="muted" /></template>
        <template #append>
          <span v-if="loading" class="muted" style="font-size: 11.5px">搜索中…</span>
          <button class="icon-btn" type="button" aria-label="关闭" title="关闭" @click="ui.openSearch(false)">
            <X :size="16" />
          </button>
        </template>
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
          输入关键词搜索文件名或正文
        </div>
      </div>
    </q-card>
  </q-dialog>
</template>

<style scoped>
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
