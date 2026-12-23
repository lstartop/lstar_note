<script setup lang="ts">
import { AlertTriangle, CheckCircle2, Info, X, XCircle } from 'lucide-vue-next'
import { dismissToast, toasts, type ToastKind } from '@/stores/toast'

const icons = {
  positive: CheckCircle2,
  negative: XCircle,
  warning: AlertTriangle,
  info: Info
} as const

function iconFor(kind: ToastKind) {
  return icons[kind]
}
</script>

<template>
  <div class="toast-stack">
    <TransitionGroup name="toast">
      <div v-for="item in toasts" :key="item.id" class="toast" :class="`toast--${item.kind}`">
        <component :is="iconFor(item.kind)" :size="16" class="toast-icon" />
        <span class="toast-text">{{ item.message }}</span>
        <button class="toast-close" aria-label="关闭" @click="dismissToast(item.id)">
          <X :size="13" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-stack {
  position: fixed;
  right: calc(18px + var(--inset-right, 0px));
  bottom: calc(18px + var(--inset-bottom, 0px));
  z-index: 7000;
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}
.toast {
  pointer-events: auto;
  display: flex;
  align-items: flex-start;
  gap: 9px;
  min-width: 240px;
  max-width: 380px;
  padding: 10px 10px 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  box-shadow: 0 8px 28px rgba(16, 18, 22, 0.14);
  font-size: 13px;
  line-height: 1.5;
}
.toast-icon {
  flex-shrink: 0;
  margin-top: 1px;
}
.toast-text {
  flex: 1;
  word-break: break-word;
}
.toast-close {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted);
  cursor: pointer;
  opacity: 0.7;
}
.toast-close:hover {
  opacity: 1;
  background: var(--surface-2);
}
.toast--positive .toast-icon {
  color: var(--positive);
}
.toast--negative .toast-icon {
  color: var(--danger);
}
.toast--warning .toast-icon {
  color: var(--warning);
}
.toast--info .toast-icon {
  color: var(--primary);
}
.toast-enter-active,
.toast-leave-active {
  transition: opacity 0.16s ease, transform 0.16s ease;
}
.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(6px);
}
</style>
