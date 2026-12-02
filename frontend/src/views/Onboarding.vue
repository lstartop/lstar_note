<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowRight, Cloud, FolderOpen, Github, History, KeyRound, PenLine, X } from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useWorkspaceStore } from '@/stores/workspace'
import { toast, toastError } from '@/stores/ui'
import AccountDialog from '@/components/AccountDialog.vue'
import appIcon from '@/assets/app-icon.png'
import { isAndroid, isDesktop, prettyPath } from '@/utils/platform'
import { api } from '@/api/client'
import { canUseSharedStorage, requestSharedAccess } from '@/utils/androidHost'
import { askSharedAccess } from '@/stores/notesFolder'

const router = useRouter()
const auth = useAuthStore()
const workspace = useWorkspaceStore()

const accountOpen = ref(false)
const cloneOpen = ref(false)
const cloneUrl = ref('')
const cloneDest = ref('')
const provider = ref<'github' | 'gitee'>('github')
const busy = ref(false)
/** Where the default notes folder lives; shown so the path is never a mystery. */
const notesRoot = ref('')
/** Android: false while Documents/lstarnote is not writable yet. */
const sharedReady = ref(true)

const accounts = computed(() => auth.accounts)
const recent = computed(() => workspace.recent.filter((w) => w.mode !== 'missing'))

onMounted(async () => {
  if (!workspace.booted) await workspace.loadAll()
  if (!auth.accounts.length) await auth.load()
  if (isAndroid) sharedReady.value = canUseSharedStorage()
  try {
    notesRoot.value = await api.workspace.defaultRoot()
    cloneDest.value = notesRoot.value
  } catch {
    cloneDest.value = ''
  }
})

/** Opens the created workspace, or reports why it could not be opened. */
async function enter(ws: Awaited<ReturnType<typeof workspace.createLocal>>) {
  if (ws) await router.push(`/ws/${ws.id}`)
}

async function openLocal() {
  // Phones have no folder picker: the store opens the fixed notes folder
  // (Documents/lstarnote) and reports a permission error when it is not
  // writable. Desktop still shows the native dialog.
  const ws = await workspace.createLocal()
  if (!ws && isAndroid) {
    // The fixed folder is the only location now, so a failed open is almost
    // always the missing "all files access" grant: offer it right here instead
    // of leaving the reader with an error toast.
    await enableShared()
  }
  await enter(ws)
}

/**
 * Android only: the default folder can only be Documents once "all files
 * access" is granted, so offer that straight from the path hint instead of
 * making the reader dig through settings first.
 */
async function enableShared() {
  if (sharedReady.value || !isAndroid) return
  if (!(await askSharedAccess())) return
  if (!(await requestSharedAccess())) {
    toast('warning', '还没拿到「所有文件访问」权限')
    return
  }
  sharedReady.value = canUseSharedStorage()
  try {
    // Refresh the resolved path: it moves to Documents/lstarnote once the
    // permission is there, and the clone dialog derives its parent from it.
    notesRoot.value = await api.workspace.defaultRoot()
  } catch {
    /* keep the previous text */
  }
  if (sharedReady.value) toast('positive', '已可保存到 Documents/lstarnote')
}

/** Desktop only: pick the parent folder the repository is cloned into. */
async function chooseCloneDest() {
  try {
    const picked = await api.workspace.pickFolder()
    if (picked) cloneDest.value = picked
  } catch (err) {
    toastError(err)
  }
}

/**
 * Phones have one fixed storage location, so the clone destination is derived
 * instead of asked for: the repository becomes a sibling of the notes folder
 * (Documents/<repo>) — nesting it inside Documents/lstarnote would put one git
 * repository inside another.
 */
async function cloneParentDir() {
  let root = notesRoot.value
  if (!root) root = await api.workspace.defaultRoot()
  const cut = root.lastIndexOf('/')
  return cut > 0 ? root.slice(0, cut) : root
}

async function doClone() {
  if (!cloneUrl.value.trim()) return
  if (isAndroid && !sharedReady.value) {
    toast('warning', '请先开启存储权限，克隆的笔记才能存到「文档」里')
    return
  }
  busy.value = true
  try {
    const dest = isAndroid ? await cloneParentDir() : cloneDest.value
    // Branch is no longer asked for: the repository's default branch is used.
    const ws = await workspace.clone(cloneUrl.value.trim(), dest, '')
    if (ws) {
      cloneOpen.value = false
      await router.push(`/ws/${ws.id}`)
    }
  } catch (err) {
    toastError(err)
  } finally {
    busy.value = false
  }
}

async function openRecent(id: string) {
  await workspace.activate(id)
  await router.push(`/ws/${id}`)
}

/** Logging out detaches the remote of every bound workspace; reload the list
 *  so the "云端" markers disappear without leaving the page. */
async function onLoggedOut() {
  await workspace.loadAll()
}
</script>

