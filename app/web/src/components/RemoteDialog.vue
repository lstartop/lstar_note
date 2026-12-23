<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { CloudOff, GitBranch, Link2, RefreshCw, X } from 'lucide-vue-next'
import { api, ApiError } from '@/api/client'
import type { GitBinding, Repo } from '@/api/types'
import { useAuthStore } from '@/stores/auth'
import { toast, toastError, useUiStore } from '@/stores/ui'
import { offerFolderRepair } from '@/utils/folderRepair'

const props = defineProps<{
  open: boolean
  wsId: string
  binding: GitBinding | null
}>()

const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  (e: 'bound'): void
  (e: 'unbound'): void
}>()

const auth = useAuthStore()
const ui = useUiStore()

const tab = ref<'bind' | 'create'>('bind')
const url = ref('')
const branch = ref('')
const provider = ref('github')
const login = ref('')
const busy = ref(false)
const error = ref('')

const repoName = ref('')
const isPrivate = ref(true)
const autoInit = ref(true)

// Quasar ships no icon font in this app (all icons are lucide), so the select
// arrow would render as the literal text "arrow_drop". A lucide-style chevron
// as an inline SVG data URL keeps the component native without new deps.
const chevronSvg =
  '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#8a8f98" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>'
const DROPDOWN_ICON = 'img:data:image/svg+xml;charset=utf-8,' + encodeURIComponent(chevronSvg)

const accounts = computed(() => auth.accounts.filter((a) => a.provider === provider.value))

// Only one account exists at a time, so only its platform can actually bind a
// repo. Offering the other one would just produce an empty "未登录" state.
const providerOptions = computed(() => {
  const all = [
    { label: 'GitHub', value: 'github' },
    { label: 'Gitee', value: 'gitee' }
  ]
  if (!auth.accounts.length) return all
  const loggedIn = all.filter((opt) => auth.accounts.some((a) => a.provider === opt.value))
  return loggedIn.length ? loggedIn : all
})
const repoOptions = computed(() =>
  auth.repos.map((r: Repo) => ({ label: r.fullName, value: r.cloneUrl, branch: r.defaultBranch }))
)
const nameValid = computed(() => /^[a-zA-Z0-9._-]{1,100}$/.test(repoName.value))

watch(
  () => props.open,
  (open) => {
    if (!open) return
    // Rebinding starts from the current remote: without this the field was
    // empty and pressing "重新绑定" failed with "请填写仓库地址".
    url.value = props.binding?.remoteUrl || ''
    error.value = ''
    tab.value = 'bind'
    differing.value = []
    branch.value = props.binding?.branch || ui.defaultBranch
    provider.value = props.binding?.provider || auth.accounts[0]?.provider || 'github'
    login.value = auth.accounts.find((a) => a.provider === provider.value)?.login || ''
    auth.resetRepos()
  }
)

watch(provider, () => {
  const first = auth.accounts.find((a) => a.provider === provider.value)
  login.value = first?.login || ''
  auth.resetRepos()
})

async function loadRepos() {
  if (!login.value) {
    toast('info', '请先登录账号')
    return
  }
  await auth.loadRepos(provider.value, login.value, 1)
}

/* Same spin acknowledgement as the tree refresh button. */
const refreshing = ref(false)
function onRefreshRepos() {
  void loadRepos()
  refreshing.value = false
  requestAnimationFrame(() => {
    refreshing.value = true
    window.setTimeout(() => (refreshing.value = false), 700)
  })
}

/** Picking a repo fills the URL and its default branch. */
function pickRepo(value: string) {
  const repo = auth.repos.find((r) => r.cloneUrl === value)
  url.value = value
  if (repo) branch.value = repo.defaultBranch || ui.defaultBranch
}

/**
 * Files that exist on both sides with different content. The backend stops
 * before writing anything and reports them, so this dialog can ask which side
 * wins instead of silently overwriting the notes written before binding.
 */
const differing = ref<string[]>([])
const choosing = computed(() => differing.value.length > 0)
const differingPreview = computed(() => {
  const shown = differing.value.slice(0, 3).join('、')
  const rest = differing.value.length - 3
  return rest > 0 ? `${shown} 等 ${differing.value.length} 篇` : shown
})

async function runBind(mode: '' | 'remote' | 'commit'): Promise<'done' | 'choice'> {
  const res = await api.remote.bind(
    props.wsId,
    url.value.trim(),
    provider.value,
    login.value,
    branch.value,
    mode
  )
  if (mode === '' && res?.needsChoice) {
    differing.value = res.differing || []
    return 'choice'
  }
  differing.value = []
  return 'done'
}

