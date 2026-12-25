/**
 * Thin wrapper around the generated Wails bindings (desktop / Android) and the
 * local HTTP API (web mode). Every backend method returns the uniform
 * `{ code, message, data }` envelope; `unwrap` turns a non zero code into a
 * typed `ApiError` so stores can handle failures uniformly.
 */
import {
  AssetService,
  AuthService,
  DirService,
  DocService,
  GitService,
  RemoteService,
  SettingsService,
  SystemService,
  TreeService,
  WindowService,
  WorkspaceService
} from '../../bindings/md-git-notes/internal/app/index.js'
import { isWeb } from '@/utils/platform'

import type {
  AccountView,
  AppInfo,
  AssetCleanup,
  AuthResult,
  BindOutcome,
  ConflictDetail,
  CreateRepoResult,
  DocPayload,
  ExportFile,
  FolderInspection,
  GitStatus,
  PathOnly,
  PathTitle,
  PullResult,
  PushResult,
  RepoListResult,
  SaveInfo,
  SearchHit,
  Settings,
  TreeNode,
  UIMigration,
  Workspace
} from './types'

export class ApiError extends Error {
  code: number

  constructor(code: number, message: string) {
    super(message)
    this.code = code
    this.name = 'ApiError'
  }
}

interface Envelope<T> {
  code: number
  message: string
  data: T
}

async function unwrap<T>(call: Promise<Envelope<T> | null>): Promise<T> {
  const res = await call
  if (!res) {
    throw new ApiError(9999, '没有收到后端响应')
  }
  if (res.code !== 0) {
    throw new ApiError(res.code, res.message || '操作失败')
  }
  return res.data as T
}

type DesktopCall = (...args: any[]) => Promise<Envelope<unknown> | null>

/**
 * Desktop transport: one entry per backend method, forwarding to the generated
 * Wails binding. Web mode never touches this table — it POSTs to
 * `/api/<Service>.<Method>` instead, which the Go webapi layer maps back to the
 * very same service methods.
 */
const desktopCalls: Record<string, DesktopCall> = {
  'workspace.List': () => WorkspaceService.List(),
  'workspace.CreateLocal': (path) => WorkspaceService.CreateLocal(path),
  'workspace.Clone': (url, destDir, branch) => WorkspaceService.Clone(url, destDir, branch),
  'workspace.Remove': (id) => WorkspaceService.Remove(id),
  'workspace.Reset': (id) => WorkspaceService.Reset(id),
  'workspace.RepairFolder': (id) => WorkspaceService.RepairFolder(id),
  'workspace.InspectFolder': (path) => WorkspaceService.InspectFolder(path),
  'workspace.ResetFolder': (path) => WorkspaceService.ResetFolder(path),
  'workspace.SetCurrent': (id) => WorkspaceService.SetCurrent(id),
  'workspace.PickFolder': () => WorkspaceService.PickFolder(),
  'workspace.DefaultRoot': () => WorkspaceService.DefaultRoot(),
  'workspace.Export': (id) => WorkspaceService.Export(id),
  'system.SafeArea': () => SystemService.SafeArea(),
  'system.OpenURL': (url) => SystemService.OpenURL(url),
  'tree.Get': (wsId) => TreeService.Get(wsId),
  'tree.Reorder': (wsId, dir, paths) => TreeService.Reorder(wsId, dir, paths),
  'doc.Read': (wsId, path) => DocService.Read(wsId, path),
  'doc.Create': (wsId, dir, title, content) => DocService.Create(wsId, dir, title, content),
  'doc.Save': (wsId, path, content) => DocService.Save(wsId, path, content),
  'doc.Delete': (wsId, path) => DocService.Delete(wsId, path),
  'doc.Move': (wsId, fromPath, toDir) => DocService.Move(wsId, fromPath, toDir),
  'doc.Rename': (wsId, path, newTitle) => DocService.Rename(wsId, path, newTitle),
  'doc.Search': (wsId, keyword, limit) => DocService.Search(wsId, keyword, limit),
  'dir.Create': (wsId, parent, name) => DirService.Create(wsId, parent, name),
  'dir.Rename': (wsId, path, newName) => DirService.Rename(wsId, path, newName),
  'dir.Delete': (wsId, path) => DirService.Delete(wsId, path),
  'asset.Save': (wsId, docPath, fileName, base64) =>
    AssetService.Save(wsId, docPath, fileName, base64),
  'asset.CleanUnused': (wsId) => AssetService.CleanUnused(wsId),
  'auth.SaveToken': (provider, token) => AuthService.SaveToken(provider, token),
  'auth.List': () => AuthService.List(),
  'auth.Logout': (provider, login) => AuthService.Logout(provider, login),
  'auth.RepoList': (provider, login, page) => AuthService.RepoList(provider, login, page),
  'auth.CreateRepo': (provider, login, name, isPrivate, autoInit) =>
    AuthService.CreateRepo(provider, login, name, isPrivate, autoInit),
  'remote.Bind': (wsId, url, provider, login, branch, mode) =>
    RemoteService.Bind(wsId, url, provider, login, branch, mode),
  'remote.Unbind': (wsId) => RemoteService.Unbind(wsId),
  'git.Status': (wsId) => GitService.Status(wsId),
  'git.Fetch': (wsId) => GitService.Fetch(wsId),
  'git.Pull': (wsId, preCommit, autoResolve) => GitService.Pull(wsId, preCommit, autoResolve),
  'git.Push': (wsId) => GitService.Push(wsId),
  'git.ResetToRemote': (wsId) => GitService.ResetToRemote(wsId),
  'git.PreviewMessage': (wsId) => GitService.PreviewMessage(wsId),
  'git.ResolveConflict': (wsId, path, strategy) =>
    GitService.ResolveConflict(wsId, path, strategy),
  'git.ConflictDetail': (wsId, path) => GitService.ConflictDetail(wsId, path),
  'git.BranchSet': (wsId, branch) => GitService.BranchSet(wsId, branch),
  'git.Restore': (wsId, path) => GitService.Restore(wsId, path),
  'settings.Get': () => SettingsService.Get(),
  'settings.Save': (next) => SettingsService.Save(next),
  'settings.ClearCache': () => SettingsService.ClearCache(),
  'settings.SetLastDoc': (wsId, path) => SettingsService.SetLastDoc(wsId, path),
  'settings.SetTreeExpanded': (wsId, paths) => SettingsService.SetTreeExpanded(wsId, paths),
  'settings.MigrateUIState': (next) => SettingsService.MigrateUIState(next),
  'window.RevealInExplorer': (wsId, path) => WindowService.RevealInExplorer(wsId, path)
}

