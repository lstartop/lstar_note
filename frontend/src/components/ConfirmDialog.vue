<script setup lang="ts">
import { X } from 'lucide-vue-next'

withDefaults(
  defineProps<{
    open: boolean
    title: string
    message: string
    confirmText?: string
    /** Renders a secondary "cancel" button left of the confirm button. */
    cancelText?: string
    showCancel?: boolean
    danger?: boolean
  }>(),
  { confirmText: '确定', cancelText: '取消', showCancel: false, danger: false }
)

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'confirm'): void
  (e: 'cancel'): void
}>()

function cancel() {
  emit('cancel')
  emit('update:open', false)
}
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card" style="width: 420px; max-width: 92vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section>
        <div class="dialog-title">{{ title }}</div>
      </q-card-section>
      <q-card-section class="dialog-body q-pt-none">
        <div class="empty-text" style="text-align: left">{{ message }}</div>
      </q-card-section>
      <q-card-actions class="dialog-actions">
        <q-btn v-if="showCancel" flat no-caps :label="cancelText" @click="cancel" />
        <q-btn
          unelevated
          no-caps
          :color="danger ? 'negative' : 'primary'"
          :label="confirmText"
          @click="emit('confirm'); emit('update:open', false)"
        />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>
