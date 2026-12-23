<script setup lang="ts">
import { AlertTriangle, Laptop, Cloud, X } from 'lucide-vue-next'

defineProps<{
  open: boolean
  title?: string
  path: string
  local: string
  remote: string
  busy?: boolean
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'resolve', strategy: 'local' | 'remote'): void
}>()
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card" style="width: 900px; max-width: 96vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section class="conflict-head">
        <AlertTriangle :size="18" style="color: var(--danger); flex: none" />
        <div class="dialog-title">解决冲突</div>
        <span class="muted truncate" style="font-size: 12px">{{ title || path }}</span>
      </q-card-section>
      <q-card-section class="q-pt-none">
        <div class="conflict-grid">
          <div class="conflict-pane">
            <header><Laptop :size="14" /> 本地版本</header>
            <pre>{{ local || '（本地文件已被删除）' }}</pre>
          </div>
          <div class="conflict-pane">
            <header><Cloud :size="14" /> 远端版本</header>
            <pre>{{ remote || '（远端已删除该文件）' }}</pre>
          </div>
        </div>
      </q-card-section>
      <q-card-actions class="dialog-actions">
        <q-btn
          outline
          no-caps
          color="primary"
          label="保留本地"
          :disable="busy"
          @click="emit('resolve', 'local')"
        />
        <q-btn
          unelevated
          no-caps
          color="primary"
          label="采用远端"
          :disable="busy"
          @click="emit('resolve', 'remote')"
        />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>
