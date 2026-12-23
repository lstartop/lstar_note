import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { Dialog, Loading, LocalStorage, Quasar } from 'quasar'

import 'quasar/src/css/index.sass'
import 'md-editor-v3/lib/style.css'
// Official md-editor-v3 extensions (Mark / ExportPDF) ship their own preview
// dialog and @media print rules; load them before our overrides.
import '@vavt/v3-extension/lib/asset/style.css'
import '@/styles/app.scss'

import App from '@/App.vue'
import router from '@/router'
import { setupMarkdown } from '@/markdown'
import { setupEditor } from '@/editor'

setupMarkdown()
setupEditor()

const app = createApp(App)

app.use(createPinia())
app.use(router)
app.use(Quasar, {
  plugins: {
    Dialog,
    Loading,
    LocalStorage
  },
  // Deliberately no icon set: every icon comes from lucide-vue-next.
  iconSet: undefined
})

app.mount('#app')
