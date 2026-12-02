<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeft, BookOpen, Database, FolderOpen, Info, Keyboard, Monitor, MoonStar, RefreshCw, ShieldCheck, Sun } from 'lucide-vue-next'
import { Browser } from '@wailsio/runtime'
import { isAndroid } from '@/utils/platform'
import { canUseSharedStorage, requestSharedAccess } from '@/utils/androidHost'
import { askSharedAccess } from '@/stores/notesFolder'
import { api } from '@/api/client'
import BrandMark from '@/components/BrandMark.vue'
import MenuSelect from '@/components/MenuSelect.vue'
import SyntaxDialog from '@/components/SyntaxDialog.vue'
import { codeThemeOptions } from '@/editor'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { useWorkspaceStore } from '@/stores/workspace'

const router = useRouter()
const ui = useUiStore()
const workspace = useWorkspaceStore()

const clearing = ref(false)
const syntaxOpen = ref(false)
const fontDraft = ref(ui.fontFamily)
const branchDraft = ref(ui.defaultBranch)
/** Android: whether shared storage is writable (drives the folder badge). */
const sharedReady = ref(true)

onMounted(async () => {
  if (!isAndroid) return
  sharedReady.value = canUseSharedStorage()
})

/**
 * Android keeps one fixed notes folder, so the path is a constant there; the
 * badge only reports whether it can actually be written right now.
 */
const folderLocation = computed(() => {
  if (!isAndroid) return workspace.current?.localPath || ''
  return 'Documents/lstarnote'
})
const folderState = computed(() => {
  if (!isAndroid) return null
  return sharedReady.value
    ? { label: '可读写', tone: 'ok' as const }
    : { label: '需要存储权限', tone: 'warn' as const }
})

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

/**
 * Asks for "all files access" and refreshes everything that depends on it.
 * Resolves true when shared storage became writable.
 */
async function grantAccess(): Promise<boolean> {
  const wants = await askSharedAccess()
  if (!wants) return false
  const granted = await requestSharedAccess()
  sharedReady.value = canUseSharedStorage()
  if (!granted || !sharedReady.value) {
    toast('warning', '还没拿到权限，笔记仍保存在应用自己的目录里')
    return false
  }
  return true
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
const openRepo = (url: string) => (isAndroid ? api.system.openURL(url) : Browser.OpenURL(url))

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
      </section>

      <section class="settings-card">
        <div class="card-head"><FolderOpen :size="16" /> 笔记位置</div>

        <!-- Android: one fixed folder, no picker and no "open folder" button.
             The badge only reports whether it is writable yet; desktop keeps
             the workspace path plus the reveal action, exactly as before. -->
        <div class="setting-row">
          <div style="min-width: 0">
            <div class="setting-name">
              当前工作区
              <span v-if="folderState" class="folder-badge" :class="folderState.tone">
                {{ folderState.label }}
              </span>
            </div>
            <div class="setting-desc truncate" :title="folderLocation">
              {{ folderLocation || '尚未创建工作区' }}
            </div>
          </div>
          <div v-if="!isAndroid && workspace.current" class="row-gap-8" style="flex: none">
            <q-btn flat dense no-caps size="sm" label="打开目录" @click="openFolder" />
          </div>
        </div>

        <div v-if="isAndroid && !sharedReady" class="setting-row">
          <div style="min-width: 0">
            <div class="setting-name">存储权限</div>
            <div class="setting-desc">
              开启「所有文件访问」后，笔记会保存到 Documents/lstarnote，文件管理器、数据线和同步工具都能直接访问。
            </div>
          </div>
          <q-btn
            unelevated
            dense
            no-caps
            size="sm"
            color="primary"
            label="开启权限"
            @click="grantAccess()"
          />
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
