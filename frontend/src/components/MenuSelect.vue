<script setup lang="ts">
/**
 * Dropdown built from a button + QMenu. Quasar's QSelect renders an icon-font
 * arrow that we do not ship, so selections are drawn with Lucide here.
 */
import { computed, ref } from 'vue'
import { Check, ChevronDown } from 'lucide-vue-next'

export interface MenuSelectOption {
  value: string
  label: string
}

const props = defineProps<{
  modelValue: string
  options: MenuSelectOption[]
  width?: string
  ariaLabel?: string
}>()

const emit = defineEmits<{ (e: 'update:modelValue', value: string): void }>()

const menuOpen = ref(false)

const current = computed(
  () => props.options.find((item) => item.value === props.modelValue)?.label || props.modelValue
)

function pick(value: string) {
  emit('update:modelValue', value)
  menuOpen.value = false
}
</script>

<template>
  <q-btn flat dense no-caps class="mini-select" :style="{ width: width || '180px' }">
    <span class="mini-select__label truncate">{{ current }}</span>
    <ChevronDown :size="14" class="mini-select__arrow" />
    <q-menu v-model="menuOpen" anchor="bottom right" self="top right" :offset="[0, 6]">
      <q-list class="app-menu" :style="{ width: width || '180px' }">
        <q-item v-for="item in options" :key="item.value" v-close-popup clickable @click="pick(item.value)">
          <q-item-section class="menu-item">
            <Check :size="14" :style="{ opacity: item.value === modelValue ? 1 : 0 }" />
            {{ item.label }}
          </q-item-section>
        </q-item>
      </q-list>
    </q-menu>
  </q-btn>
</template>

<style scoped>
.mini-select {
  display: inline-flex;
  align-items: center;
  height: 32px;
  padding: 0 8px 0 11px;
  border: 1px solid var(--border);
  border-radius: var(--radius-control);
  background: var(--surface);
  color: var(--text);
}
.mini-select :deep(.q-btn__content) {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  font-size: 12.5px;
  font-weight: 500;
  text-transform: none;
}
.mini-select__label {
  flex: 1;
  text-align: left;
}
.mini-select__arrow {
  color: var(--muted);
  flex-shrink: 0;
}
</style>