<template>
  <div class="onboarding">
    <header class="onboarding-top">
      <div class="brand">
        <img class="brand-mark" :src="appIcon" alt="Lstar Note" />
        <span>Lstar Note</span>
      </div>
      <div class="topbar-spacer" />
      <q-btn flat no-caps dense label="设置" @click="router.push('/settings')" />
    </header>

    <main class="onboarding-main">
      <div class="hero">
        <div class="hero-badge">本地轻量化 · 支持云端同步</div>
        <h1>字落成文，文有归处</h1>
        <p>
          Markdown 笔记，文件就在本地、目录清晰，离线随手可写；绑定 GitHub / Gitee，一键同步，多端如一。
        </p>
      </div>

      <!-- 手机端：一个主入口就够了，其余收进次级操作 -->
      <div v-if="isAndroid" class="mobile-start">
        <q-btn class="start-btn" unelevated color="primary" no-caps @click="openLocal">
          <PenLine :size="17" style="margin-right: 7px" />
          开始写笔记
        </q-btn>
        <div class="store-hint" :class="{ actionable: !sharedReady }" @click="enableShared">
          <FolderOpen :size="13" />
          <span class="truncate">笔记保存在 {{ notesRoot ? prettyPath(notesRoot) : 'Documents/lstarnote' }}</span>
          <span v-if="!sharedReady" class="hint-link">需开启存储权限</span>
        </div>
        <!-- Same visual weight as the desktop choice card: a full-width row
             with icon, title and a one-line explanation. -->
        <button class="clone-btn" type="button" @click="cloneOpen = true">
          <span class="clone-icon"><Cloud :size="19" /></span>
          <span class="clone-body">
            <span class="clone-title">克隆远端仓库</span>
            <span class="clone-text">从 GitHub / Gitee 克隆到 Documents</span>
          </span>
          <ArrowRight :size="17" class="clone-arrow" />
        </button>
      </div>

      <div v-else class="cards">
        <button class="choice-card" @click="openLocal">
          <div class="choice-icon"><FolderOpen :size="22" /></div>
          <div class="choice-body">
            <div class="choice-title">{{ isDesktop ? '打开本地文件夹' : '使用默认文件夹' }}</div>
            <div class="choice-text">
              {{
                isDesktop
                  ? '选择一个已有目录，立即开始写作；缺少 .git 时会自动初始化。'
                  : '笔记存放在应用专属目录，系统文件管理器可直接浏览；缺少 .git 时会自动初始化。'
              }}
            </div>
          </div>
          <ArrowRight :size="17" class="choice-arrow" />
        </button>

        <button class="choice-card" @click="cloneOpen = true">
          <div class="choice-icon"><Cloud :size="22" /></div>
          <div class="choice-body">
            <div class="choice-title">克隆远端仓库</div>
            <div class="choice-text">从 GitHub / Gitee 克隆到本地，之后双端同步同一份笔记。</div>
          </div>
          <ArrowRight :size="17" class="choice-arrow" />
        </button>
      </div>

      <section v-if="recent.length" class="recent">
        <div class="section-label"><History :size="14" /> 最近打开</div>
        <div class="recent-list">
          <button v-for="item in recent" :key="item.id" class="recent-item" @click="openRecent(item.id)">
            <span class="truncate" style="font-weight: 600">{{ item.name }}</span>
            <span class="muted truncate" style="font-size: 11.5px">{{ item.localPath }}</span>
          </button>
        </div>
      </section>

      <section class="account-strip">
        <div class="row-gap-8">
          <Github :size="16" class="muted" />
          <span style="font-size: 13px">
            {{ accounts.length ? `已登录 ${accounts.length} 个账号` : '尚未登录账号（仅本地使用可跳过）' }}
          </span>
        </div>
        <q-btn flat dense no-caps color="primary" @click="accountOpen = true">
          <template #default>
            <KeyRound :size="14" style="margin-right: 5px" />
            {{ accounts.length ? '管理账号' : '使用 Token 登录' }}
          </template>
        </q-btn>
      </section>
    </main>

    <AccountDialog v-model:open="accountOpen" @logged-out="onLoggedOut" />

    <q-dialog v-model="cloneOpen">
      <q-card class="dialog-card" style="width: 480px; max-width: 94vw">
        <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="cloneOpen = false">
          <X :size="16" />
        </button>
        <q-card-section>
          <div class="dialog-title">克隆远端仓库</div>
          <div class="empty-text q-mt-xs" style="font-size: 12px">仅支持 https 地址，例如 https://gitee.com/owner/repo.git</div>
        </q-card-section>
        <q-card-section class="q-pt-none">
          <div class="field">
            <span class="field-label">仓库地址</span>
            <q-input v-model="cloneUrl" outlined dense placeholder="https://github.com/owner/repo.git" />
          </div>
          <!-- Desktop: choose the folder instead of typing a path. Phones have
               one fixed location, so they only get the address field. -->
          <div v-if="isDesktop" class="field q-mt-sm">
            <span class="field-label">克隆到</span>
            <div class="dest-row">
              <q-input
                :model-value="cloneDest"
                outlined
                dense
                readonly
                hide-bottom-space
                class="dest-input"
                placeholder="选择一个文件夹"
              />
              <q-btn flat dense no-caps size="sm" class="dest-btn" label="选择文件夹" @click="chooseCloneDest" />
            </div>
          </div>
          <div v-if="!auth.accounts.length" class="empty-text q-mt-sm" style="font-size: 12px">
            私有仓库需要先登录账号；公开仓库可直接克隆。
          </div>
        </q-card-section>
        <q-card-actions class="dialog-actions">
          <q-btn unelevated color="primary" no-caps :loading="busy" label="开始克隆" @click="doClone" />
        </q-card-actions>
      </q-card>
    </q-dialog>
  </div>
