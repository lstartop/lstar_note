import { Dialog } from 'quasar'
import { api, ApiError } from '@/api/client'
import type { FolderInspection } from '@/api/types'
import { toastError } from '@/stores/ui'

/** Backend code for "the notes folder itself cannot be written". */
const CODE_FOLDER_BLOCKED = 1005

/** True when the failure is about the folder, not about the remote. */
function isFolderBlocked(err: unknown): boolean {
  return err instanceof ApiError && err.code === CODE_FOLDER_BLOCKED
}

/** One yes/no dialog with the wording each repair deserves. */
function ask(options: {
  title: string
  message: string
  ok: string
  cancel: string
}): Promise<boolean> {
  return new Promise((resolve) => {
    Dialog.create({
      title: options.title,
      message: options.message,
      ok: options.ok,
      cancel: options.cancel,
      persistent: true
    })
      .onOk(() => resolve(true))
      .onCancel(() => resolve(false))
      .onDismiss(() => resolve(false))
  })
}

/**
 * Runs a repair and reports whether it worked. The backend renames the old
 * tree to "<name>-old-<time>" instead of deleting it, and keeps the remote
 * binding so the library can be pulled back.
 */
async function runReset(action: () => Promise<unknown>): Promise<boolean> {
  try {
    await action()
    return true
  } catch (err) {
    toastError(err)
    return false
  }
}

/**
 * Offers to empty the notes folder so it can be pulled back down.
 *
 * A note that cannot be overwritten (a file held open, a half-written folder)
 * stops every pull on it. Retrying never helps — the only repair is to empty
 * the folder and take the copies from the remote.
 *
 * Returns true when the folder was reset, so the caller can retry.
 */
export async function offerFolderRepair(err: unknown, wsId: string): Promise<boolean> {
  if (!isFolderBlocked(err) || !wsId) return false
  const accepted = await ask({
    title: '笔记目录里有无法写入的文件',
    message:
      '这些笔记无法被覆盖（文件被占用或目录损坏），重试也不会成功。' +
      '可以清空这个目录，再从云端把笔记拉回来吗？' +
      '原有内容不会被删除，会整体改名成 lstarnote-old-时间 保留在原位置。',
    ok: '清空并重新拉取',
    cancel: '取消'
  })
  if (!accepted) return false
  return runReset(() => api.workspace.repairFolder(wsId))
}

/**
 * The launch check found a folder that cannot be written into. Offer the one
 * repair that works, before the reader ever hits a sync error.
 *
 * Returns true when the folder was reset, so the caller can go on and pull.
 */
export async function offerFolderReset(
  report: FolderInspection,
  hasRemote: boolean
): Promise<boolean> {
  const details = [report.reason ? `${report.reason}。` : '']
  if (report.notes > 0) details.push(`文件夹里现在有 ${report.notes} 篇笔记。`)
  if (report.blockedNames.length) {
    details.push(`例如：${report.blockedNames.slice(0, 3).join('、')}`)
  }
  details.push(
    hasRemote
      ? '可以清空后立刻从云端重新拉取，笔记不会丢。'
      : '可以清空后从空白开始写。'
  )
  details.push('原有内容不会被删除，会整体改名成 lstarnote-old-时间 保留在原位置。')

  const accepted = await ask({
    title: '笔记文件夹需要重新开始',
    message: details.join(''),
    ok: hasRemote ? '清空并重新拉取' : '清空并开始',
    cancel: '暂不处理'
  })
  if (!accepted) return false
  return runReset(() => api.workspace.resetFolder(report.path))
}

/**
 * A folder that already holds notes. Nothing is broken, so both choices are
 * valid: keep them, or start clean.
 */
export async function askClearExistingNotes(report: FolderInspection): Promise<boolean> {
  const amount = report.notes > 0 ? `${report.notes} 篇笔记` : '一些文件'
  const accepted = await ask({
    title: '文件夹里已经有笔记',
    message:
      `笔记目录里已经有${amount}。` +
      '清空后可以重新开始，也可以绑定云端把笔记拉回来。' +
      '原有内容不会被删除，会整体改名成 lstarnote-old-时间 保留在原位置。',
    ok: '清空并开始',
    cancel: '保留并继续'
  })
  if (!accepted) return false
  return runReset(() => api.workspace.resetFolder(report.path))
}
