# Lstar Note

以**本地文件夹**为工作区核心的 Markdown 笔记应用：离线可用，绑定 GitHub / Gitee 后可拉取、推送，提交信息按「动作 + 标题」自动生成。同一套 Go + Vue 工程同时构建 Windows 桌面版、浏览器版与 Android 版。

仓库：[Gitee](https://gitee.com/lstartop/lstar_note) · [GitHub](https://github.com/lstartop/lstar_note)（应用内「设置 → 关于」可跳转）

> 已打包的 exe 和 apk 在 `package/` 目录。

## 功能

- **本地工作区**：任选本地文件夹作为工作区，自动初始化 Git，无需登录即可写作。未选择时用默认目录（桌面 `~/MD-Git-Notes`，Android `Android/media/com.wails.app/lstarnote`）。桌面 / Web 版点顶栏工作区名称可查看路径与文章数、打开新文件夹或切换最近工作区。
- **标题与文件名分离**：文件名为 `{标题}-{时间戳}.md`，界面只显示纯标题；正文不写 frontmatter。
- **自动保存**：停止输入 1.5s（可配 500–3000ms）自动存盘，内容未变不重复写盘。
- **自动提交信息**：`新建/修改/删除/重命名/移动/新建目录/删除目录` +《标题》，多项时汇总为 `同步 N 项变更`，不可自定义。
- **同步**：顶栏提供拉取 / 推送 / 还原。冲突不落盘：拉取时可「提交并拉取」或「覆盖本地」，同一文件冲突保留本地版本；推送前自动合并，不产生 `.conflict.*.md`。
- **视图模式**：编辑 / 分栏预览 / 只读预览 / HTML 预览，切换文章保留当前模式。
- **拖动排序**：文章与目录可拖动调整顺序或移动到其它目录，顺序保存在本机 `.mdgn/tree-order.json`，不进 Git。
- **记忆上次位置**：重开时恢复上次的文章、视图模式与展开的目录。
- **导出与清理**：头像菜单「导出笔记」把 Markdown 与 `assets/` 打成 zip；设置 → 外观可「清除未引用图片」。
- **编辑器增强**：高亮、导出 PDF、mermaid / KaTeX / highlight.js 全部本地注入；手机端复制走系统剪贴板。
- **侧栏「文件 / 大纲」**：文件树与当前文章大纲（点击跳转，随滚动高亮）。
- **界面细节**：浏览器全屏（ESC 退出）、回到顶部按钮、侧栏拖动与收起、行号开关、文件/目录右键菜单、选中文字格式菜单（加粗/高亮/行内代码、无序/有序列表）。
- **查找窗口**：文档头唯一的查找图标打开可拖动浮动窗，顶部为 **查找 | 文件查找** 两个标签，失焦半透明，仅 × 或 Esc 关闭。**文件查找**按文件名或正文搜全库并定位到行；**查找**针对当前文章，支持区分大小写 / 全词匹配 / 循环查找，只读与 HTML 预览直接匹配渲染后的正文（所见即所搜），不切换编辑模式。
- **外链**：`http(s)`、`mailto:`、`tel:` 与裸域名用默认浏览器打开。
- **单账号登录**：同时只保留一个 GitHub / Gitee 账号；Token 经 DPAPI + AES-256-GCM 加密，不写入 `.git/config`。
- **主题**：深色 / 浅色 / 跟随系统，Windows 原生标题栏同步主题。
- **Web 模式**：`lstarnote-web.exe` 无窗口运行，自动打开默认浏览器并缩到托盘；只监听 `127.0.0.1` 并带随机 token 校验，与桌面版共用配置、登录状态，但两者共用单实例锁不能同时运行。
- **快捷键**：`Ctrl+S` 保存、`Ctrl+P` 命令面板、`Ctrl+F` 查找、`Ctrl+Shift+F` 文件查找、`F3` / `Shift+F3` 上下跳转、`Esc` 关闭 / 退出全屏。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 壳 | Wails v3.1.0（Windows WebView2 / Android WebView / Web 模式为托盘 + 本地 HTTP） |
| 后端 | Go 1.26 + go-git v5 |
| 前端 | Vue 3.5 + TypeScript + Vite 6 + Pinia 2 + Vue Router 4 |
| UI | Quasar v2 + Lucide 图标 |
| 编辑器 | md-editor-v3 7.2.0 + @vavt/v3-extension |

## 目录结构

```
md_git_note/
├── Taskfile.yml           # 构建任务入口（wails3 task build / package）
├── app/
│   ├── main.go            # 入口：桌面 / Web 模式分派、服务注册、窗口
│   ├── webmode.go         # Web 模式：托盘、本地 HTTP、token、打开浏览器
│   ├── assets/            # 托盘图标
│   ├── internal/          # 后端：workspace / doc / gitx / auth / store / app / webapi / errs
│   └── web/               # 前端（Vue 3 + Vite + Quasar）
│       ├── src/{views,components,stores,api,styles,assets}
│       ├── public/favicon.ico
│       ├── bindings/      # wails3 生成的前端绑定
│       └── dist/          # 构建输出，go:embed 嵌入，不入库
├── build/                 # wails3 配置与资产（windows / android）
├── scripts/               # build-exe.bat / build-web.bat / build-apk.bat
└── package/               # 打包产物（lstarnote.exe / lstarnote-web.exe / lstarnote.apk）
```

## 开发

```bash
cd app/web && npm install                     # 前端依赖

wails3 dev                                    # 桌面端热重载
wails3 generate bindings -ts -i -clean -dir ./app -d ./app/web/bindings   # Go 导出方法变更后
cd app && go test ./internal/...              # 单元测试
```

## 打包

`scripts/*.bat` 会把 Git for Windows 的 `usr\bin` 临时加入 PATH（wails3 的 task 步骤依赖 `uname` / `cp` 等 POSIX 工具，直接手敲 `wails3 task ...` 时需在 Git Bash 里执行或自行加入 PATH）。**请用这些命令或脚本打包**，直接 `go build` 会丢失 exe 图标。

```bash
wails3 task build                   # package\lstarnote.exe（约 27MB，单文件自包含，依赖 WebView2）
wails3 task windows:build:web       # package\lstarnote-web.exe（浏览器版，不依赖 WebView2）
wails3 task package GOOS=android    # package\lstarnote.apk（arm64 release，需 JDK 17+、ANDROID_HOME / NDK）
```

APK 用 debug keystore 签名，可直接安装；通用包用 `wails3 task package:fat GOOS=android`。

## 数据存储

| 内容 | 位置 |
| --- | --- |
| 应用配置（工作区、账号、主题、字号、自动保存、上次文章等） | `%APPDATA%\md-git-notes\config.json` |
| Token（DPAPI + AES-GCM 加密） | `%APPDATA%\md-git-notes\secrets.json`、`secrets.key` |
| Web 模式访问令牌 | `%APPDATA%\md-git-notes\web-token` |
| 笔记索引 / 本地排序 / 同步状态 | `<工作区>\.mdgn\`（已加入 `.gitignore`） |

`config.json` 仅存本机、不进 Git；桌面版与 Web 版共用。浏览器 localStorage 只保留侧栏宽度、折叠状态、视图模式等纯布局状态。

Android：配置在应用私有目录，笔记固定存放在 `Android/media/com.wails.app/lstarnote`（**不需要任何存储权限**，文件管理器与 USB 均可访问；首次启动会写入 `.nomedia` 防止图片进相册）；Git 元数据放在 `files/gitdata/<路径哈希>/`。卸载应用会删除私有目录与笔记，请先推送或导出。

启动时会检查目录可写性：目录异常时弹窗提供「清空并重新拉取 / 清空并开始」，旧目录改名为 `lstarnote-old-<时间>` 保留，不删除内容。

## 已知限制

- 图片仅支持 png / jpg / gif / webp / svg，单文件 ≤ 10MB，存放于工作区 `assets/`。
- 仅支持 Personal Access Token 登录，不支持 OAuth / SSH；换账号需先退出登录。
- 同步不提供手动合并，冲突按「保留本地」处理。
- 笔记内相对路径链接暂不跳转；外链交给默认浏览器。
- 提交信息由系统生成，不可自定义。
- exe 未做代码签名，首次运行可能触发 SmartScreen 提示（「更多信息 → 仍要运行」）。
- Windows 桌面版输入法候选框偶发出现在屏幕左上角（Wails 上游缺陷 [wailsapp/wails#6595](https://github.com/wailsapp/wails/issues/6595)，v3.1.0 存在），重新点击编辑器可恢复；Web 模式不受影响。
