/**
 * Editor wiring for md-editor-v3.
 *
 * Everything the editor normally pulls from unpkg (highlight.js, mermaid, KaTeX,
 * prettier, cropper, screenfull) is injected from the local bundle so the app
 * works offline and highlights the full language set instead of a CDN subset.
 */
import { config } from 'md-editor-v3'
import { Compartment, EditorSelection, StateEffect } from '@codemirror/state'
import { EditorView, lineNumbers, type Panel } from '@codemirror/view'
import {
  SearchQuery,
  closeSearchPanel,
  getSearchQuery,
  openSearchPanel,
  search,
  searchPanelOpen,
  setSearchQuery
} from '@codemirror/search'
import hljs from 'highlight.js'
import mermaid from 'mermaid'
import katex from 'katex'
import prettier from 'prettier/standalone'
import * as prettierMarkdown from 'prettier/plugins/markdown'
import screenfull from 'screenfull'
import Cropper from 'cropperjs'

import 'katex/dist/katex.min.css'
import 'cropperjs/dist/cropper.css'

import atomLight from 'highlight.js/styles/atom-one-light.css?inline'
import atomDark from 'highlight.js/styles/atom-one-dark.css?inline'
import a11yLight from 'highlight.js/styles/a11y-light.css?inline'
import a11yDark from 'highlight.js/styles/a11y-dark.css?inline'
import githubLight from 'highlight.js/styles/github.css?inline'
import githubDark from 'highlight.js/styles/github-dark.css?inline'
import gradientLight from 'highlight.js/styles/gradient-light.css?inline'
import gradientDark from 'highlight.js/styles/gradient-dark.css?inline'
import kimbieLight from 'highlight.js/styles/kimbie-light.css?inline'
import kimbieDark from 'highlight.js/styles/kimbie-dark.css?inline'
import paraisoLight from 'highlight.js/styles/paraiso-light.css?inline'
import paraisoDark from 'highlight.js/styles/paraiso-dark.css?inline'
import qtcreatorLight from 'highlight.js/styles/qtcreator-light.css?inline'
import qtcreatorDark from 'highlight.js/styles/qtcreator-dark.css?inline'
import stackoverflowLight from 'highlight.js/styles/stackoverflow-light.css?inline'
import stackoverflowDark from 'highlight.js/styles/stackoverflow-dark.css?inline'

export interface CodeThemeOption {
  value: string
  label: string
}

/** Code themes mirror the names md-editor-v3 uses on its own site. */
export const codeThemeOptions: CodeThemeOption[] = [
  { value: 'github', label: 'GitHub' },
  { value: 'atom', label: 'Atom One' },
  { value: 'a11y', label: 'A11y' },
  { value: 'gradient', label: 'Gradient' },
  { value: 'kimbie', label: 'Kimbie' },
  { value: 'paraiso', label: 'Paraiso' },
  { value: 'qtcreator', label: 'Qt Creator' },
  { value: 'stackoverflow', label: 'Stack Overflow' }
]

const codeStyles: Record<string, { light: string; dark: string }> = {
  atom: { light: atomLight, dark: atomDark },
  a11y: { light: a11yLight, dark: a11yDark },
  github: { light: githubLight, dark: githubDark },
  gradient: { light: gradientLight, dark: gradientDark },
  kimbie: { light: kimbieLight, dark: kimbieDark },
  paraiso: { light: paraisoLight, dark: paraisoDark },
  qtcreator: { light: qtcreatorLight, dark: qtcreatorDark },
  stackoverflow: { light: stackoverflowLight, dark: stackoverflowDark }
}

/** Swaps the highlight.js stylesheet for the chosen theme + light/dark mode. */
export function applyCodeTheme(name: string, mode: 'light' | 'dark') {
  const pair = codeStyles[name] || codeStyles.github
  const css = mode === 'dark' ? pair.dark : pair.light
  let tag = document.getElementById('mdgn-hljs') as HTMLStyleElement | null
  if (!tag) {
    tag = document.createElement('style')
    tag.id = 'mdgn-hljs'
    document.head.appendChild(tag)
  }
  if (tag.textContent !== css) tag.textContent = css
}

/* ------------------------------ line numbers ------------------------------ */

const lineNumberSlot = new Compartment()
/** Last state pushed to each view, so re-applying a no-op does not dispatch. */
const lineNumberApplied = new WeakMap<EditorView, boolean>()

