import { createRouter, createWebHashHistory } from 'vue-router'
import { useWorkspaceStore } from '@/stores/workspace'
import Onboarding from '@/views/Onboarding.vue'
import WorkspaceView from '@/views/WorkspaceView.vue'
import SettingsView from '@/views/SettingsView.vue'

const router = createRouter({
  // Hash mode keeps the router working inside the WebView / file based shells.
  history: createWebHashHistory(),
  routes: [
    {
      path: '/',
      redirect: () => {
        const ws = useWorkspaceStore()
        return ws.currentId ? `/ws/${ws.currentId}` : '/onboarding'
      }
    },
    { path: '/onboarding', name: 'onboarding', component: Onboarding },
    { path: '/ws/:id', name: 'workspace', component: WorkspaceView, props: true },
    { path: '/settings', name: 'settings', component: SettingsView },
    { path: '/:pathMatch(.*)*', redirect: '/' }
  ]
})

export default router