async function bind(allowRepair = true) {
  if (!url.value.trim()) {
    error.value = '请填写仓库地址'
    return
  }
  busy.value = true
  error.value = ''
  try {
    const outcome = await runBind('')
    if (outcome === 'choice') {
      // The remote is attached already, only the files wait for the answer.
      emit('bound')
      return
    }
    toast('positive', '远端绑定成功')
    emit('bound')
    emit('update:open', false)
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : '绑定失败'
    // The folder can hold notes this build is not allowed to overwrite, which
    // no retry fixes; offer the one repair that works before giving up.
    if (allowRepair && (await offerFolderRepair(err, props.wsId))) {
      return bind(false)
    }
    toastError(err)
  } finally {
    busy.value = false
  }
}

/** First sync after binding: take the cloud copy, or commit local notes first. */
async function applyChoice(mode: 'remote' | 'commit', allowRepair = true) {
  busy.value = true
  error.value = ''
  try {
    await runBind(mode)
    toast('positive', mode === 'remote' ? '已使用云端版本' : '已提交并同步')
    emit('bound')
    emit('update:open', false)
  } catch (err) {
    if (allowRepair && (await offerFolderRepair(err, props.wsId))) {
      return applyChoice(mode, false)
    }
    error.value = err instanceof ApiError ? err.message : '同步失败'
    toastError(err)
  } finally {
    busy.value = false
  }
}

async function createAndBind() {
  if (!nameValid.value) {
    error.value = '仓库名只能包含字母、数字、点、下划线和短横线'
    return
  }
  if (!login.value) {
    error.value = '请先登录账号'
    return
  }
  busy.value = true
  error.value = ''
  try {
    const created = await auth.createRepo(provider.value, login.value, repoName.value, isPrivate.value, autoInit.value)
    if (!created) return
    url.value = created.remoteUrl
    branch.value = created.branch || 'main'
    const outcome = await runBind('')
    toast('positive', '仓库已创建并绑定')
    emit('bound')
    if (outcome === 'choice') return
    emit('update:open', false)
  } catch (err) {
    error.value = err instanceof ApiError ? err.message : '创建失败'
    toastError(err)
  } finally {
    busy.value = false
  }
}

