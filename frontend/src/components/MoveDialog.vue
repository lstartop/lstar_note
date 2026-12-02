<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Folder, FolderRoot, X } from 'lucide-vue-next'

const props = defineProps<{
  open: boolean
  nodePath: string
  /** Display title; file names carry the timestamp and stay out of the UI. */
  title?: string
  dirs: string[]
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'confirm', dir: string): void
}>()

const selected = ref('')

watch(
  () => props.open,
  (open) => {
    if (open) selected.value = ''
  }
)

const options = computed(() => [{ path: '', label: '根目录' }, ...props.dirs.map((d) => ({ path: d, label: d }))])
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card" style="width: 440px; max-width: 92vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section>
        <div class="dialog-title">移动到</div>
        <div class="empty-text q-mt-xs" style="font-size: 12px">{{ title || nodePath }}</div>
      </q-card-section>
      <q-card-section class="q-pt-none" style="max-height: 46vh; overflow: auto">
        <q-list bordered separator style="border-radius: 10px">
          <q-item
            v-for="opt in options"
            :key="opt.path || 'root'"
            clickable
            :active="selected === opt.path"
            active-class="bg-primary-soft"
            @click="selected = opt.path"
          >
            <q-item-section avatar style="min-width: 28px">
              <FolderRoot v-if="!opt.path" :size="16" />
              <Folder v-else :size="16" />
            </q-item-section>
            <q-item-section class="truncate" style="font-size: 13px">{{ opt.label }}</q-item-section>
          </q-item>
        </q-list>
      </q-card-section>
      <q-card-actions class="dialog-actions">
        <q-btn
          unelevated
          color="primary"
          no-caps
          label="移动到此处"
          @click="emit('confirm', selected); emit('update:open', false)"
        />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.bg-primary-soft {
  background: var(--primary-soft);
  color: var(--primary);
}
</style>