async function invoke<T>(name: string, ...args: unknown[]): Promise<T> {
  if (isWeb) {
    let res: Response
    try {
      res = await fetch(`/api/${name}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(args),
        credentials: 'same-origin'
      })
    } catch {
      throw new ApiError(9999, '无法连接到后台服务，请确认程序仍在运行')
    }
    if (res.status === 401) {
      throw new ApiError(401, '未授权：请右键托盘图标重新打开浏览器')
    }
    if (!res.ok) {
      throw new ApiError(res.status, `请求失败（${res.status}）`)
    }
    return unwrap<T>(res.json() as Promise<Envelope<T>>)
  }

  const fn = desktopCalls[name]
  if (!fn) {
    throw new ApiError(9999, `未知接口：${name}`)
  }
  return unwrap<T>(fn(...args) as Promise<Envelope<T> | null>)
}

export const api = {
  workspace: {
    list: () => invoke<Workspace[]>('workspace.List'),
    createLocal: (path: string) => invoke<Workspace>('workspace.CreateLocal', path),
    clone: (url: string, destDir: string, branch: string) =>
      invoke<Workspace>('workspace.Clone', url, destDir, branch),
    remove: (id: string) => invoke<boolean>('workspace.Remove', id),
    /** Android/desktop: empty the workspace folder and drop its git history. */
    reset: (id: string) => invoke<Workspace>('workspace.Reset', id),
    /**
     * Empties a workspace folder that cannot be written into and rebuilds the
     * repository, keeping the remote binding. The old tree is renamed aside,
     * not deleted.
     */
    repairFolder: (id: string) => invoke<Workspace>('workspace.RepairFolder', id),
    /**
     * Android launch check: whether the notes folder ("" = the fixed default)
     * can be written into, and how much is already there.
     */
    inspectFolder: (path: string) => invoke<FolderInspection>('workspace.InspectFolder', path),
    /** Renames the folder aside and creates an empty one in its place. */
    resetFolder: (path: string) =>
      invoke<Workspace | { path: string }>('workspace.ResetFolder', path),
    setCurrent: (id: string) => invoke<Workspace>('workspace.SetCurrent', id),
    pickFolder: () => invoke<string>('workspace.PickFolder'),
    defaultRoot: () => invoke<string>('workspace.DefaultRoot'),
    /**
     * Packs the library into a zip staged in the app sandbox. Android hands the
     * path to the system save dialog; desktop reports where it landed.
     */
    export: (id: string) => invoke<ExportFile>('workspace.Export', id)
  },
  system: {
    safeArea: () =>
      invoke<{ top: number; bottom: number; left: number; right: number }>('system.SafeArea'),
    openURL: (url: string) => invoke<boolean>('system.OpenURL', url)
  },
  tree: {
    get: (wsId: string) => invoke<TreeNode>('tree.Get', wsId),
    /** Saves the drag order of one directory ("" = root) into the workspace config. */
    reorder: (wsId: string, dir: string, paths: string[]) =>
      invoke<boolean>('tree.Reorder', wsId, dir, paths)
  },
  doc: {
    read: (wsId: string, path: string) => invoke<DocPayload>('doc.Read', wsId, path),
    create: (wsId: string, dir: string, title: string, content: string) =>
      invoke<PathTitle>('doc.Create', wsId, dir, title, content),
    save: (wsId: string, path: string, content: string) =>
      invoke<SaveInfo>('doc.Save', wsId, path, content),
    remove: (wsId: string, path: string) => invoke<boolean>('doc.Delete', wsId, path),
    move: (wsId: string, fromPath: string, toDir: string) =>
      invoke<PathOnly>('doc.Move', wsId, fromPath, toDir),
    rename: (wsId: string, path: string, newTitle: string) =>
      invoke<PathOnly>('doc.Rename', wsId, path, newTitle),
    search: (wsId: string, keyword: string, limit: number) =>
      invoke<SearchHit[]>('doc.Search', wsId, keyword, limit)
  },
  dir: {
    create: (wsId: string, parent: string, name: string) =>
      invoke<PathOnly>('dir.Create', wsId, parent, name),
    rename: (wsId: string, path: string, newName: string) =>
      invoke<PathOnly>('dir.Rename', wsId, path, newName),
    remove: (wsId: string, path: string) => invoke<boolean>('dir.Delete', wsId, path)
  },
  asset: {
    save: (wsId: string, docPath: string, fileName: string, base64: string) =>
      invoke<PathOnly>('asset.Save', wsId, docPath, fileName, base64),
    /** Removes pictures under assets/ that no note mentions. */
    cleanUnused: (wsId: string) => invoke<AssetCleanup>('asset.CleanUnused', wsId)
  },
  auth: {
    saveToken: (provider: string, token: string) =>
      invoke<AuthResult>('auth.SaveToken', provider, token),
    list: () => invoke<AccountView>('auth.List'),
    logout: (provider: string, login: string) =>
      invoke<boolean>('auth.Logout', provider, login),
    repoList: (provider: string, login: string, page: number) =>
      invoke<RepoListResult>('auth.RepoList', provider, login, page),
    createRepo: (provider: string, login: string, name: string, isPrivate: boolean, autoInit: boolean) =>
      invoke<CreateRepoResult>('auth.CreateRepo', provider, login, name, isPrivate, autoInit)
  },
  remote: {
    /**
     * mode decides what happens when the folder already holds notes that the
     * remote has with different content: '' asks first (needsChoice), 'remote'
     * takes the cloud copy, 'commit' commits the local notes and merges.
     */
    bind: (
      wsId: string,
      url: string,
      provider: string,
      login: string,
      branch: string,
      mode: '' | 'remote' | 'commit' = ''
    ) => invoke<BindOutcome>('remote.Bind', wsId, url, provider, login, branch, mode),
    unbind: (wsId: string) => invoke<boolean>('remote.Unbind', wsId)
  },
  git: {
    status: (wsId: string) => invoke<GitStatus>('git.Status', wsId),
    fetch: (wsId: string) => invoke<{ behind: number }>('git.Fetch', wsId),
    pull: (wsId: string, preCommit: boolean, autoResolve: 'local' | 'remote' = 'local') =>
      invoke<PullResult>('git.Pull', wsId, preCommit, autoResolve),
    push: (wsId: string) => invoke<PushResult>('git.Push', wsId),
    resetToRemote: (wsId: string) => invoke<PullResult>('git.ResetToRemote', wsId),
    previewMessage: (wsId: string) => invoke<{ message: string }>('git.PreviewMessage', wsId),
    resolveConflict: (wsId: string, path: string, strategy: 'local' | 'remote') =>
      invoke<{ ok: boolean }>('git.ResolveConflict', wsId, path, strategy),
    conflictDetail: (wsId: string, path: string) =>
      invoke<ConflictDetail>('git.ConflictDetail', wsId, path),
    branchSet: (wsId: string, branch: string) => invoke<boolean>('git.BranchSet', wsId, branch),
    restore: (wsId: string, path: string) =>
      invoke<{ path: string; content: string }>('git.Restore', wsId, path)
  },
  settings: {
    get: () => invoke<AppInfo>('settings.Get'),
    save: (next: Settings) => invoke<boolean>('settings.Save', next),
    clearCache: () => invoke<boolean>('settings.ClearCache'),
    setLastDoc: (wsId: string, path: string) =>
      invoke<boolean>('settings.SetLastDoc', wsId, path),
    setTreeExpanded: (wsId: string, paths: string[]) =>
      invoke<boolean>('settings.SetTreeExpanded', wsId, paths),
    migrateUIState: (next: UIMigration) => invoke<boolean>('settings.MigrateUIState', next)
  },
  window: {
    /** Opens Explorer on a workspace note/folder; a file is highlighted. */
    reveal: (wsId: string, path: string) =>
      invoke<boolean>('window.RevealInExplorer', wsId, path)
  }
}
