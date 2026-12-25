/**
 * Frontend mirror of the Go models (spec 5.1 / 9). The call signatures come from
 * the generated bindings, these types only describe the `data` payloads of the
 * uniform `{ code, message, data }` envelope.
 */

export interface GitBinding {
  provider: 'github' | 'gitee'
  host: string
  owner: string
  repo: string
  branch: string
  remoteUrl: string
  lastPullAt: number
  lastPushAt: number
}

/** What a binding did, and whether the user still has to pick a side. */
export interface BindOutcome {
  binding: GitBinding | null
  needsChoice: boolean
  differing: string[]
}

export interface Workspace {
  id: string
  name: string
  mode: 'local' | 'remote' | 'missing'
  localPath: string
  git: GitBinding | null
  createdAt: number
  lastOpenAt: number
}

export type GitState = 'clean' | 'modified' | 'untracked' | 'conflict' | 'deleted'

/**
 * Launch check of a notes folder. `needsReset` means writing cannot work until
 * the folder is cleared; `notes` says how much is already in it.
 */
export interface FolderInspection {
  path: string
  exists: boolean
  notes: number
  entries: number
  blocked: number
  blockedNames: string[]
  needsReset: boolean
  reason: string
}

export interface TreeNode {
  name: string
  path: string
  type: 'dir' | 'file'
  size: number
  mtime: number
  gitState: GitState
  children?: TreeNode[]
}

export interface DocPayload {
  path: string
  title: string
  content: string
  mtime: number
  gitState: GitState
}

export interface Change {
  path: string
  action: 'new' | 'modify' | 'delete' | 'move' | 'rename' | 'dirNew' | 'dirDelete'
}

export interface GitStatus {
  hasRemote: boolean
  branch: string
  ahead: number
  behind: number
  changes: Change[]
  dirty: boolean
  conflicts: string[]
  message: string
  binding: GitBinding | null
}

export interface PullResult {
  updated: string[]
  conflicts: string[]
  /** 本次拉取产生的本地提交是否已经推送到远端 */
  pushed: boolean
  /** 没有推送成功时的原因 */
  pushError: string
}

export interface PushResult {
  commitId: string
  message: string
  files: string[]
}

export interface ConflictDetail {
  path: string
  title: string
  local: string
  remote: string
}

export interface Account {
  provider: string
  login: string
  avatar: string
  host: string
  createdAt: number
}

export interface AccountView {
  provider: string
  login: string
  avatar: string
  host: string
  createdAt: number
  secureStore: boolean
  accounts: Account[] | null
}

export interface Repo {
  name: string
  fullName: string
  owner: string
  private: boolean
  cloneUrl: string
  defaultBranch: string
}

export interface RepoListResult {
  repos: Repo[] | null
  page: number
}

export interface AuthResult {
  login: string
  avatar: string
  provider: string
  host: string
}

export interface CreateRepoResult {
  remoteUrl: string
  owner: string
  repo: string
  branch: string
}

export interface Settings {
  theme: 'system' | 'light' | 'dark'
  fontSize: number
  fontFamily: string
  autoSaveMs: number
  defaultBranch: string
  previewTheme: string
  codeTheme: string
  showAssetsDir: boolean
  showLineNumbers: boolean
}

export interface AppInfo {
  settings: Settings
  secureStorage: boolean
  version: string
  configDir: string
  platform: string
  currentWorkspaceId: string
  lastDoc: Record<string, string>
  treeExpanded: Record<string, string[]>
  uiMigrated: boolean
}

/** Legacy localStorage values moved into config.json on first launch. */
export interface UIMigration {
  previewTheme?: string
  codeTheme?: string
  showAssetsDir?: boolean
  lastDoc?: Record<string, string>
  treeExpanded?: Record<string, string[]>
  currentWorkspaceId?: string
}

export interface SearchHit {
  path: string
  title: string
  snippet: string
  /** 1-based line of the body match; 0 when only the title matched. */
  line: number
}

export interface PathTitle {
  path: string
  title: string
}

export interface PathOnly {
  path: string
}

export interface SaveInfo {
  mtime: number
}

/** Archive staged by the backend for the system "save as" dialog. */
export interface ExportFile {
  path: string
  name: string
  files: number
  /** The reader closed the "save as" dialog; nothing was written. */
  cancelled: boolean
}

/** Outcome of removing pictures that no note references. */
export interface AssetCleanup {
  removed: number
  bytes: number
}
