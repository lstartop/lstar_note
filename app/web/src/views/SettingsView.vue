<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, BookOpen, Database, FolderOpen, Info, Keyboard, Monitor, MoonStar, RefreshCw, ShieldCheck, Sun, Trash2 } from 'lucide-vue-next'
import { Dialog } from 'quasar'
import { isAndroid, prettyPath } from '@/utils/platform'
import { api } from '@/api/client'
import BrandMark from '@/components/BrandMark.vue'
import MenuSelect from '@/components/MenuSelect.vue'
import SyntaxDialog from '@/components/SyntaxDialog.vue'
import { codeThemeOptions } from '@/editor'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useDocStore } from '@/stores/doc'
import { useGitStore } from '@/stores/git'
import { useTreeStore } from '@/stores/tree'
import { useWorkspaceStore } from '@/stores/workspace'

const router = useRouter()
const ui = useUiStore()
const workspace = useWorkspaceStore()
const doc = useDocStore()
const git = useGitStore()
const tree = useTreeStore()

const clearing = ref(false)
const cleaning = ref(false)
const syntaxOpen = ref(false)
const fontDraft = ref(ui.fontFamily)
const branchDraft = ref(ui.defaultBranch)

/** The folder the notes are actually in; empty before a workspace exists. */
const folderLocation = computed(() => prettyPath(workspace.current?.localPath || ''))

/** Opens the current workspace folder in the system file manager. */
async function openFolder() {
  const wsId = workspace.currentId
  if (!wsId) return
  try {
    await api.window.reveal(wsId, '')
  } catch (err) {
    toastError(err)
  }
}

/** Only the shortcuts the app actually binds. */
const shortcuts = [
  { keys: ['Ctrl', 'S'], desc: '保存当前文章' },
  { keys: ['Ctrl', 'P'], desc: '命令面板' },
  { keys: ['Ctrl', 'Shift', 'F'], desc: '全文搜索' },
  { keys: ['Ctrl', 'B'], desc: '加粗' },
  { keys: ['Ctrl', 'I'], desc: '斜体' },
  { keys: ['Ctrl', 'Z'], desc: '撤销' },
  { keys: ['Ctrl', 'Shift', 'Z'], desc: '重做' },
  { keys: ['Tab'], desc: '缩进' },
  { keys: ['Esc'], desc: '关闭弹窗 / 退出全屏' }
]

const backTarget = computed(() => (workspace.currentId ? `/ws/${workspace.currentId}` : '/onboarding'))

/** Project repositories, shown in the About card. */
const repos = [
  { name: 'Gitee', url: 'https://gitee.com/lstartop/lstar_note', provider: 'gitee' },
  { name: 'GitHub', url: 'https://github.com/lstartop/lstar_note', provider: 'github' }
]
const openRepo = (url: string) => {
  api.system.openURL(url).catch(() => {
    window.open(url, '_blank')
  })
}

const previewThemeOptions = [
  { value: 'github', label: 'GitHub' },
  { value: 'default', label: 'Default' },
  { value: 'vuepress', label: 'VuePress' },
  { value: 'mk-cute', label: 'MK Cute' },
  { value: 'smart-blue', label: 'Smart Blue' },
  { value: 'cyanosis', label: 'Cyanosis' }
]

function goBack() {
  void router.push(backTarget.value)
}

async function clearCache() {
  clearing.value = true
  try {
    await api.settings.clearCache()
    toast('positive', '索引缓存已重建')
  } catch (err) {
    toastError(err)
  } finally {
    clearing.value = false
  }
}

/** One yes/no dialog; the cleanup cannot be undone, so it always asks. */
function confirmClean(): Promise<boolean> {
  return new Promise((resolve) => {
    Dialog.create({
      title: '清除未引用图片',
      message:
        '将删除 assets 目录里没有任何文章引用的图片，删除后无法恢复；推送后其他设备也会同步删除。',
      ok: '清除',
      cancel: '取消',
      persistent: true
    })
      .onOk(() => resolve(true))
      .onCancel(() => resolve(false))
      .onDismiss(() => resolve(false))
  })
}

/** Removes the pictures under assets/ that no note mentions. */
async function cleanUnusedAssets() {
  const wsId = workspace.currentId
  if (!wsId) return
  if (!(await confirmClean())) return
  cleaning.value = true
  try {
    // A note still open in the editor may hold the only reference to a picture
    // that has not reached the disk yet; write it before scanning.
    await doc.flush()
    const res = await api.asset.cleanUnused(wsId)
    if (res.removed === 0) {
      toast('info', '没有未引用的图片')
    } else {
      toast('positive', `已清除 ${res.removed} 张未引用图片（${sizeText(res.bytes)}）`)
    }
    await tree.refresh(wsId)
    void git.refreshQuiet(wsId)
  } catch (err) {
    toastError(err)
  } finally {
    cleaning.value = false
  }
}

