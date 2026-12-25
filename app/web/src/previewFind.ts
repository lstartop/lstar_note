import type { FindDirection, FindOptions, FindOutcome } from './editor'

/**
 * In-note find for the rendered surfaces (read-only preview and HTML preview).
 *
 * The read-only view is HTML, not the markdown source, so the finder matches
 * against the visible text of the preview DOM instead of the CodeMirror
 * document. That keeps the search independent from the view-mode buttons: the
 * reader stays in read-only mode, nothing is switched to the editor, and the
 * matching text is highlighted right where it is read.
 *
 * Highlights use the CSS Custom Highlight API (`CSS.highlights`), so the
 * preview DOM is never mutated and md-editor's incremental renderer keeps
 * working untouched.
 */

const HIGHLIGHT_ALL = 'ls-find'
const HIGHLIGHT_CURRENT = 'ls-find-current'
const WORD_CHAR = /[\p{L}\p{N}_]/u

/** Text nodes under these elements are chrome or hidden duplicates, not prose. */
const SKIP_SELECTOR =
  'script, style, noscript, template, .katex-mathml, .md-editor-code-head, [hidden], [aria-hidden="true"]'

/**
 * Text is concatenated across inline elements (so a word split by `**bold**`
 * or `<code>` still matches) but never across blocks: a newline is inserted
 * whenever the nearest block container changes, which stops a match from
 * spanning two paragraphs.
 */
const BLOCK_SELECTOR =
  'p, li, h1, h2, h3, h4, h5, h6, pre, blockquote, tr, td, th, dt, dd, figcaption, div, section, article, aside, header, footer, table, ul, ol, dl, figure'

interface TextPiece {
  node: Text
  /** Offset of the first character of this node in the concatenated text. */
  start: number
  /** Offset just past the last character of this node. */
  end: number
}

interface PreviewSession {
  root: HTMLElement
  keyword: string
  optionsKey: string
  ranges: Range[]
  /** 0-based index of the current match, or -1 when none is selected. */
  index: number
}

let session: PreviewSession | null = null

function highlightRegistry(): HighlightRegistry | null {
  if (typeof CSS === 'undefined' || !('highlights' in CSS)) return null
  if (typeof Highlight !== 'function') return null
  return CSS.highlights
}

function nearestBlock(node: Text, root: HTMLElement): Element {
  let el: Element | null = node.parentElement
  while (el && el !== root) {
    if (el.matches(BLOCK_SELECTOR)) return el
    el = el.parentElement
  }
  return root
}

function collectText(root: HTMLElement): { text: string; pieces: TextPiece[] } {
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  const pieces: TextPiece[] = []
  let text = ''
  let lastBlock: Element | null = null
  for (let node = walker.nextNode() as Text | null; node; node = walker.nextNode() as Text | null) {
    const value = node.nodeValue || ''
    if (!value) continue
    const parent = node.parentElement
    if (!parent || parent.closest(SKIP_SELECTOR)) continue
    const block = nearestBlock(node, root)
    if (pieces.length && block !== lastBlock) text += '\n'
    const start = text.length
    text += value
    pieces.push({ node, start, end: text.length })
    lastBlock = block
  }
  return { text, pieces }
}

/** Maps a concatenated-text offset back to its text node and local offset. */
function findPiece(pieces: TextPiece[], offset: number, isEnd: boolean): TextPiece | null {
  let lo = 0
  let hi = pieces.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    const piece = pieces[mid]
    // Start offsets must fall inside [start, end); end offsets in (start, end].
    if (isEnd ? offset <= piece.start : offset < piece.start) hi = mid - 1
    else if (isEnd ? offset > piece.end : offset >= piece.end) lo = mid + 1
    else return piece
  }
  return null
}

function collectRanges(root: HTMLElement, keyword: string, options: FindOptions): Range[] {
  const ranges: Range[] = []
  if (!keyword) return ranges
  const { text, pieces } = collectText(root)
  if (!pieces.length) return ranges
  const caseSensitive = options.caseSensitive === true
  const haystack = caseSensitive ? text : text.toLowerCase()
  const needle = caseSensitive ? keyword : keyword.toLowerCase()
  if (!needle) return ranges
  const wholeWord = options.wholeWord === true
  let from = 0
  for (;;) {
    const at = haystack.indexOf(needle, from)
    if (at < 0) break
    const end = at + needle.length
    from = end
    if (wholeWord) {
      const before = at > 0 ? haystack[at - 1] : ''
      const after = end < haystack.length ? haystack[end] : ''
      if ((before && WORD_CHAR.test(before)) || (after && WORD_CHAR.test(after))) continue
    }
    const startPiece = findPiece(pieces, at, false)
    const endPiece = findPiece(pieces, end, true)
    if (!startPiece || !endPiece) continue
    const range = document.createRange()
    range.setStart(startPiece.node, at - startPiece.start)
    range.setEnd(endPiece.node, end - endPiece.start)
    ranges.push(range)
  }
  return ranges
}