/**
 * Adds or removes the line-number gutter on a live editor view.
 *
 * md-editor-v3 has no prop for editor line numbers (its `showCodeRowNumber`
 * only numbers code blocks in the preview), so the gutter is toggled through
 * CodeMirror's compartment API on the view the component exposes. Returns
 * false while the view does not exist yet so callers can retry.
 */
export function applyLineNumbers(view: EditorView | undefined | null, enabled: boolean): boolean {
  if (!view) return false
  if (lineNumberApplied.get(view) === enabled) return true
  const present = !!lineNumberSlot.get(view.state)
  if (!enabled && !present) {
    lineNumberApplied.set(view, false)
    return true
  }
  const next = enabled ? lineNumbers() : []
  view.dispatch({
    effects: present
      ? lineNumberSlot.reconfigure(next)
      : StateEffect.appendConfig.of(lineNumberSlot.of(next))
  })
  lineNumberApplied.set(view, enabled)
  return true
}

let ready = false

export function setupEditor() {
  if (ready) return
  ready = true
  config({
    editorExtensions: {
      highlight: { instance: hljs },
      mermaid: { instance: mermaid, enableZoom: true },
      katex: { instance: katex },
      prettier: { prettierInstance: prettier, parserMarkdownInstance: prettierMarkdown },
      cropper: { instance: Cropper },
      screenfull: { instance: screenfull }
    },
    editorConfig: {
      // Kept below Quasar's dialog layer (6000) so editor popups never cover a
      // modal window.
      zIndex: 5000,
      renderDelay: 260
    }
  })
}

/* ------------------------------ find in note ------------------------------ */

const findSlot = new Compartment()

/**
 * CodeMirror only paints match decorations while its own search panel is
 * "open". The app has its own find bar, so the panel is an empty, hidden
 * element that merely keeps the highlighter switched on.
 */
function hiddenFindPanel(): Panel {
  const dom = document.createElement('div')
  dom.hidden = true
  dom.style.display = 'none'
  dom.setAttribute('aria-hidden', 'true')
  return { dom }
}

/**
 * Adds the search state (plus the hidden panel factory) to a live editor view.
 * Called before every find operation because md-editor may rebuild the view
 * (mode switches, remounts) without it.
 */
export function ensureFindExtension(view: EditorView | undefined | null): EditorView | null {
  if (!view) return null
  if (findSlot.get(view.state) !== undefined) return view
  view.dispatch({
    effects: StateEffect.appendConfig.of(
      findSlot.of(search({ top: true, literal: true, createPanel: hiddenFindPanel }))
    )
  })
  return view
}

export type FindDirection = 'first' | 'next' | 'previous' | 'sync' | 'count'

export interface FindOptions {
  caseSensitive?: boolean
  wholeWord?: boolean
  /** Wrap around at the top / bottom of the note; defaults to true. */
  wrap?: boolean
}

export interface FindOutcome {
  total: number
  /** 1-based position of the selected match; 0 when the selection is not on one. */
  index: number
  /** 1-based line of the selected match; 0 when none is selected. */
  line: number
  /** True when a step hit the end and wrapping is switched off. */
  missed: boolean
}

/** Turns the match highlighter on (the hidden panel is kept open while the find dialog is). */
export function beginFind(view: EditorView): void {
  if (!searchPanelOpen(view.state)) openSearchPanel(view)
}

function buildQuery(keyword: string, options: FindOptions): SearchQuery {
  return new SearchQuery({
    search: keyword,
    literal: true,
    caseSensitive: options.caseSensitive === true,
    wholeWord: options.wholeWord === true
  })
}

function findOutcome(
  view: EditorView,
  matches: readonly { from: number; to: number }[]
): FindOutcome {
  const sel = view.state.selection.main
  const at = matches.findIndex((m) => m.from === sel.from && m.to === sel.to)
  return {
    total: matches.length,
    index: at + 1,
    line: at >= 0 ? view.state.doc.lineAt(matches[at].from).number : 0,
    missed: false
  }
}

/** Every match of the query in the document, in order. */
function collectMatches(view: EditorView, query: SearchQuery): { from: number; to: number }[] {
  const out: { from: number; to: number }[] = []
  if (!query.valid) return out
  // `getCursor` is iterable at runtime, but its declared type is a plain
  // Iterator, so step through it explicitly.
  const cursor = query.getCursor(view.state.doc)
  for (let step = cursor.next(); !step.done; step = cursor.next()) {
    out.push({ from: step.value.from, to: step.value.to })
  }
  return out
}

