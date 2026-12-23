import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { quasar, transformAssetUrls } from '@quasar/vite-plugin'
import wails from '@wailsio/runtime/plugins/vite'
import { fileURLToPath, URL } from 'node:url'

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [
    vue({ template: { transformAssetUrls } }),
    quasar({ sassVariables: 'src/quasar-variables.scss' }),
    wails('./bindings')
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url))
    }
  },
  css: {
    preprocessorOptions: {
      scss: { loadPaths: [fileURLToPath(new URL('./', import.meta.url))] },
      sass: { loadPaths: [fileURLToPath(new URL('./', import.meta.url))] }
    }
  },
  server: {
    host: '127.0.0.1',
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true
  },
  build: {
    // Default output: web/dist. main.go embeds it via go:embed all:web/dist,
    // which works because this frontend lives inside the Go module directory.
    outDir: 'dist',
    // Stale hashed bundles must be cleared on every build, otherwise the
    // embedded single-file exe grows by ~6MB per rebuild — but not by vite's
    // recursive delete: that removes ~230 files in one go, which antivirus
    // locks or sandboxed shells refuse, killing the build before it starts.
    // scripts/clean-dist.mjs empties the folder in small batches first
    // (see npm "build"), so vite only has to write.
    emptyOutDir: false,
    chunkSizeWarningLimit: 4000,
    rollupOptions: {
      output: {
        manualChunks: {
          editor: ['md-editor-v3'],
          mermaid: ['mermaid']
        }
      }
    }
  }
})
