import { ref } from 'vue'

/**
 * Shared "grant all files access" dialog, mounted once in App.vue.
 *
 * Android 11+ refuses plain file writes outside the app's own folders unless
 * the user enables "all files access". The notes folder is fixed at
 * Documents/lstarnote, so this permission is the only thing standing between
 * the reader and a visible, copiable notes library.
 */
export const grantPromptOpen = ref(false)

let grantResolver: ((ok: boolean) => void) | null = null

/** Resolves true when the user chose "去开启". */
export function askSharedAccess(): Promise<boolean> {
  return new Promise((resolve) => {
    grantResolver = resolve
    grantPromptOpen.value = true
  })
}

export function answerSharedAccess(ok: boolean) {
  grantPromptOpen.value = false
  const resolve = grantResolver
  grantResolver = null
  resolve?.(ok)
}