async function unbind() {
  busy.value = true
  try {
    await api.remote.unbind(props.wsId)
    toast('info', '已解除远端绑定，本地文件保留')
    emit('unbound')
    emit('update:open', false)
  } catch (err) {
    toastError(err)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card" style="width: 540px; max-width: 94vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section>
        <div class="dialog-title">{{ choosing ? '本地与云端同名' : '远端仓库' }}</div>
      </q-card-section>

      <q-card-section v-if="choosing" class="q-pt-none">
        <p class="choice-lead">
          云端有 {{ differing.length }} 篇笔记与你本地同名，但内容不同。先定这一次的取舍：
        </p>
        <div class="choice-list">{{ differingPreview }}</div>
        <p class="choice-hint">
          两种方式都不会删除云端没有的本地笔记；区别只在这 {{ differing.length }} 篇同名文件。
        </p>
      </q-card-section>

      <q-card-section v-else class="q-pt-none">
        <q-tabs v-model="tab" dense no-caps align="left" class="q-mb-md" active-color="primary" indicator-color="primary">
          <q-tab name="bind" label="绑定已有仓库" />
          <q-tab name="create" label="创建新仓库" />
        </q-tabs>

        <div class="field-row q-mb-sm">
          <div class="field">
            <span class="field-label">代码平台</span>
            <div class="provider-toggle">
              <q-btn-toggle
                v-model="provider"
                no-caps
                dense
                unelevated
                toggle-color="primary"
                :options="providerOptions"
              />
            </div>
          </div>
          <div class="field field--grow">
            <span class="field-label">账号</span>
            <q-select
              v-model="login"
              outlined
              dense
              :options="accounts"
              option-value="login"
              option-label="login"
              emit-value
              map-options
              placeholder="未登录"
              hide-bottom-space
              :dropdown-icon="DROPDOWN_ICON"
              menu-anchor="bottom left"
              menu-self="top left"
              :disable="!accounts.length"
            />
          </div>
        </div>

        <template v-if="tab === 'bind'">
          <div class="field-row q-mb-sm">
            <div class="field field--grow">
              <span class="field-label">从列表选择仓库</span>
              <q-select
                v-model="url"
                outlined
                dense
                :options="repoOptions"
                option-value="value"
                option-label="label"
                emit-value
                map-options
                placeholder="先刷新仓库列表"
                hide-bottom-space
                :dropdown-icon="DROPDOWN_ICON"
                menu-anchor="bottom left"
                menu-self="top left"
                popup-content-style="max-height: 260px"
                :disable="!repoOptions.length"
                @update:model-value="pickRepo"
              />
            </div>
            <q-btn
              flat
              round
              dense
              class="refresh-btn"
              :class="{ 'is-spinning': refreshing }"
              aria-label="刷新仓库列表"
              @click="onRefreshRepos"
            >
              <RefreshCw :size="15" />
              <q-tooltip>刷新仓库列表</q-tooltip>
            </q-btn>
          </div>
          <div class="field">
            <span class="field-label">仓库地址</span>
            <q-input
              v-model="url"
              outlined
              dense
              placeholder="https://gitee.com/owner/repo.git"
              :error="Boolean(error)"
              :error-message="error"
              no-error-icon
              hide-bottom-space
            />
          </div>
          <div class="field q-mt-sm">
            <span class="field-label">跟踪分支</span>
            <q-input v-model="branch" outlined dense hide-bottom-space />
          </div>
          <div class="empty-text" style="font-size: 11.5px; margin-top: 8px">
            v1 仅支持 https 地址，不支持 SSH。
          </div>
        </template>

        <template v-else>
          <div class="field">
            <span class="field-label">仓库名</span>
            <q-input
              v-model="repoName"
              outlined
              dense
              :error="repoName.length > 0 && !nameValid"
              :error-message="'只能包含字母、数字、点、下划线和短横线'"
              no-error-icon
              hide-bottom-space
            />
          </div>
          <div class="row-gap-8 q-mt-md" style="gap: 18px">
            <q-toggle v-model="isPrivate" label="私有仓库" dense />
            <q-toggle v-model="autoInit" label="初始化 README" dense />
          </div>
          <div v-if="error" class="text-negative q-mt-sm" style="font-size: 12px">{{ error }}</div>
        </template>
      </q-card-section>

      <div v-if="binding && !choosing" class="binding-row" style="border-radius: 10px">
        <div class="row-gap-8">
          <Link2 :size="15" />
          <span class="truncate" style="font-size: 13px">{{ binding.remoteUrl }}</span>
        </div>
        <div class="row-gap-8 muted" style="font-size: 12px">
          <GitBranch :size="13" /> {{ binding.branch }}
          <span style="margin: 0 6px">·</span>
          {{ binding.owner }}/{{ binding.repo }}
        </div>
      </div>

      <q-card-actions class="dialog-actions">
        <template v-if="choosing">
          <q-btn flat no-caps color="primary" :disable="busy" @click="applyChoice('remote')">
            云端覆盖本地
          </q-btn>
          <span class="topbar-spacer" />
          <q-btn unelevated color="primary" no-caps :loading="busy" @click="applyChoice('commit')">
            提交后同步
          </q-btn>
        </template>
        <template v-else>
          <q-btn v-if="binding" flat no-caps color="negative" @click="unbind">
            <template #default><CloudOff :size="14" style="margin-right: 6px" />解除绑定</template>
          </q-btn>
          <span class="topbar-spacer" />
          <q-btn
            v-if="tab === 'bind'"
            unelevated
            color="primary"
            no-caps
            :loading="busy"
            :label="binding ? '重新绑定' : '绑定并拉取'"
            @click="bind()"
          />
          <q-btn
            v-else
            unelevated
            color="primary"
            no-caps
            :loading="busy"
            :disable="!nameValid"
            label="创建并绑定"
            @click="createAndBind"
          />
        </template>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<style scoped>
.choice-lead {
  margin: 0 0 10px;
  font-size: 13.5px;
  line-height: 1.7;
  color: var(--text);
}
.choice-list {
  padding: 9px 11px;
  border-radius: 8px;
  background: var(--surface-2);
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.6;
  word-break: break-all;
}
.choice-hint {
  margin: 10px 0 0;
  font-size: 12px;
  line-height: 1.65;
  color: var(--muted);
}
.field-row {
  display: flex;
  align-items: flex-end;
  gap: 10px;
}
.field--grow {
  flex: 1;
  min-width: 0;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}
/* The original flat toggle with one clean border around the group; no padding
   so the buttons sit flush against the border. Height matches the dense
   q-select (40px) so the platform and account fields line up horizontally. */
.provider-toggle {
  display: inline-flex;
  align-items: stretch;
  height: 40px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--surface);
  overflow: hidden;
}
.provider-toggle :deep(.q-btn) {
  flex: 1;
  min-width: 84px;
}
.refresh-btn {
  color: var(--muted);
  margin-bottom: 2px;
}
.refresh-btn:hover {
  color: var(--text);
}
.is-spinning svg {
  animation: repo-refresh-spin 0.7s ease;
}
@keyframes repo-refresh-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

/* Bound-remote summary pinned to the bottom of the card so it never squeezes
   the form fields above. */
.binding-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
  /* Align with the 16px horizontal padding of the card sections above. */
  margin: 0 16px 12px;
  padding: 10px 12px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-2);
}
</style>
