<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Copy, Link2, Maximize2, Minimize2, X } from 'lucide-vue-next'
import type { TreeNode } from '@/api/types'
import { assetHttpURL, noteRelativeAsset } from '@/markdown'
import { toast } from '@/stores/ui'
import { copyText } from '@/utils/clipboard'

const props = defineProps<{
  open: boolean
  wsId: string
  node: TreeNode | null
  docPath: string
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
}>()

const zoomed = ref(false)
const failed = ref(false)

watch(
  () => props.node?.path,
  () => {
    zoomed.value = false
    failed.value = false
  }
)

const src = computed(() => (props.node && props.wsId ? assetHttpURL(props.wsId, props.node.path) : ''))
const title = computed(() => props.node?.name || '')
const sizeText = computed(() => {
  const bytes = props.node?.size || 0
  if (!bytes) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
})

/** Only notes can embed the picture, so the reference action needs one open. */
const markdownRef = computed(() => {
  if (!props.node || !props.docPath) return ''
  const alt = title.value.replace(/\.[^.]+$/, '')
  return `![${alt}](${noteRelativeAsset(props.docPath, props.node.path)})`
})

async function copy(text: string, message: string) {
  if (!text) return
  const ok = await copyText(text)
  toast(ok ? 'positive' : 'negative', ok ? message : '复制失败')
}
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card image-card">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section class="image-head">
        <div class="image-titles">
          <div class="image-name truncate">{{ title }}</div>
          <div class="image-path muted truncate">{{ node?.path }}</div>
        </div>
        <span v-if="sizeText" class="image-size muted">{{ sizeText }}</span>
      </q-card-section>

      <div class="image-stage" :class="{ 'image-stage--zoomed': zoomed }">
        <img v-if="src && !failed" :src="src" :alt="title" @error="failed = true" />
        <div v-else class="image-broken muted">图片无法显示</div>
      </div>

      <q-card-actions class="dialog-actions">
        <!-- Zoom lives next to the copy actions: the header's top-right corner
             belongs to the close button, and stacking them made both unusable. -->
        <q-btn
          flat
          no-caps
          :aria-label="zoomed ? '适应窗口' : '原始大小'"
          :title="zoomed ? '适应窗口' : '原始大小'"
          @click="zoomed = !zoomed"
        >
          <Minimize2 v-if="zoomed" :size="14" style="margin-right: 6px" />
          <Maximize2 v-else :size="14" style="margin-right: 6px" />
          {{ zoomed ? '适应窗口' : '原始大小' }}
        </q-btn>
        <q-btn v-if="markdownRef" flat no-caps @click="copy(markdownRef, '已复制图片引用')">
          <Link2 :size="14" style="margin-right: 6px" />复制引用
        </q-btn>
        <q-btn flat no-caps @click="copy(node?.path || '', '路径已复制')">
          <Copy :size="14" style="margin-right: 6px" />复制路径
        </q-btn>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.image-card {
  width: 780px;
  max-width: 94vw;
}
.image-head {
  display: flex;
  align-items: center;
  gap: 10px;
  /* Right padding clears the absolutely positioned close button, so the size
     label never ends up underneath it. */
  padding: 12px 46px 6px 14px;
}
.image-titles {
  min-width: 0;
  flex: 1;
}
.image-name {
  font-size: 13px;
  font-weight: 600;
}
.image-path {
  font-size: 11px;
}
.image-size {
  font-size: 11px;
  white-space: nowrap;
}
.image-stage {
  display: flex;
  align-items: center;
  justify-content: center;
  max-height: 68vh;
  margin: 4px 14px 0;
  padding: 8px;
  border-radius: 10px;
  background: var(--surface-2);
  overflow: auto;
}
.image-stage img {
  max-width: 100%;
  max-height: 64vh;
  object-fit: contain;
  border-radius: 6px;
}
.image-stage--zoomed img {
  max-width: none;
  max-height: none;
}
.image-broken {
  padding: 48px 0;
  font-size: 13px;
}

/* Three actions share the footer on a phone: tighter padding keeps them on one
   row instead of wrapping. */
.dialog-actions :deep(.q-btn) {
  min-height: 32px;
  padding: 0 8px;
}
</style>
