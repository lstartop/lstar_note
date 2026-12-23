/**
 * Thin wrapper around the generated Wails bindings. Every backend method returns
 * the uniform `{ code, message, data }` envelope; `unwrap` turns a non zero code
 * into a typed `ApiError` so stores can handle failures uniformly.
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

export const api = {
  workspace: {
    list: () => unwrap<Workspace[]>(WorkspaceService.List()),
    createLocal: (path: string) => unwrap<Workspace>(WorkspaceService.CreateLocal(path)),
    clone: (url: string, destDir: string, branch: string) =>
      unwrap<Workspace>(WorkspaceService.Clone(url, destDir, branch)),
    remove: (id: string) => unwrap<boolean>(WorkspaceService.Remove(id)),
    /** Android/desktop: empty the workspace folder and drop its git history. */
    reset: (id: string) => unwrap<Workspace>(WorkspaceService.Reset(id)),
    /**
     * Empties a workspace folder that cannot be written into and rebuilds the
     * repository, keeping the remote binding. The old tree is renamed aside,
     * not deleted.
     */
    repairFolder: (id: string) => unwrap<Workspace>(WorkspaceService.RepairFolder(id)),
    /**
     * Android launch check: whether the notes folder ("" = the fixed default)
     * can be written into, and how much is already there.
     */
    inspectFolder: (path: string) => unwrap<FolderInspection>(WorkspaceService.InspectFolder(path)),
    /** Renames the folder aside and creates an empty one in its place. */
    resetFolder: (path: string) => unwrap<Workspace | { path: string }>(WorkspaceService.ResetFolder(path)),
    setCurrent: (id: string) => unwrap<Workspace>(WorkspaceService.SetCurrent(id)),
    pickFolder: () => unwrap<string>(WorkspaceService.PickFolder()),
    defaultRoot: () => unwrap<string>(WorkspaceService.DefaultRoot()),
    /**
     * Packs the library into a zip staged in the app sandbox. Android hands the
     * path to the system save dialog; desktop reports where it landed.
     */
    export: (id: string) => unwrap<ExportFile>(WorkspaceService.Export(id))
  },
  system: {
    safeArea: () => unwrap<{ top: number; bottom: number; left: number; right: number }>(SystemService.SafeArea()),
    openURL: (url: string) => unwrap<boolean>(SystemService.OpenURL(url))
  },
  tree: {
    get: (wsId: string) => unwrap<TreeNode>(TreeService.Get(wsId)),
    /** Saves the drag order of one directory ("" = root) into the workspace config. */
    reorder: (wsId: string, dir: string, paths: string[]) =>
      unwrap<boolean>(TreeService.Reorder(wsId, dir, paths))
  },
  doc: {
    read: (wsId: string, path: string) => unwrap<DocPayload>(DocService.Read(wsId, path)),
    create: (wsId: string, dir: string, title: string, content: string) =>
      unwrap<PathTitle>(DocService.Create(wsId, dir, title, content)),
    save: (wsId: string, path: string, content: string) =>
      unwrap<SaveInfo>(DocService.Save(wsId, path, content)),
    remove: (wsId: string, path: string) => unwrap<boolean>(DocService.Delete(wsId, path)),
    move: (wsId: string, fromPath: string, toDir: string) =>
      unwrap<PathOnly>(DocService.Move(wsId, fromPath, toDir)),
    rename: (wsId: string, path: string, newTitle: string) =>
      unwrap<PathOnly>(DocService.Rename(wsId, path, newTitle)),
    search: (wsId: string, keyword: string, limit: number) =>
      unwrap<SearchHit[]>(DocService.Search(wsId, keyword, limit))
  },
  dir: {
    create: (wsId: string, parent: string, name: string) =>
      unwrap<PathOnly>(DirService.Create(wsId, parent, name)),
    rename: (wsId: string, path: string, newName: string) =>
      unwrap<PathOnly>(DirService.Rename(wsId, path, newName)),
    remove: (wsId: string, path: string) => unwrap<boolean>(DirService.Delete(wsId, path))
  },
  asset: {
    save: (wsId: string, docPath: string, fileName: string, base64: string) =>
      unwrap<PathOnly>(AssetService.Save(wsId, docPath, fileName, base64)),
    /** Removes pictures under assets/ that no note mentions. */
    cleanUnused: (wsId: string) => unwrap<AssetCleanup>(AssetService.CleanUnused(wsId))
  },
  auth: {
    saveToken: (provider: string, token: string) =>
      unwrap<AuthResult>(AuthService.SaveToken(provider, token)),
    list: () => unwrap<AccountView>(AuthService.List()),
    logout: (provider: string, login: string) =>
      unwrap<boolean>(AuthService.Logout(provider, login)),
    repoList: (provider: string, login: string, page: number) =>
      unwrap<RepoListResult>(AuthService.RepoList(provider, login, page)),
    createRepo: (provider: string, login: string, name: string, isPrivate: boolean, autoInit: boolean) =>
      unwrap<CreateRepoResult>(AuthService.CreateRepo(provider, login, name, isPrivate, autoInit))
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
    ) => unwrap<BindOutcome>(RemoteService.Bind(wsId, url, provider, login, branch, mode)),
    unbind: (wsId: string) => unwrap<boolean>(RemoteService.Unbind(wsId))
  },
  git: {
    status: (wsId: string) => unwrap<GitStatus>(GitService.Status(wsId)),
    fetch: (wsId: string) => unwrap<{ behind: number }>(GitService.Fetch(wsId)),
    pull: (wsId: string, preCommit: boolean, autoResolve: 'local' | 'remote' = 'local') =>
      unwrap<PullResult>(GitService.Pull(wsId, preCommit, autoResolve)),
    push: (wsId: string) => unwrap<PushResult>(GitService.Push(wsId)),
    resetToRemote: (wsId: string) => unwrap<PullResult>(GitService.ResetToRemote(wsId)),
    previewMessage: (wsId: string) => unwrap<{ message: string }>(GitService.PreviewMessage(wsId)),
    resolveConflict: (wsId: string, path: string, strategy: 'local' | 'remote') =>
      unwrap<{ ok: boolean }>(GitService.ResolveConflict(wsId, path, strategy)),
    conflictDetail: (wsId: string, path: string) =>
      unwrap<ConflictDetail>(GitService.ConflictDetail(wsId, path)),
    branchSet: (wsId: string, branch: string) => unwrap<boolean>(GitService.BranchSet(wsId, branch)),
    restore: (wsId: string, path: string) =>
      unwrap<{ path: string; content: string }>(GitService.Restore(wsId, path))
  },
  settings: {
    get: () => unwrap<AppInfo>(SettingsService.Get()),
    save: (next: Settings) => unwrap<boolean>(SettingsService.Save(next)),
    clearCache: () => unwrap<boolean>(SettingsService.ClearCache())
  },
  window: {
    /** Opens Explorer on a workspace note/folder; a file is highlighted. */
    reveal: (wsId: string, path: string) => unwrap<boolean>(WindowService.RevealInExplorer(wsId, path))
  }
}