function sizeText(bytes: number): string {
  if (!bytes) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function updateFont() {
  void ui.saveSettings({ fontFamily: fontDraft.value || 'JetBrains Mono, Consolas, monospace' })
}

function updateBranch() {
  void ui.saveSettings({ defaultBranch: branchDraft.value || 'main' })
}
</script>

<template>
  <div class="settings">
    <header class="settings-top">
      <button class="icon-btn" aria-label="返回" @click="goBack"><ArrowLeft :size="18" /></button>
      <span class="settings-title">设置</span>
      <div class="topbar-spacer" />
      <span class="muted" style="font-size: 12px">v{{ ui.version }}</span>
    </header>

    <div class="settings-body">
      <section class="settings-card">
        <div class="card-head"><Monitor :size="16" /> 外观</div>

        <div class="setting-row">
          <div>
            <div class="setting-name">主题</div>

          </div>
          <div class="theme-options">
            <button class="theme-chip" :class="{ active: ui.theme === 'system' }" @click="ui.setTheme('system')">
              <Monitor :size="14" /> 跟随系统
            </button>
            <button class="theme-chip" :class="{ active: ui.theme === 'light' }" @click="ui.setTheme('light')">
              <Sun :size="14" /> 浅色
            </button>
            <button class="theme-chip" :class="{ active: ui.theme === 'dark' }" @click="ui.setTheme('dark')">
              <MoonStar :size="14" /> 深色
            </button>
          </div>
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">编辑区字号</div>
            <div class="setting-desc">{{ ui.fontSize }}px（12 – 20）</div>
          </div>
          <q-slider
            :model-value="ui.fontSize"
            :min="12"
            :max="20"
            :step="1"
            style="width: 200px"
            color="primary"
            @update:model-value="(v: number | null) => ui.saveSettings({ fontSize: v || 15 })"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">编辑区字体</div>
            <div class="setting-desc">等宽字体更适合 Markdown 排版。</div>
          </div>
          <q-input
            v-model="fontDraft"
            outlined
            dense
            style="width: 300px"
            :title="fontDraft"
            @blur="updateFont"
            @keyup.enter="updateFont"
          />
        </div>
        <div class="setting-row">
          <div>
            <div class="setting-name">预览主题</div>
            <div class="setting-desc">只影响右侧预览区的排版与配色。</div>
          </div>
          <MenuSelect
            :model-value="ui.previewTheme"
            :options="previewThemeOptions"
            width="180px"
            @update:model-value="ui.setPreviewTheme"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">代码主题</div>
            <div class="setting-desc">代码块高亮的配色，随浅色 / 深色模式自动切换。</div>
          </div>
          <MenuSelect
            :model-value="ui.codeTheme"
            :options="codeThemeOptions"
            width="180px"
            @update:model-value="ui.setCodeTheme"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">展示 assets 目录</div>
            <div class="setting-desc">上传的图片统一存放在 assets 目录，隐藏后文件列表更清爽。</div>
          </div>
          <q-toggle
            :model-value="ui.showAssetsDir"
            color="primary"
            @update:model-value="(v: boolean | null) => ui.setShowAssetsDir(!!v)"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">显示行号</div>
            <div class="setting-desc">在编辑区左侧显示行号，默认关闭，版面更干净。</div>
          </div>
          <q-toggle
            :model-value="ui.showLineNumbers"
            color="primary"
            @update:model-value="(v: boolean | null) => ui.setShowLineNumbers(!!v)"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">清除未引用图片</div>
            <div class="setting-desc">
              删除 assets 目录里没有任何文章引用的图片，删除后不可恢复；推送后其他设备也会同步删除。
            </div>
          </div>
          <q-btn
            outline
            no-caps
            color="primary"
            :loading="cleaning"
            :disable="!workspace.currentId"
            @click="cleanUnusedAssets"
          >
            清除
            <Trash2 :size="14" style="margin-left: 6px" />
          </q-btn>
        </div>
      </section>

      <section class="settings-card">
        <div class="card-head"><FolderOpen :size="16" /> 笔记位置</div>

        <!-- Android: one fixed folder that the app owns, so there is nothing
             to authorize and nothing to pick; the row only names the path.
             Desktop keeps the workspace path plus the reveal action. -->
        <div class="setting-row">
          <div style="min-width: 0">
            <div class="setting-name">当前工作区</div>
            <div class="setting-desc truncate" :title="folderLocation">
              {{ folderLocation || '尚未创建工作区' }}
            </div>
          </div>
          <div v-if="!isAndroid && workspace.current" class="row-gap-8" style="flex: none">
            <q-btn flat dense no-caps size="sm" label="打开目录" @click="openFolder" />
          </div>
        </div>
      </section>

      <section class="settings-card">
        <div class="card-head"><Database :size="16" /> 编辑与同步</div>

        <div class="setting-row">
          <div>
            <div class="setting-name">自动保存间隔</div>
            <div class="setting-desc">{{ ui.autoSaveMs }} ms（500 – 3000），停止输入后触发。</div>
          </div>
          <q-slider
            :model-value="ui.autoSaveMs"
            :min="500"
            :max="3000"
            :step="100"
            style="width: 200px"
            color="primary"
            @update:model-value="(v: number | null) => ui.saveSettings({ autoSaveMs: v || 1500 })"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">默认分支</div>
            <div class="setting-desc">新工作区初始化的分支名，也是绑定远端时的默认跟踪分支。</div>
          </div>
          <q-input
            v-model="branchDraft"
            outlined
            dense
            style="width: 200px"
            @blur="updateBranch"
            @keyup.enter="updateBranch"
          />
        </div>

        <div class="setting-row">
          <div>
            <div class="setting-name">重建索引缓存</div>
            <div class="setting-desc">重新扫描本地文件，不会修改文章内容。</div>
          </div>
          <q-btn outline no-caps color="primary" :loading="clearing" @click="clearCache">
            重建索引
            <RefreshCw :size="14" style="margin-left: 6px" />
          </q-btn>
        </div>
      </section>

      <section class="settings-card">
        <div class="card-head"><ShieldCheck :size="16" /> 安全</div>
        <div class="setting-row">
          <div>
            <div class="setting-name">Token 存储</div>
            <div class="setting-desc">
              {{ ui.secureStorage ? '已使用系统钥匙串（DPAPI）加密保存。' : '当前系统无钥匙串，使用机器绑定密钥加密。' }}
            </div>
          </div>
          <span class="status-pill" :class="ui.secureStorage ? 'ok' : 'warn'">
            {{ ui.secureStorage ? '安全' : '降级' }}
          </span>
        </div>
        <div class="setting-row">
          <div>
            <div class="setting-name">配置目录</div>
            <div class="setting-desc truncate">{{ ui.configDir || '—' }}</div>
          </div>
        </div>
      </section>

      <section class="settings-card">
        <div class="card-head"><BookOpen :size="16" /> 帮助</div>
        <div class="setting-row">
          <div>
            <div class="setting-name">Markdown 语法手册</div>
            <div class="setting-desc">内置离线文档：标题、样式、列表、表格、代码块、公式与图表。</div>
          </div>
          <q-btn outline no-caps color="primary" @click="syntaxOpen = true">
            查看
            <BookOpen :size="14" style="margin-left: 6px" />
          </q-btn>
        </div>
        <div class="shortcut-block">
          <div class="shortcut-caption"><Keyboard :size="13" /> 快捷键</div>
          <div class="shortcut-list">
            <div v-for="item in shortcuts" :key="item.desc" class="shortcut-item">
              <span class="shortcut-keys">
                <template v-for="(key, index) in item.keys" :key="`${item.desc}-${key}`">
                  <kbd>{{ key }}</kbd>
                  <span v-if="index < item.keys.length - 1" class="shortcut-plus">+</span>
                </template>
              </span>
              <span class="shortcut-desc">{{ item.desc }}</span>
            </div>
          </div>
        </div>
      </section>

      <section class="settings-card">
        <div class="card-head"><Info :size="16" /> 关于</div>
        <div class="about-grid">
          <div><span class="muted">版本</span><strong>v{{ ui.version }}</strong></div>
          <div><span class="muted">编辑器</span><strong>md-editor-v3 7.1.1</strong></div>
        </div>
        <div class="repo-links">
          <button
            v-for="repo in repos"
            :key="repo.url"
            class="repo-link"
            type="button"
            :title="repo.url"
            @click="openRepo(repo.url)"
          >
            <span class="repo-link__icon"><BrandMark :provider="repo.provider" :size="15" /></span>
            <span>{{ repo.name }}</span>
            <span class="repo-link__url">{{ repo.url.replace('https://', '') }}</span>
          </button>
        </div>
      </section>
    </div>

    <SyntaxDialog v-model:open="syntaxOpen" />
  </div>
</template>

<style scoped>
.settings {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
  overflow: hidden;
}
.settings-top {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 52px;
  padding: 0 16px;
  border-bottom: 1px solid var(--border);
  background: var(--surface);
  flex-shrink: 0;
}
.settings-title {
  font-size: 14px;
  font-weight: 650;
}
.settings-body {
  flex: 1;
  overflow: auto;
  padding: 22px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  max-width: 900px;
  width: 100%;
  margin: 0 auto;
}
.settings-card {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  padding: 6px 18px 14px;
  box-shadow: var(--shadow-card);
}
.card-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 0 10px;
  font-size: 12px;
  font-weight: 650;
  letter-spacing: 0.5px;
  text-transform: uppercase;
  color: var(--muted);
  border-bottom: 1px solid var(--border);
}
.setting-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
  padding: 14px 0;
  border-bottom: 1px solid var(--border);
}
.setting-row:last-child {
  border-bottom: none;
}
.setting-name {
  font-size: 13.5px;
  font-weight: 600;
  margin-bottom: 3px;
}
.folder-badge {
  display: inline-block;
  margin-left: 8px;
  padding: 1px 7px;
  border-radius: 999px;
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0;
  vertical-align: 1px;
  border: 1px solid transparent;
}
.folder-badge.ok {
  color: var(--muted);
  border-color: var(--border);
}
.folder-badge.warn {
  color: #b26a00;
  border-color: #b26a0040;
  background: #b26a0014;
}
.folder-badge.muted {
  color: var(--muted);
}
.body--dark .folder-badge.warn {
  color: #e0a95a;
  border-color: #e0a95a40;
  background: #e0a95a1a;
}
.setting-desc {
  font-size: 12px;
  color: var(--muted);
  line-height: 1.6;
}
.theme-options {
  display: flex;
  gap: 6px;
}
.theme-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 11px;
  border-radius: 8px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  font-size: 12.5px;
  cursor: pointer;
}
.theme-chip.active {
  border-color: var(--primary);
  background: var(--primary-soft);
  color: var(--primary);
}
.status-pill {
  padding: 4px 10px;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
}
.status-pill.ok {
  background: rgba(47, 158, 104, 0.12);
  color: var(--positive);
}
.status-pill.warn {
  background: rgba(217, 130, 43, 0.14);
  color: var(--warning);
}
.about-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 12px;
  padding: 14px 0;
}
.about-grid > div {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 12.5px;
}
/* Clickable project repository links in the About card. */
.repo-links {
  display: flex;
  flex-direction: column;
  gap: 8px;
  margin-top: 4px;
  padding-top: 12px;
  border-top: 1px dashed var(--border);
}
.repo-link {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: transparent;
  color: var(--text);
  font-size: 12.5px;
  font-family: inherit;
  cursor: pointer;
  text-align: left;
  transition: background 0.15s ease, border-color 0.15s ease;
}
.repo-link:hover {
  background: var(--surface-2);
  border-color: var(--primary);
}
.repo-link__icon {
  display: grid;
  place-items: center;
  width: 22px;
  height: 22px;
  border-radius: 50%;
  background: var(--surface-2);
  flex-shrink: 0;
}
.repo-link__url {
  margin-left: auto;
  color: var(--muted);
  font-size: 11.5px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.shortcut-block {
  padding: 14px 0 4px;
}
.shortcut-caption {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 600;
  color: var(--muted);
  margin-bottom: 10px;
}
.shortcut-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 8px 18px;
}
.shortcut-item {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 12px;
  color: var(--muted);
  min-height: 22px;
}
.shortcut-keys {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  flex-shrink: 0;
  /* Fixed width keeps every description on the same column even when a
     shortcut has three keys. */
  width: 132px;
}
.shortcut-plus {
  color: var(--muted);
  font-size: 10px;
}
.shortcut-desc {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
kbd {
  display: inline-block;
  padding: 1px 6px;
  border: 1px solid var(--border);
  border-bottom-width: 2px;
  border-radius: 5px;
  background: var(--surface-2);
  font-family: var(--mono-font);
  font-size: 11px;
  color: var(--text);
}
/* Phones: one gutter for every edge and every layer. The header, the cards and
   the content inside them used to sit on 16 / 14 / 18px insets, which read as
   lopsided and ate a third of the screen width. */
@media (max-width: 767px) {
  .settings-top {
    padding: 0 12px;
  }
  .settings-body {
    padding: 12px;
    gap: 10px;
  }
  .settings-card {
    padding: 4px 12px;
  }
  .card-head {
    padding: 10px 0 8px;
  }
  .setting-row {
    flex-direction: column;
    align-items: flex-start;
    gap: 10px;
    padding: 12px 0;
  }
}
</style>
