<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Browser } from '@wailsio/runtime'
import { isAndroid } from '@/utils/platform'
import { accountAvatar } from '@/utils/avatar'
import { api } from '@/api/client'
import { Eye, EyeOff, LogOut, ShieldAlert, X } from 'lucide-vue-next'
import BrandMark from '@/components/BrandMark.vue'
import { useAuthStore } from '@/stores/auth'
import { toastError } from '@/stores/ui'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{
  (e: 'update:open', value: boolean): void
  /** Fired after the account and its remote bindings are gone. */
  (e: 'logged-out'): void
}>()

const auth = useAuthStore()
const provider = ref<'github' | 'gitee'>('github')
const token = ref('')
const reveal = ref(false)
const error = ref('')

watch(
  () => props.open,
  () => {
    token.value = ''
    error.value = ''
  }
)

const providerLabel = computed(() => (provider.value === 'github' ? 'GitHub' : 'Gitee'))
const scopeHint = computed(() =>
  provider.value === 'github' ? '需要勾选 repo 权限' : '需要勾选 projects 权限'
)
const tokenPage = computed(() =>
  provider.value === 'github'
    ? 'https://github.com/settings/tokens/new?scopes=repo&description=MD-Git%20Notes'
    : 'https://gitee.com/profile/personal_access_tokens'
)

async function submit() {
  error.value = ''
  if (!token.value.trim()) {
    error.value = '请粘贴个人访问令牌'
    return
  }
  const res = await auth.login(provider.value, token.value.trim())
  if (res) {
    token.value = ''
    emit('update:open', false)
  }
}

function openTokenPage() {
  try {
    if (isAndroid) void api.system.openURL(tokenPage.value)
    else void Browser.OpenURL(tokenPage.value)
  } catch (err) {
    window.open(tokenPage.value, '_blank')
  }
}

async function logout(providerName: string, login: string) {
  await auth.logout(providerName, login)
  // There is only ever one account, so logging out always empties the dialog.
  emit('update:open', false)
  // The backend detaches every workspace bound to this account; the caller has
  // to reload the workspace and its git status so the sync buttons go away.
  emit('logged-out')
}

const loading = computed(() => auth.loading)
</script>

<template>
  <q-dialog
    :model-value="open"
    @update:model-value="(v: boolean) => emit('update:open', v)"
  >
    <q-card class="dialog-card" style="width: 480px; max-width: 94vw">
      <button class="dialog-close" type="button" aria-label="关闭" title="关闭" @click="emit('update:open', false)">
        <X :size="16" />
      </button>
      <q-card-section>
        <div class="dialog-title">账号</div>
      </q-card-section>

      <q-card-section class="q-pt-none">
        <template v-if="auth.primary">
          <div class="account-row">
            <span class="account-avatar">
              <img v-if="accountAvatar(auth.primary)" :src="accountAvatar(auth.primary)" alt="" />
              <BrandMark v-else :provider="auth.primary.provider" :size="16" mono />
            </span>
            <span class="account-meta">
              <span class="account-login">{{ auth.primary.login }}</span>
              <span class="account-host">{{ auth.primary.provider }} · {{ auth.primary.host }}</span>
            </span>
            <span class="account-state">已登录</span>
          </div>
          <p class="empty-text q-mt-sm" style="font-size: 12px">
            同一时间只保留一个账号。想换账号或平台，先退出当前登录。
          </p>
        </template>

        <template v-else>
          <div class="row-gap-8 q-mb-sm">
            <div class="provider-toggle">
              <q-btn-toggle
                v-model="provider"
                no-caps
                dense
                unelevated
                toggle-color="primary"
                :options="[
                  { label: 'GitHub', value: 'github' },
                  { label: 'Gitee', value: 'gitee' }
                ]"
              />
            </div>
            <span class="muted" style="font-size: 12px">{{ scopeHint }}</span>
          </div>

          <div class="field">
            <span class="field-label">个人访问令牌（Token）</span>
            <q-input
              v-model="token"
              outlined
              dense
              :type="reveal ? 'text' : 'password'"
              placeholder="ghp_xxx / gitee 令牌"
              :error="Boolean(error)"
              :error-message="error"
              no-error-icon
              @keyup.enter="submit"
            >
              <template #append>
                <button class="icon-btn" type="button" :aria-label="reveal ? '隐藏' : '显示'" @click="reveal = !reveal">
                  <EyeOff v-if="reveal" :size="16" />
                  <Eye v-else :size="16" />
                </button>
              </template>
            </q-input>
          </div>

          <div v-if="!auth.secureStore" class="secure-warning q-mt-md">
            <ShieldAlert :size="15" />
            <span>当前系统没有可用钥匙串，Token 以机器绑定密钥加密保存，请注意风险。</span>
          </div>
        </template>
      </q-card-section>

      <q-card-actions class="dialog-actions">
        <template v-if="auth.primary">
          <q-btn flat no-caps color="negative" @click="logout(auth.primary.provider, auth.primary.login)">
            <template #default><LogOut :size="14" style="margin-right: 6px" />退出登录</template>
          </q-btn>
        </template>
        <template v-else>
          <q-btn flat no-caps label="去生成令牌" @click="openTokenPage" />
          <q-btn
            unelevated
            color="primary"
            no-caps
            :loading="loading"
            :label="`登录 ${providerLabel}`"
            @click="submit"
          />
        </template>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<style scoped>
/* The original flat toggle with one clean border around the group; no padding
   so the buttons sit flush against the border. */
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
.secure-warning {
  display: flex;
  gap: 8px;
  align-items: flex-start;
  padding: 10px 12px;
  border-radius: 10px;
  background: rgba(217, 130, 43, 0.12);
  color: var(--warning);
  font-size: 12px;
  line-height: 1.6;
}
.account-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border: 1px solid var(--border);
  border-radius: 10px;
  background: var(--surface-2);
}
.account-avatar {
  display: grid;
  place-items: center;
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  overflow: hidden;
  background: var(--primary);
  color: #fff;
}
.account-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.account-meta {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
  line-height: 1.35;
}
.account-login {
  font-size: 13px;
  font-weight: 600;
}
.account-host {
  font-size: 11.5px;
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.account-state {
  flex: none;
  padding: 2px 8px;
  border-radius: 999px;
  background: rgba(46, 160, 67, 0.12);
  color: var(--positive);
  font-size: 11px;
  font-weight: 600;
}
</style>
