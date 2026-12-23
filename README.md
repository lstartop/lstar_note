# Lstar Note

以**本地文件夹**为工作区核心的 Markdown 笔记应用：离线完全可用，绑定 GitHub / Gitee 远端后可一键拉取、推送，提交信息由系统按「动作 + 标题」自动生成。

同一套 Go + Vue 工程同时构建 Windows 桌面版与 Android 版。

仓库地址：[Gitee](https://gitee.com/lstartop/lstar_note) · [GitHub](https://github.com/lstartop/lstar_note)（应用内「设置 → 关于」也可点击跳转）

> **已经打包好的 exe 和 apk 在 package 目录~**
>
> **已经打包好的 exe 和 apk 在 package 目录~**
>
> **已经打包好的 exe 和 apk 在 package 目录~**

## 功能

- **本地工作区**：打开任意本地文件夹作为工作区，静默初始化 Git 仓库；无需登录即可完整写作。未选择工作区时使用默认目录（桌面 `~/MD-Git-Notes`，Android 固定为 `Android/media/com.wails.app/lstarnote`）。
- **文件名与标题分离**：文件名为 `{标题}-{时间戳}.md`，界面只展示纯标题；正文保持干净，不写 frontmatter（旧版本遗留的 `title/created/updated` 会在打开工作区时一次性清除）。
- **自动存盘**：停止输入 1.5s（可配置 500–3000ms）落盘，不产生提交；内容没有变化时不重复写盘。
- **自动提交信息**：`新建/修改/删除/重命名/移动/新建目录/删除目录` +《标题》；≥2 项时汇总为 `同步 N 项变更` 并列出明细（超过 20 行时第 21 行为 `- ... 其余 M 项`）。提交信息不可自定义。
- **同步不需要你处理冲突**：顶栏 IDEA 式图标按钮（拉取 / 推送 / 还原），悬停显示提示，同步中显示进度。拉取时本地有未提交改动会弹两个选项——「提交并拉取」先提交、推送，再自动合并远端（同一文件冲突保留本地版本），「覆盖本地」把工作区直接还原成云端版本；推送前也会自动合并。整个过程不会生成 `.conflict.*.md`，也不会因冲突阻断推送。拉取 / 推送结束后会自动刷新 Git 状态和文件树，红点不会残留到需要手动点刷新；「提交并拉取」如果没能推到云端，会明确提示原因，不会静默留在本地。
- **视图模式**：编辑 / 分栏预览 / 只读预览 / HTML 预览，切换文章后保留当前模式；只读预览自动隐藏工具栏与编辑按钮。
- **拖动排序**：侧栏文章与目录可以直接拖动调整同级顺序（桌面按住拖动，手机长按片刻后拖动；也可以把文章拖到另一个目录里移动）。顺序只保存在本机的 `.mdgn/tree-order.json` 里（`.mdgn/` 已被 Git 忽略），属于阅读视图偏好，不会出现在 Git 变更里、也不会被提交或推送到远端；换设备后各自排列，互不影响。
- **记住上次的位置**：关闭应用再打开时，自动回到上次打开的文章、视图模式和文件树展开的目录（只读还只读、分栏还分栏）；如果那篇文章已被删除或重命名，静默回到第一篇，不会弹出错误提示。
- **导出笔记库**：头像菜单「导出笔记」把整个库（Markdown 与 `assets/` 图片）打成一个 zip，按工作区名 + 时间命名。桌面弹出系统「另存为」对话框，存在哪个文件夹由你决定，默认建议文件名 `工作区名-时间.zip`；手机上同样交给系统保存对话框，可存到下载、云盘或 SD 卡——两端都不申请任何存储权限，取消对话框就什么都不写。
- **清理未引用图片**：设置 → 外观 →「展示 assets 目录」下面的「清除未引用图片」扫一遍全库，删除 `assets/` 里没有任何文章引用的图片（按相对路径匹配，大小写与斜杠写法都兼容），顺手清掉因此变空的目录；删除不可恢复，推送后才影响其他设备。在别的设备删掉当前正在看的文章再拉取时，编辑器会直接关闭，不再弹「文章不存在」。
- **编辑器增强**：官方高亮工具（亮黄 `#FFFF00`）、导出 PDF（预览弹窗 + 打印导出）、mermaid / KaTeX / highlight.js，全部本地实例注入，不依赖 CDN；Markdown 内嵌 HTML 关闭，mermaid 使用 `antiscript` 消毒。代码块、语法手册、图片引用与路径复制在手机端改用系统原生剪贴板，避免 WebView 剪贴板受限导致复制失败。
- **界面细节**：浏览器全屏（ESC 退出）、回到顶部悬浮按钮、目录固定宽度、assets 目录显示开关、文件/目录右键菜单（重命名、移动、复制路径、在文件中打开等）。
- **外链交给默认浏览器**：笔记里的 `https://…`、`mailto:`、`tel:`，以及 `www.baidu.com` 这类省略协议的地址，都会在系统默认浏览器打开，应用界面不会被导航走；相对路径仍按工作区内文件处理。
- **单账号登录**：同一时间只保留一个 GitHub / Gitee 账号，已登录时再打开账号弹窗只有「退出登录」。退出登录会同时解除该账号绑定的远端仓库，工作区退回本地模式（笔记不删除）。Token 经 DPAPI + AES-256-GCM 加密，不写入 `.git/config`，也不经过 `git` 命令行。
- **主题与标题栏**：深色 / 浅色 / 跟随系统；Windows 原生标题栏按应用主题重绘（跟随系统时随系统深浅色变化），webview 背景同步，切换或缩放不会闪白。
- **桌面 + Android**：同一套 Go + Vue 代码；Android 端适配状态栏/导航栏安全区、应用图标与名称、默认笔记目录，并用系统文件管理器打开目录。
- **快捷键**：`Ctrl+S` 立即保存、`Ctrl+P` 命令面板、`Ctrl+Shift+F` 全文搜索、`Esc` 关闭弹窗 / 退出全屏。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 壳 | Wails v3.1.0（Windows 用系统 WebView2，Android 用系统 WebView） |
| 后端 | Go 1.26 + go-git v5 |
| 前端 | Vue 3.5 + TypeScript + Vite 6 + Pinia 2 + Vue Router 4（hash） |
| UI | Quasar v2（Dialog / Loading / LocalStorage / Dark）+ Lucide 图标 |
| 编辑器 | md-editor-v3 **7.1.1** + @vavt/v3-extension（高亮 / 导出 PDF） |

## 目录结构

```
md_git_note/
├── Taskfile.yml                # 构建任务入口（wails3 task build / package，必留）
├── app/                        # 源码根（也是 Go 模块根：go.mod / go.sum 在这里）
│   ├── main.go                 # 应用入口：WebView2 检测、服务注册、事件、窗口
│   ├── webview_windows.go      # WebView2 缺失时的引导下载
│   ├── internal/               # Go 内部包（Go 约定：仅本模块内可 import），后端业务代码
│   │   ├── workspace/          # 工作区、路径越界校验、.mdgn 索引与本地排序配置、文件树、自然排序
│   │   ├── doc/                # 文件名时间戳、标题解析、原子写入、旧 frontmatter 清理
│   │   ├── gitx/               # go-git 封装、变更集、提交信息、自动合并 / 重置到远端
│   │   ├── auth/               # PAT 校验 + GitHub / Gitee 客户端
│   │   ├── store/              # config.json + DPAPI/AES 加密的 Token
│   │   ├── app/                # IPC 服务（Workspace / Tree / Doc / Dir / Asset / Auth / System / Remote / Git / Settings / Window）+ 资源路由
│   │   └── errs/               # 统一错误码
│   └── web/                    # 前端（Vue 3 + Vite + Quasar）
│       ├── src/views/          # Onboarding / Workspace / Settings
│       ├── src/components/     # FileTree / EditorPane / LayoutShell / RemoteDialog / AccountDialog 等
│       ├── src/stores/         # pinia: ui / workspace / tree / doc / git / auth
│       ├── src/api/            # IPC 封装（wrap 到 { code, message, data }）
│       ├── src/assets/         # 应用图标等静态资源
│       ├── src/styles/         # app.scss（token 表 + 布局）、quasar-variables.scss
│       ├── scripts/clean-dist.mjs  # 分批清空 dist（vite 一次性删 200+ 文件在 Windows 上易失败）
│       ├── bindings/           # wails3 generate bindings 产物
│       └── dist/               # vite 输出，main.go 用 go:embed all:web/dist 嵌入（不是源码，不入库）
├── build/                      # wails3 构建配置与资产：只保留 Windows 与 Android 两套
│   ├── windows/                # ico / manifest / 版本信息（exe 用）
│   ├── android/                # Gradle 工程模板（apk 用）
│   ├── Taskfile.yml            # 公共任务（前端构建、bindings、图标），被根 Taskfile include
│   └── config.yml              # 应用名、版本、图标源、dev 模式配置
├── scripts/                    # 打包脚本：build-exe.bat / build-apk.bat
└── package/                    # 打包产物（lstarnote.exe / lstarnote.apk，随仓库一起提交）
```

## 开发

```bash
# 依赖
cd app/web && npm install

# 桌面端热重载开发（需 PATH 里有 wails3，或直接跑 wails3 task dev）
wails3 dev

# 重新生成前端绑定（Go 导出方法变更后）
wails3 generate bindings -ts -i -clean -dir ./app -d ./app/web/bindings

# 单元测试（doc / gitx，含真实 push/pull/冲突端到端用例）
cd app && go test ./internal/...
```

## 打包

只发 Windows 与 Android 两个平台，`build/` 里也只保留这两套配置（wails3 模板自带的 macOS / Linux / iOS / Docker 脚手架已删除，`wails3 task darwin:*` 之类不再存在）。

> 两个 `.bat` 里都有一段自检：把 Git for Windows 的 `usr\bin` 加到 PATH。原因：wails3 的 task 步骤跑在自带的 POSIX shell 里，会真实调用 `uname` / `mkdir` / `cp` / `grep` / `awk` / `sed`，而 Git 安装时只把 `Git\cmd` 写进系统 PATH（那里只有 `git.exe`），缺了这些工具就会报 `"uname": executable file not found in $PATH` 加 `Unsupported host OS`。所以想手敲 `wails3 task ...` 时，要么用脚本，要么在 Git Bash 里执行，要么手动把 `Git\usr\bin` 加进 PATH。

### Windows（免安装单文件版，推荐）

双击 **`scripts\build-exe.bat`**，或在项目根目录执行：

```bash
wails3 task build        # 产出 package\lstarnote.exe（约 27MB）
```

单文件自包含：前端、后端、图标全部嵌入 exe，无需安装、无需 Git，唯一依赖系统 WebView2 运行时（Win11 / 更新过的 Win10 自带；缺失时应用会弹提示引导安装）。复制到任何目录双击即用。

### Android（APK）

双击 **`scripts\build-apk.bat`**，或在项目根目录执行：

```bash
wails3 task package GOOS=android    # 产出 package\lstarnote.apk（arm64 release）
```

需要 JDK 17+、Android SDK（含 NDK，首次可运行 `wails3 task android:install:deps` 自动下载）与 `ANDROID_HOME`。APK 用 debug keystore 签名，可直接安装；通用包用 `wails3 task package:fat GOOS=android`。

## 数据存储

| 内容 | 位置 |
| --- | --- |
| 应用配置（本机工作区列表、账号、主题、字号、自动保存间隔） | `%APPDATA%\md-git-notes\config.json` |
| Token（AES-GCM 加密，密钥由 DPAPI 保护） | `%APPDATA%\md-git-notes\secrets.json` + `secrets.key` |
| 笔记索引 | `<工作区>\.mdgn\index.json`（`\.mdgn\` 已写入 `.gitignore`） |
| 本地显示配置（目录拖动排序；不进 Git） | `<工作区>\.mdgn\tree-order.json` |
| 同步状态 | `<工作区>\.mdgn\merge.json`、`pending.json`（旧版本遗留的 `conflicts.json` 仍可读取并处理） |

`config.json` 保存在每台设备本地（工作区绝对路径、登录账号和界面偏好因设备而异），不会进 Git。目录拖动排序同样属于本机视图偏好，保存在 `<工作区>\.mdgn\tree-order.json`——`.mdgn/` 是应用自己的目录且已写入 `.gitignore`，所以调整顺序不会让 Git 出现未提交变更，也不会被推送。旧版本曾写到根目录的 `.lstarnote.json` 会在首次打开时自动迁移进 `.mdgn/` 并删除根目录那份文件。Git Token 始终只在加密的 `secrets.json` 中。

Android 上配置与应用数据位于应用私有目录 `/data/data/com.wails.app/files/`。笔记位置是固定的 `Android/media/com.wails.app/lstarnote`，不提供选文件夹：这是应用自己的目录，**不需要任何权限**就能读写（清单里不声明存储权限，也不申请「所有文件访问」），同时又是 Android 11 之后文件管理器仍然能浏览的位置，USB 也能直接取文件。SAF 授权给的是 `content://` 访问，普通文件 API 和 Git 都用不了它，所以不做文件夹选择。

`Android/media` 会被系统媒体扫描器当成共享媒体目录，所以首次启动时会在里面写一个 `.nomedia`，避免笔记引用的图片全部跑进手机相册。它和 `.mdgn/` 一样不参与提交（已写入工作区的 `.gitignore`）。

Android 的 Git 元数据（objects / refs / HEAD / config / index）放在应用私有目录 `files/gitdata/<路径哈希>/`，笔记目录只作为工作区使用。这样笔记目录里有没有残留 `.git` 都不影响启动，它只会被忽略而不会被读取、改名或删除。卸载应用会一并删掉私有目录里的 Git 历史，笔记文件也会随应用目录一起被系统删除——所以记得推送到远端。

**启动时会先检查再进入编辑器**：目录或里面的文件不可写（被占用、写了一半的目录、只读文件）时，弹窗说明原因并让你选择「清空并重新拉取 / 清空并开始」。确认后整个目录改名为 `lstarnote-old-<时间>` 留在原处，再建一个干净的 `lstarnote`——**不删除任何内容**，绑定过远端的会马上把笔记重新拉回来。目录里已有笔记但本身正常时也会先询问，可以选「保留并继续」。同步过程中遇到无法覆盖的文件同样会弹出这个修复，修好后自动重试一次。

## 已知限制

- 图片仅支持 png / jpg / gif / webp / svg，单文件 ≤ 10MB，统一存放于工作区 `assets/`。
- 登录只支持 Personal Access Token，不支持 OAuth、SSH；同一时间只保留一个账号，换账号需先退出登录。
- 同步不提供手动合并编辑器：同一文件冲突按「保留本地」处理，需要云端版本时用「覆盖本地」整体还原。
- 笔记内的相对路径链接暂不跳转（会提示不支持）；`http(s)`、`mailto`、`tel` 与裸域名交给系统默认浏览器。
- Android 端笔记在 `Android/media/com.wails.app/lstarnote`：不需要任何权限；少数机型的文件管理器会隐藏 `Android/` 目录，此时插 USB、用第三方文件管理器，或直接用「导出笔记」取文件。卸载应用会连同笔记一起删除，重装或卸载前请先推送或导出。
- 提交信息由系统生成，不提供自定义入口。
- exe 未做代码签名，首次在其他电脑运行可能触发 SmartScreen 提示（「更多信息 → 仍要运行」）。
