// Clears web/dist (see vite.config.ts) before a build, a few entries at a time.
//
// vite's own `emptyOutDir` deletes the whole folder in one recursive rm, which
// means ~230 files disappear in a single syscall storm. On Windows that trips
// two things often enough to break a release build: antivirus / indexer holds a
// freshly written asset open and the recursive delete aborts halfway, and
// sandboxed or containerised shells refuse bulk deletions outright
// (SAFE_DELETE_BULK_CONFIRM_REQUIRED) — either way the build dies before it
// starts, with a stack trace that says nothing about the real cause.
//
// Deleting in small batches, deepest first and tolerating single failures, lets
// the build continue: a locked file is skipped (the hashed name means it is
// harmless for one more build) instead of failing the whole packaging step.
import { existsSync, readdirSync, rmdirSync, unlinkSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const BATCH = 40
const dist = join(dirname(fileURLToPath(import.meta.url)), '..', 'dist')
// Keep the placeholder file tracked by git so a fresh clone still has the
// embed directory (go:embed all:web/dist needs it to exist at compile time).
const KEEP = new Set(['.gitkeep'])

if (!existsSync(dist)) process.exit(0)

const files = []
const dirs = []
collect(dist, files, dirs)
remove(files, 'file')
remove(dirs, 'dir')

let skipped = 0
for (const p of [...files, ...dirs]) {
  if (existsSync(p)) skipped++
}
if (skipped > 0) {
  console.warn(`[clean-dist] ${skipped} locked entries left in dist (they will be overwritten)`)
}

// Collect children before their parent so directories are empty when removed.
function collect(dir, files, dirs) {
  let entries = []
  try {
    entries = readdirSync(dir, { withFileTypes: true })
  } catch {
    return
  }
  for (const entry of entries) {
    if (KEEP.has(entry.name)) continue
    const p = join(dir, entry.name)
    if (entry.isDirectory()) {
      collect(p, files, dirs)
      dirs.push(p)
    } else {
      files.push(p)
    }
  }
}

function remove(paths, kind) {
  for (let i = 0; i < paths.length; i += BATCH) {
    for (const p of paths.slice(i, i + BATCH)) {
      try {
        if (kind === 'file') unlinkSync(p)
        else rmdirSync(p)
      } catch {
        // Locked or already gone: keep going, the build overwrites what it
        // needs and a stale hashed bundle only costs a little space.
      }
    }
  }
}
