# app/web

前端源码目录（Vue 3 + Vite + Quasar），位于 Go 模块 `app/` 下，因此
`app/main.go` 可以直接用 `//go:embed all:web/dist` 把前端产物嵌进 exe，不需要复制或跨目录。

- `src/`：前端源码，改代码去这里。
- `dist/`：vite 构建输出（`vite.config.ts` 的 `outDir: 'dist'`），构建时自动生成，
  不入库（`.gitignore` 只保留 `.gitkeep`）。不要手动修改。
- `bindings/`：`wails3 generate bindings` 生成的 TypeScript 绑定，不入库。
- `node_modules/`：npm 依赖，不入库。