</template>

<style scoped>
.onboarding {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: radial-gradient(1200px 500px at 50% -10%, rgba(79, 110, 247, 0.12), transparent 60%),
    var(--bg);
  overflow: auto;
}
.onboarding-top {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 14px 22px;
}
.onboarding-main {
  width: 100%;
  max-width: 860px;
  margin: 0 auto;
  padding: 18px 22px 48px;
}
.hero-badge {
  display: inline-block;
  padding: 4px 10px;
  border-radius: 999px;
  background: var(--primary-soft);
  color: var(--primary);
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.2px;
  margin-bottom: 14px;
}
.hero h1 {
  margin: 0 0 10px;
  font-size: 30px;
  letter-spacing: -0.5px;
  line-height: 1.25;
}
.hero p {
  margin: 0;
  max-width: 620px;
  color: var(--muted);
  font-size: 14px;
  line-height: 1.75;
}
.cards {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 14px;
  margin: 30px 0 8px;
}
/* Phone-first entry: one clear action, the path it writes to, then opt-ins. */
.mobile-start {
  display: flex;
  flex-direction: column;
  gap: 10px;
  margin: 22px 0 6px;
}
.start-btn {
  height: 46px;
  border-radius: 12px;
  font-size: 15px;
  font-weight: 600;
}
.store-hint {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--muted);
  padding: 0 2px;
}
.store-hint.actionable {
  cursor: pointer;
}
.hint-link {
  flex: none;
  color: var(--q-primary);
  font-weight: 600;
}
.dest-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.dest-input {
  flex: 1;
  min-width: 0;
}
.dest-btn {
  flex: none;
  height: 40px;
  padding: 0 12px;
  border: 1px solid var(--border);
  border-radius: 8px;
  color: var(--primary);
  background: var(--surface);
}
.clone-btn {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  margin-top: 2px;
  padding: 12px 14px;
  text-align: left;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-card);
  cursor: pointer;
}
.clone-btn:active {
  border-color: var(--primary);
}
.clone-icon {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  flex: none;
  border-radius: 10px;
  background: var(--primary-soft);
  color: var(--primary);
}
.clone-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  flex: 1;
}
.clone-title {
  font-size: 14px;
  font-weight: 600;
  line-height: 1.3;
}
.clone-text {
  font-size: 11.5px;
  color: var(--muted);
  line-height: 1.35;
}
.clone-arrow {
  flex: none;
  color: var(--muted);
}
.choice-card {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 20px;
  text-align: left;
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-card);
  cursor: pointer;
  transition: transform 0.16s ease, box-shadow 0.16s ease, border-color 0.16s ease;
  color: var(--text);
}
.choice-card:hover {
  transform: translateY(-2px);
  border-color: var(--primary);
  box-shadow: 0 12px 32px rgba(79, 110, 247, 0.16);
}
.choice-icon {
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  border-radius: 12px;
  background: var(--primary-soft);
  color: var(--primary);
  flex-shrink: 0;
}
.choice-body {
  flex: 1;
  min-width: 0;
}
.choice-title {
  font-size: 15px;
  font-weight: 650;
  margin-bottom: 6px;
}
.choice-text {
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.65;
}
.choice-arrow {
  color: var(--muted);
  margin-top: 4px;
}
.recent {
  margin-top: 28px;
}
.section-label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11px;
  font-weight: 650;
  letter-spacing: 0.6px;
  text-transform: uppercase;
  color: var(--muted);
  margin-bottom: 10px;
}
.recent-list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 8px;
}
.recent-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface);
  cursor: pointer;
  text-align: left;
  color: var(--text);
  font-size: 13px;
}
.recent-item:hover {
  border-color: var(--primary);
}
.account-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 32px;
  padding: 12px 14px;
  border: 1px dashed var(--border);
  border-radius: var(--radius-card);
}
@media (max-width: 767px) {
  .cards {
    grid-template-columns: 1fr;
  }
  .hero h1 {
    font-size: 24px;
  }
  .account-strip {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
