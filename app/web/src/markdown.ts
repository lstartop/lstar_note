/**
 * md-editor-v3 offline wiring: mermaid / katex / highlight.js are injected from
 * local npm packages, never from a CDN (spec FR-7).
 */
import { config } from 'md-editor-v3'
import mermaid from 'mermaid'
import katex from 'katex'
import hljs from 'highlight.js'
import 'katex/dist/katex.min.css'

let mermaidTheme: 'default' | 'dark' = 'default'

/**
 * Markdown previews reference workspace images with relative paths, so the
 * renderer needs the active workspace and note folder to build a URL the
 * asset server can serve (FR-7 / 11.4).
 */
let assetCtx = { wsId: '', dir: '' }

export function setAssetContext(wsId: string, docPath: string) {
  const cut = docPath.lastIndexOf('/')
  assetCtx = { wsId, dir: cut < 0 ? '' : docPath.slice(0, cut) }
}

function normalizeRel(src: string) {
  const stack = assetCtx.dir ? assetCtx.dir.split('/').filter(Boolean) : []
  for (const part of src.split('/')) {
    if (!part || part === '.') continue
    if (part === '..') stack.pop()
    else stack.push(part)
  }
  return stack
}

function assetURL(raw: string): string {
  if (!raw || !assetCtx.wsId) return raw
  // Absolute URLs, anchors and inline data stay untouched.
  if (/^(?:[a-z][a-z0-9+.-]*:|\/\/|\/|#)/i.test(raw)) return raw
  let src = raw
  try {
    src = decodeURI(raw)
  } catch {
    /* keep the raw value when it is not valid percent-encoding */
  }
  const [clean] = src.split('#')
  if (!clean) return raw
  return assetHttpURL(assetCtx.wsId, normalizeRel(clean).join('/'))
}

/**
 * Resolves a workspace relative path (for example "assets/资料/a.png") into the
 * URL served by the asset HTTP bridge.
 */
export function assetHttpURL(wsId: string, relPath: string): string {
  const path = relPath
    .split('/')
    .filter(Boolean)
    .map((part) => encodeURIComponent(part))
    .join('/')
  return `/ws-asset/${encodeURIComponent(wsId)}/${path}`
}

/**
 * Builds the reference a note uses for an asset: relative to the note folder,
 * so moving the folder keeps the picture resolvable (spec 11.4).
 */
export function noteRelativeAsset(docPath: string, assetPath: string): string {
  const dir = docPath.includes('/') ? docPath.slice(0, docPath.lastIndexOf('/')) : ''
  if (!dir) return `./${assetPath}`
  const depth = dir.split('/').filter(Boolean).length
  return `${'../'.repeat(depth)}${assetPath}`
}

/**
 * Mermaid reads its options once per call, so the theme switch and the initial
 * setup share this single definition instead of duplicating it.
 *
 * `securityLevel: 'antiscript'` keeps HTML labels (`<b>`, `<br>`) but strips
 * scripts and event attributes. `'loose'` would let a note pulled from a shared
 * repo run script inside the preview.
 */
function initMermaid() {
  mermaid.initialize({
    startOnLoad: false,
    theme: mermaidTheme,
    securityLevel: 'antiscript',
    fontFamily: 'Inter, "PingFang SC", "Microsoft YaHei", sans-serif'
  })
}

export function setupMarkdown() {
  initMermaid()

  config({
    editorExtensions: {
      highlight: { instance: hljs },
      mermaid: { instance: mermaid },
      katex: { instance: katex }
    },
    markdownItConfig(md) {
      // HTML rendering stays disabled so previews are always sanitized.
      md.set({ html: false, breaks: true, linkify: true })

      const renderImage = md.renderer.rules.image
      md.renderer.rules.image = (tokens, idx, options, env, self) => {
        const token = tokens[idx]
        const src = token.attrGet('src') || ''
        const next = assetURL(src)
        if (next !== src) token.attrSet('src', next)
        return renderImage
          ? renderImage(tokens, idx, options, env, self)
          : self.renderToken(tokens, idx, options)
      }

      // Typora / Obsidian style ==highlight== becomes <mark>. Raw HTML stays
      // disabled, so the preview keeps sanitizing everything else.
      md.inline.ruler.before('emphasis', 'mdgn-mark', (state: any, silent: boolean) => {
        const start = state.pos
        if (state.src.charCodeAt(start) !== 0x3d || state.src.charCodeAt(start + 1) !== 0x3d) {
          return false
        }
        const end = state.src.indexOf('==', start + 2)
        if (end < 0) return false
        const text = state.src.slice(start + 2, end)
        if (!text.trim()) return false
        if (!silent) {
          const open = state.push('mdgn_mark_open', 'mark', 1)
          open.markup = '=='
          open.attrSet('class', 'mdgn-mark')
          state.push('text', '', 0).content = text
          state.push('mdgn_mark_close', 'mark', -1).markup = '=='
        }
        state.pos = end + 2
        return true
      })
    }
  })
}

export function applyMermaidTheme(dark: boolean) {
  const next = dark ? 'dark' : 'default'
  if (next === mermaidTheme) return
  mermaidTheme = next
  initMermaid()
}
