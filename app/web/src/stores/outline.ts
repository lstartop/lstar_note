import { computed, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { useDocStore } from './doc'

/** One heading of the open note, in document order. */
export interface OutlineItem {
  text: string
  level: number
}

/** Strips the inline markup a heading may carry, so the outline reads as text. */
function plainText(raw: string): string {
  return raw
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/`([^`]*)`/g, '$1')
    .replace(/\*\*([^*]+)\*\*/g, '$1')
    .replace(/__([^_]+)__/g, '$1')
    .replace(/\*([^*]+)\*/g, '$1')
    .replace(/_([^_]+)_/g, '$1')
    .replace(/~~([^~]+)~~/g, '$1')
    .replace(/<[^>]+>/g, '')
    .trim()
}

/**
 * Top-level headings of a Markdown source, in document order.
 *
 * The outline has to exist in every view mode, including the editor-only one
 * where md-editor never renders its preview (and therefore never reports its
 * own catalog), so the source is scanned here. Only block-level headings are
 * collected: headings nested in blockquotes or list items are not direct
 * children of the preview article either, which keeps the ordinal of an item
 * identical to the ordinal of its heading element in the preview.
 */
export function parseOutline(markdown: string): OutlineItem[] {
  const lines = markdown.split(/\r?\n/)
  const items: OutlineItem[] = []
  let fence: string | null = null

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i]

    // Fenced code: nothing inside counts as a heading, and the closing fence
    // has to use the same character as the opening one.
    const fenceMatch = /^ {0,3}(`{3,}|~{3,})/.exec(line)
    if (fenceMatch) {
      const marker = fenceMatch[1][0]
      if (!fence) fence = marker
      else if (fence === marker) fence = null
      continue
    }
    if (fence) continue

    // ATX heading: 0-3 leading spaces, 1-6 hashes, then a space or end of line
    // (so "#tag" stays a paragraph).
    const atx = /^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$/.exec(line)
    if (atx) {
      const text = plainText((atx[2] || '').replace(/[ \t]+#+[ \t]*$/, ''))
      items.push({ text: text || '（无标题）', level: atx[1].length })
      continue
    }

    // Setext heading: a paragraph line underlined with === or ---.
    if (
      line.trim() &&
      !/^ {0,3}([-*+]|\d+[.)]|>|#)/.test(line) &&
      i + 1 < lines.length &&
      /^ {0,3}(=+|-+)[ \t]*$/.test(lines[i + 1])
    ) {
      items.push({ text: plainText(line) || '（无标题）', level: lines[i + 1].trim().startsWith('=') ? 1 : 2 })
      i++
    }
  }
  return items
}

export const useOutlineStore = defineStore('outline', () => {
  const doc = useDocStore()
  const items = computed<OutlineItem[]>(() => (doc.current ? parseOutline(doc.content) : []))
  const active = ref(-1)

  // Another note means another outline; the old highlight must not linger.
  watch(
    () => doc.current?.path,
    () => {
      active.value = -1
    }
  )

  function setActive(index: number) {
    active.value = index
  }

  return { items, active, setActive }
})
