/**
 * Editor wiring for md-editor-v3.
 *
 * Everything the editor normally pulls from unpkg (highlight.js, mermaid, KaTeX,
 * prettier, cropper, screenfull) is injected from the local bundle so the app
 * works offline and highlights the full language set instead of a CDN subset.
 */
import { config } from 'md-editor-v3'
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
