import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { api } from '@/api/client'
import type { Account, Repo } from '@/api/types'
import { toast, toastError } from './ui'

export const useAuthStore = defineStore('auth', () => {
  const accounts = ref<Account[]>([])
  const secureStore = ref(true)
  const loading = ref(false)
  const repos = ref<Repo[]>([])
  const reposLoading = ref(false)
  const page = ref(1)
  const hasMore = ref(false)

  const primary = computed<Account | null>(() => accounts.value[0] || null)
  const isLoggedIn = computed(() => accounts.value.length > 0)

  async function load() {
    try {
      const view = await api.auth.list()
      accounts.value = view.accounts || []
      secureStore.value = view.secureStore
    } catch (err) {
      toastError(err)
    }
  }

  async function login(provider: string, token: string) {
    loading.value = true
    try {
      const res = await api.auth.saveToken(provider, token)
      await load()
      toast('positive', `已登录：${res.login}`)
      return res
    } catch (err) {
      toastError(err)
      return null
    } finally {
      loading.value = false
    }
  }

  async function logout(provider: string, login: string) {
    try {
      await api.auth.logout(provider, login)
      await load()
      toast('info', '已退出账号')
    } catch (err) {
      toastError(err)
    }
  }

  async function loadRepos(provider: string, loginName: string, nextPage = 1) {
    reposLoading.value = true
    try {
      const res = await api.auth.repoList(provider, loginName, nextPage)
      const items = res.repos || []
      repos.value = nextPage === 1 ? items : [...repos.value, ...items]
      page.value = nextPage
      hasMore.value = items.length >= 100
    } catch (err) {
      toastError(err)
    } finally {
      reposLoading.value = false
    }
  }

  async function createRepo(provider: string, loginName: string, name: string, isPrivate: boolean, autoInit: boolean) {
    loading.value = true
    try {
      const res = await api.auth.createRepo(provider, loginName, name, isPrivate, autoInit)
      toast('positive', `已创建 ${res.owner}/${res.repo}`)
      return res
    } catch (err) {
      toastError(err)
      return null
    } finally {
      loading.value = false
    }
  }

  function resetRepos() {
    repos.value = []
    page.value = 1
    hasMore.value = false
  }

  return {
    accounts,
    secureStore,
    loading,
    repos,
    reposLoading,
    page,
    hasMore,
    primary,
    isLoggedIn,
    load,
    login,
    logout,
    loadRepos,
    createRepo,
    resetRepos
  }
})