/**
 * Highlights every occurrence of `keyword` and, unless the direction is
 * `sync` / `count`, selects the match to visit next:
 * - `first`: first match at or after the selection, wrapping to the top;
 * - `next` / `previous`: step from the selected match (or the caret), wrapping;
 * - `sync`: leave the caret alone (used when the document / options change);
 * - `count`: tally matches and turn highlights on without moving the caret.
 *
 * `options.wrap` switches the wrap-around at the document ends off: a step
 * then reports `missed` instead of jumping to the other end.
 */
export function findInDocument(
  view: EditorView,
  keyword: string,
  direction: FindDirection,
  options: FindOptions = {}
): FindOutcome {
  const query = buildQuery(keyword, options)
  const matches = collectMatches(view, query)
  const current = findOutcome(view, matches)

  const setQuery = () => {
    if (!getSearchQuery(view.state).eq(query)) {
      view.dispatch({ effects: setSearchQuery.of(query) })
    }
  }

  if (direction === 'sync' || direction === 'count') {
    setQuery()
    return current
  }

  if (!matches.length) {
    setQuery()
    return { total: 0, index: 0, line: 0, missed: false }
  }

  const wrap = options.wrap !== false
  const sel = view.state.selection.main
  // Index of the match the current selection sits on (or a caret sits inside).
  const inside = matches.findIndex((m) => m.from <= sel.from && sel.to <= m.to)
  let target = -1
  let missed = false

  if (direction === 'first') {
    target = matches.findIndex((m) => m.from >= sel.from)
    if (target < 0) {
      if (wrap) target = 0
      else missed = true
    }
  } else if (direction === 'next') {
    if (inside >= 0) {
      target = inside + 1
      if (target >= matches.length) {
        if (wrap) target = 0
        else {
          target = -1
          missed = true
        }
      }
    } else {
      const after = matches.findIndex((m) => m.from >= sel.to)
      if (after >= 0) target = after
      else if (wrap) target = 0
      else missed = true
    }
  } else {
    // previous
    if (inside >= 0) {
      target = inside - 1
      if (target < 0) {
        if (wrap) target = matches.length - 1
        else {
          target = -1
          missed = true
        }
      }
    } else {
      let before = -1
      for (let i = 0; i < matches.length; i += 1) {
        if (matches[i].to <= sel.from) before = i
      }
      if (before >= 0) target = before
      else if (wrap) target = matches.length - 1
      else missed = true
    }
  }

  if (missed || target < 0) {
    // Keep the highlights on the current keyword, but leave the caret where it is.
    setQuery()
    return { ...current, total: matches.length, missed: true }
  }

  const pick = matches[target]
  const range = EditorSelection.range(pick.from, pick.to)
  view.dispatch({
    selection: EditorSelection.single(pick.from, pick.to),
    effects: [setSearchQuery.of(query), EditorView.scrollIntoView(range, { y: 'center' })],
    userEvent: 'select.search'
  })
  return {
    total: matches.length,
    index: target + 1,
    line: view.state.doc.lineAt(pick.from).number,
    missed: false
  }
}

/** Clears match highlights and closes the hidden panel. */
export function clearFind(view: EditorView | null | undefined): void {
  if (!view || findSlot.get(view.state) === undefined) return
  if (getSearchQuery(view.state).search !== '') {
    view.dispatch({ effects: setSearchQuery.of(new SearchQuery({ search: '' })) })
  }
  closeSearchPanel(view)
}

/**
 * Moves the selection to `keyword` on `line` (or the line start when the word
 * is no longer there) and centres that line in the editor. Used when a
 * workspace-wide search result opens a note.
 */
export function revealLine(view: EditorView, line: number, keyword = ''): boolean {
  if (line < 1 || line > view.state.doc.lines) return false
  const info = view.state.doc.line(line)
  let from = info.from
  let to = info.from
  if (keyword) {
    const at = info.text.toLowerCase().indexOf(keyword.toLowerCase())
    if (at >= 0) {
      from = info.from + at
      to = from + keyword.length
    }
  }
  const range = from === to ? EditorSelection.cursor(from) : EditorSelection.range(from, to)
  view.dispatch({
    selection: EditorSelection.single(from, to),
    effects: EditorView.scrollIntoView(range, { y: 'center' }),
    userEvent: 'select.search'
  })
  view.focus()
  return true
}