function applyHighlights(ranges: Range[], index: number) {
  const registry = highlightRegistry()
  if (!registry) return
  const current = index >= 0 && ranges[index] ? [ranges[index]] : []
  registry.delete(HIGHLIGHT_ALL)
  registry.delete(HIGHLIGHT_CURRENT)
  if (ranges.length) registry.set(HIGHLIGHT_ALL, new Highlight(...ranges))
  if (current.length) registry.set(HIGHLIGHT_CURRENT, new Highlight(...current))
}

/** The nearest scrollable ancestor of the preview root (the reading pane). */
function findScroller(root: HTMLElement): HTMLElement | null {
  let el: HTMLElement | null = root
  while (el) {
    const style = getComputedStyle(el)
    if (/(auto|scroll)/.test(style.overflowY) && el.scrollHeight > el.clientHeight + 1) return el
    el = el.parentElement
  }
  return null
}

function scrollToRange(root: HTMLElement, range: Range) {
  const rect = range.getBoundingClientRect()
  const scroller = findScroller(root)
  if (!scroller) {
    const node = range.startContainer
    const el = node.nodeType === Node.ELEMENT_NODE ? (node as Element) : node.parentElement
    el?.scrollIntoView?.({ block: 'center', inline: 'nearest' })
    return
  }
  if (!rect.height && !rect.width) return
  const box = scroller.getBoundingClientRect()
  const delta = rect.top + rect.height / 2 - (box.top + box.height / 2)
  if (Math.abs(delta) > 2) scroller.scrollTop += delta
}

/**
 * Highlights every match of `keyword` in the rendered preview and, unless the
 * direction is `sync` / `count`, makes the match to visit next current and
 * scrolls it to the middle of the reading pane.
 */
export function findInPreview(
  root: HTMLElement,
  keyword: string,
  direction: FindDirection,
  options: FindOptions = {}
): FindOutcome {
  const optionsKey = `${options.caseSensitive ? 1 : 0}${options.wholeWord ? 1 : 0}`
  const ranges = collectRanges(root, keyword, options)
  const sameSession =
    !!session && session.root === root && session.keyword === keyword && session.optionsKey === optionsKey
  let index = sameSession && session ? session.index : -1
  if (index >= ranges.length) index = -1

  if (direction === 'sync' || direction === 'count') {
    applyHighlights(ranges, index)
    session = { root, keyword, optionsKey, ranges, index }
    return { total: ranges.length, index: index + 1, line: 0, missed: false }
  }

  if (!ranges.length) {
    applyHighlights([], -1)
    session = { root, keyword, optionsKey, ranges, index: -1 }
    return { total: 0, index: 0, line: 0, missed: false }
  }

  const wrap = options.wrap !== false
  let target = index
  let missed = false
  if (direction === 'first') {
    // Resuming the same search keeps its current match; a fresh keyword or a
    // freshly opened finder starts at the top.
    target = index >= 0 && index < ranges.length ? index : 0
  } else if (direction === 'next') {
    target = index + 1
    if (target >= ranges.length) {
      if (wrap) target = 0
      else {
        target = index >= 0 ? index : ranges.length - 1
        missed = true
      }
    }
  } else {
    // previous
    target = index - 1
    if (target < 0) {
      if (wrap) target = ranges.length - 1
      else {
        target = index >= 0 ? index : 0
        missed = true
      }
    }
  }
  if (target < 0) target = 0

  applyHighlights(ranges, target)
  session = { root, keyword, optionsKey, ranges, index: target }
  if (!missed) scrollToRange(root, ranges[target])
  return { total: ranges.length, index: target + 1, line: 0, missed }
}

/** Removes the preview highlights and forgets the session. */
export function clearPreviewFind(): void {
  const registry = highlightRegistry()
  if (registry) {
    registry.delete(HIGHLIGHT_ALL)
    registry.delete(HIGHLIGHT_CURRENT)
  }
  session = null
}
