<script setup lang="ts">
import { ref, watch } from 'vue'
import { X } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    open: boolean
    title: string
    label?: string
    placeholder?: string
    initial?: string
    confirmText?: string
    maxlength?: number
    hint?: string
  }>(),
  { confirmText: '确定', maxlength: 80, label: '', placeholder: '', initial: '', hint: '' }
)

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'confirm', value: string): void
}>()

const value = ref('')

watch(
  () => props.open,
  (open) => {
    if (open) value.value = props.initial || ''
  },
  { immediate: true }
)

function submit() {
  const next = value.value.trim()
  if (!next) return
  emit('confirm', next)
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
        <div class="field">
          <span class="field-label">{{ label }}</span>
          <q-input
            v-model="value"
            outlined
            dense
            autofocus
            :placeholder="placeholder"
            :maxlength="maxlength"
            hide-bottom-space
            @keyup.enter="submit"
          />
        </div>
        <div v-if="hint" class="empty-text q-mt-sm" style="font-size: 12px">{{ hint }}</div>
      </q-card-section>
      <q-card-actions class="dialog-actions">
        <q-btn unelevated color="primary" no-caps :label="confirmText" :disable="!value.trim()" @click="submit" />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>
