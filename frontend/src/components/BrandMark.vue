<script setup lang="ts">
import { computed } from 'vue'
import { Github, UserRound } from 'lucide-vue-next'

/**
 * Provider brand mark. Gitee has no Lucide icon, so its official logo (from
 * simple-icons) is inlined here; GitHub uses the Lucide mark. With `mono`,
 * every mark renders in currentColor so it stays readable on a colored chip
 * (the avatar button paints the primary color behind it when logged in).
 */
const props = defineProps<{ provider: string; size?: number; mono?: boolean }>()

const px = computed(() => `${props.size || 18}px`)

const kind = computed(() => {
  const p = props.provider.toLowerCase()
  if (p === 'gitee') return 'gitee'
  if (p === 'github') return 'github'
  return 'none'
})

const giteeFill = computed(() => (props.mono ? 'currentColor' : '#C71D23'))
</script>

<template>
  <span v-if="kind === 'gitee'" class="brand brand--gitee" :style="{ width: px, height: px }">
    <svg viewBox="0 0 24 24" xmlns="http://www.w3.org/2000/svg" :width="px" :height="px" role="img" aria-label="Gitee">
      <path
        :fill="giteeFill"
        d="M11.984 0A12 12 0 0 0 0 12a12 12 0 0 0 12 12 12 12 0 0 0 12-12A12 12 0 0 0 12 0a12 12 0 0 0-.016 0zm6.09 5.333c.328 0 .593.266.592.593v1.482a.594.594 0 0 1-.593.592H9.777c-.982 0-1.778.796-1.778 1.778v5.63c0 .327.266.592.593.592h5.63c.982 0 1.778-.796 1.778-1.778v-.296a.593.593 0 0 0-.592-.593h-4.15a.592.592 0 0 1-.592-.592v-1.482a.593.593 0 0 1 .593-.592h6.815c.327 0 .593.265.593.592v3.408a4 4 0 0 1-4 4H5.926a.593.593 0 0 1-.593-.593V9.778a4.444 4.444 0 0 1 4.445-4.444h8.296Z"
      />
    </svg>
  </span>
  <Github v-else-if="kind === 'github'" :size="size || 18" />
  <UserRound v-else :size="size || 18" />
</template>

<style scoped>
.brand {
  display: inline-grid;
  place-items: center;
}
.brand--gitee svg {
  display: block;
}
</style>
