# gitsss

面向企业内网研发、以组织为中心的自托管 Git 协作平台，包含仓库、Issue、Pull Request、Actions、Packages、Release、Wiki 与 Git LFS。支持 Linux、macOS、Windows 原生二进制，也可使用离线 Docker 镜像。

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) · [HTML 英文说明书](docs/site/en/index.html)

公网 HTTPS 部署默认提供自适应验证码、HTTP 密码与 MFA 限速，以及可信代理解析；不永久封禁共用出口 IP。配置与回滚见[公网访问与登录防护](docs/operations/public-access.md)。

首页截图来自 2026-10-18 的隔离演示实例，不包含生产仓库数据。

![GitSSS 首页](docs/site/assets/screenshots/home.png)

本页截图来自本机运行的 gitsss。仓库看板、用户/组织全局看板和组织内网共享如下。

![仓库页](docs/screenshots/repository.png)

![看板](docs/screenshots/kanban.png)

![组织内网共享](docs/screenshots/org-share.png)

## 三层看板

- 仓库看板在 `/{owner}/{repo}/projects`，只包含这个仓库的 Issue，可自定义列和字段，卡片可拖拽。
- 用户全局看板在 `/{username}/-/projects`，组织全局看板在 `/{org}/-/projects`，汇总该账号名下各仓库的 Issue。填写 `owner/repo#123` 即可加入，仓库看板上的位置会保留。
- `/{org}/-/kanban` 仍是组织快捷任务板，列是待办、进行中和完成，不替代上面的 Issue 看板。

## 组织内网共享

组织页「工作时间」后面是「内网共享」。这不是 Git 仓库，用来传语言安装包和 IDE 安装包。成员可以拖拽文件或文件夹、选择文件、分享文本、复制链接和删除，所有者可以清空。

每个组织默认 100 GB，系统管理员在「管理后台 → 内网共享」按组织修改，并看到共享目录所在磁盘的总量、可用空间和安全余量。上传前同时检查组织剩余配额和磁盘可用空间（默认留 1 GB），不够就直接拒绝。新文件默认 30 天后删除，单个文件可以改为永久保留。上传支持分片并发和断点续传，下载支持 HTTP Range 多线程。网页和 `gitsss admin org-share` 都可以这样做。文件在 `APP_DATA_PATH/org-share` 或 `[org_share] PATH`，与 Git、LFS 分开。说明见 [组织内网共享](docs/operations/org-share.md)。

组织公共超链接和每位用户的个人超链接各支持 10,000 项，支持分页和搜索。详情见[组织超链接说明](docs/features/workspace-centers.md#organization-links)。

新版入口（2026-10-18 隔离演示）：

![GitSSS 新版入口](docs/site/assets/screenshots/entrance-1.11-light.png)

- Ctrl+K / ⌘K 全局搜索、统一日期时间控件、提交 trackId 与触发人追踪。
- 活动流采用简洁卡片，提交人及备注、分支、消息独立显示；时间为年月日时分秒、星期及“昨天 / 前天”等实时描述。
- 活动热图撑满中栏，展示近 7/30 天、活跃天数和单日最高，支持自定义颜色及次数分档。
- 仓库支持最多 25 个自定义标签（含中文），普通仓库搜索与全局搜索均可匹配标签。
- HTML 文件可直接新标签预览，相对 JS/CSS 保持工作并隔离运行。
- 组织列表同时提供当前账号（个人）；注释统一为灰色。Google、飞书、微信认证源支持独立绑定与换绑，真实登录需配置对应应用。

- 首页充分利用桌面宽度，支持组织超链接和个人链接，多项添加、编辑、删除均在当前页完成。
- 组织英文标识与备注同时显示，首页支持按两者搜索，不改变仓库地址或权限。
- 仓库功能统一使用一套完整桌面界面，后台采用清晰字号和分组导航，不再提供经典/新版页面切换。
- 贡献热图默认可见并跟随团队筛选；后台展示磁盘总容量、已用/可用与实测 Git/LFS 文件大小。

![GitSSS 仓库概览](docs/site/assets/screenshots/repository.png)

- 仓库左侧新增 **Docs**，直接展示 Git/LFS 中的 HTML，继承代码读取权限并隔离运行。
- 飞书、企业微信、Telegram、Discord 等八类原生通知，支持精美卡片、路由策略和模板。
- 30 个内置头像按风格分组，支持用户名文字生成、自定义上传及全局唯一邮箱修改。

详见 [HTML 说明书](docs/site/collaboration.html) 与 [行为/API/回滚说明](docs/features/html-docs-notifications.md)。

## 前置条件

- Docker Engine、Docker Desktop，或可执行 `docker`、`docker compose` 的兼容运行时；使用 vbox 时不需要 Docker daemon。
- 离线镜像包，例如 `gitsss-image.tar`；也可预先执行 `docker load --input gitsss-image.tar`。
- Windows 使用 PowerShell 5.1+；Linux/macOS 使用 Bash。

安装器从离线包加载镜像，且始终使用 `--pull never`，不会访问镜像仓库。

本机容器运行使用 GitHub `neko233-com/vbox` checkout：
`C:\tools\vbox`。这里的 vbox 是 OCI
容器运行器，不是 Oracle VirtualBox 或 Vagrant。它替代的是 `docker` 命令本身，默认安装
同目录的 `docker.exe` 兼容别名；Dockerfile、镜像名、卷和常用 Docker/Compose 配置无需改写，
vbox 本身不启动也不依赖 Docker Desktop 或 Docker daemon。

## 默认配置

| 项目 | 默认值 |
| --- | --- |
| Web 端口 | `5030` |
| SSH 端口 | `30000` |
| 默认地址 | `http://localhost:5030/` |
| 初始管理员 | `root` |
| 初始密码 | `root` |
| 最小密码长度 | `4` |
| Docker 镜像 | `gitsss/gitsss:latest` |
| 数据卷 | `gitsss-data` |

初始管理员仅在空数据卷创建，首次登录必须修改密码。生产环境请在安装时覆盖默认凭据。新安装默认监听 `5030`，避免和仍在运行的 Gitea 抢 `3000`。试运行期间，GitSSS 使用 `5030`，原 Gitea 继续使用 `3000`。仓库和功能验收通过后，先停止 Gitea 释放 `3000`，再从 GitSSS 的「接管 Gitea」页面添加 `3000` 监听。GitSSS 会继续监听 `5030`，并开始同时服务 `5030` 和 `3000`，站点根 URL 更新为 `3000`。已有配置里写明的 `HTTP_PORT` 不会被改掉。

## 内网生产能力

- 管理员可生成有时效、一次性账号邀请链接；邀请用户只需设置账号密码。
- 登录失败采用账号 + 来源地址的渐进式延迟，成功登录立即恢复，不永久锁死账号。
- 仓库页面提供 GitHub 风格主题、商业版 Git 导航布局和可折叠宽屏侧栏；窄屏自动切换为可关闭抽屉。侧栏覆盖代码、Issue、PR、Actions、Packages、任务看板、Release、Wiki、外部链接与设置，并支持拖拽/键盘指派成员与本地 WIP 限制。
- 服务进程默认内置 Actions Runner；管理员可在 Actions → Runners 查看、启动、停止、重启或禁用，外部 Runner 仍兼容。默认内置 Runner 不读取 Docker socket，vbox 等 Docker 命令兼容运行时可直接使用；只有切换到外部 Docker Runner 才需要可用 socket。
- 首页提供 Actions Worker 运营面板：运行中任务固定置顶，排队任务可搜索，已完成任务隐藏，并保留最近一次成功/失败结果与 24 小时统计。
- 游戏仓库支持 Git LFS、3D 模型、常见图片/音视频、Unity/Godot 文本资产，以及 TGA/DDS 纹理预览；无法安全解码的格式保留原始资产入口。`gitsss admin lfs-gc` 和管理页 `/-/admin/lfs-gc` 可以预览并清理未被引用的 LFS 对象，默认保留一周。
- 登录后的首页用 React 19 显示企业公告，并带一层页内 WebGL 着色背景。仓库代码可以打开并提交文件，Pull Request 可以看 diff、评论和合并，看板可以拖拽，设置页可以改描述、权限和 Webhook。地址加上 `?classic=1` 回到服务端页面。管理员在「接管 Gitea」页面发布公告。
- 仓库任务看板可以新增、改名和删除列，也可以用 JSON 保存自定义字段。
- 纯前端插件放到 `custom/public/assets/plugins/`，刷新即可生效，后端不用改。

![仓库页面](docs/site/assets/screenshots/repository.png)

## 安装

### Windows PowerShell

在仓库根目录运行。将 `git.example.internal` 换成用户可访问此服务的服务器 IP 或域名。

```powershell
.\install\install.ps1 `
  -ImageArchive .\gitsss-image.tar `
  -InstallDir C:\gitsss `
  -Port 5030 `
  -RootUrl http://git.example.internal:5030/ `
  -InitialAdminUser root `
  -InitialAdminPassword 'change-this-password'
```

安装完成后访问 `RootUrl`。脚本创建 `C:\gitsss\.env`、启动容器，并设置隐藏的登录自启动任务。

### Linux / macOS Shell

```sh
./install/install.sh \
  --image-archive ./gitsss-image.tar \
  --install-dir /opt/gitsss \
  --port 5030 \
  --root-url http://git.example.internal:5030/ \
  --initial-admin-user root \
  --initial-admin-password 'change-this-password'
```

Linux 默认安装并启用 `systemd` 服务；macOS 默认安装用户级 `launchd` Agent。无自启动需求时，追加 `--no-autostart`；仅写入安装文件、不启动服务时，追加 `--no-start`。

## Gitea 增量试运行

先用 `gitsss import-gitea-http` 对少量仓库执行只读 dry-run，确认计划后再初次导入。源 Gitea 保持运行，使用 Gitea HTTP API 和 Git HTTP，不需要读取源主机目录或数据库卷。初次导入可复制账号、组织、团队权限、仓库 Git/LFS 和支持的协作数据。

初次导入后可重复同步现有仓库的 Git refs 与 LFS 对象。它增量获取新增 Git 对象、更新可快进的 refs，并同步删除源站已经删除的 refs。遇到目标与源分叉会报错，不强制覆盖。同步缓存默认位于当前用户缓存目录，重复运行会复用它以减少网络传输；缓存占用空间与已同步 Git 对象量相关。

Git-only 同步不会持续更新 Issue、Pull Request、Package、仓库设置或权限；这些内容在初次导入时复制。试运行期间请先以只读或单向使用为主，完成源/目标仓库与功能核对后再规划停服窗口。

```sh
chmod 600 source.password target.password

gitsss import-gitea-http \
  --source-url http://gitea.example.internal:3000 \
  --source-user site-admin --source-password-file source.password \
  --target-url http://gitsss.example.internal:5030 \
  --target-user root --target-password-file target.password \
  --repo team/repository-a --repo team/repository-b

gitsss import-gitea-http \
  --source-url http://gitea.example.internal:3000 \
  --source-user site-admin --source-password-file source.password \
  --target-url http://gitsss.example.internal:5030 \
  --target-user root --target-password-file target.password \
  --repo team/repository-a --repo team/repository-b \
  --sync-existing-git --apply
```

更多边界与验收步骤见 [Gitea HTTP 导入 HTML 说明书](docs/site/en/index.html#migration) 和 [迁移运维说明](docs/operations/gitea-http-import.md)。

## 日常操作

安装目录内保存 `compose.yaml`、`.env` 与日志。将以下 `INSTALL_DIR` 换成实际安装路径。

### 查看状态与日志

```sh
docker compose --project-directory INSTALL_DIR ps
docker compose --project-directory INSTALL_DIR logs --follow
```

PowerShell：

```powershell
docker compose --project-directory C:\gitsss ps
docker compose --project-directory C:\gitsss logs --follow
```

### 更新

更新不会迁移或删除 `gitsss-data`；必须复用原安装目录和数据卷。获得新版离线镜像包后，以原参数重跑安装器。它会加载镜像、更新安装目录文件、重建容器，并保留数据。

```powershell
.\install\install.ps1 `
  -ImageArchive .\gitsss-image-new.tar `
  -InstallDir C:\gitsss `
  -DataVolume gitsss-data `
  -Port 5030 `
  -RootUrl http://git.example.internal:5030/
```

```sh
./install/install.sh \
  --image-archive ./gitsss-image-new.tar \
  --install-dir /opt/gitsss \
  --data-volume gitsss-data \
  --port 5030 \
  --root-url http://git.example.internal:5030/
```

不要在已有数据卷的更新命令中传入新的管理员凭据；现有账户密码不会被重置。

### 修改端口

同样重跑安装器，保持 `InstallDir` / `--install-dir` 和数据卷不变，仅修改端口与外部地址。示例：改为 `3001`。

```powershell
.\install\install.ps1 -InstallDir C:\gitsss -DataVolume gitsss-data -Port 3001 -RootUrl http://git.example.internal:3001/
```

```sh
./install/install.sh --install-dir /opt/gitsss --data-volume gitsss-data --port 3001 --root-url http://git.example.internal:3001/
```

### 卸载

先停止并移除容器。下列命令保留 `gitsss-data`，可供重新安装或备份恢复。

```powershell
docker compose --project-directory C:\gitsss down
Unregister-ScheduledTask -TaskName 'GitSSS Background' -Confirm:$false -ErrorAction SilentlyContinue
Remove-Item "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Startup\GitSSS Background.vbs" -Force -ErrorAction SilentlyContinue
```

```sh
docker compose --project-directory /opt/gitsss down
# Linux：sudo systemctl disable --now gitsss.service && sudo rm /etc/systemd/system/gitsss.service && sudo systemctl daemon-reload
# macOS：launchctl bootout "gui/$(id -u)" "$HOME/Library/LaunchAgents/com.gitsss.autostart.plist"; rm -f "$HOME/Library/LaunchAgents/com.gitsss.autostart.plist"
```

若要永久删除所有仓库、用户、Issue 与 Actions 数据，先确认备份可用，再执行：

```sh
docker volume rm gitsss-data
```

此操作不可恢复。使用非默认数据卷时，将命令中的 `gitsss-data` 替换成实际名称。

## vbox/Docker 命令兼容的本机验证

先在本机 vbox checkout 构建安装，再从 gitsss 根目录执行：

```powershell
Set-Location 'C:\tools\vbox'
.\install.ps1
Set-Location 'C:\Users\14170\Desktop\Code\neko233-Projects\gitsss'
$env:Path = "$env:LOCALAPPDATA\vbox\bin;$env:Path"
.\tools\vbox\gitsss.ps1 -Action check
.\tools\vbox\gitsss.ps1 -Action pull
.\tools\vbox\gitsss.ps1 -Action install
.\tools\vbox\gitsss.ps1 -Action verify
```

安装后的 `vbox build`、`docker build` 和 `docker compose` 使用同一 vbox 实现，因此现有
Dockerfile 和 Compose 文件不需要任何改动：

```powershell
$env:Path = "$env:LOCALAPPDATA\vbox\bin;$env:Path"
docker compose -f compose.yaml up -d
docker compose -f compose.yaml ps
docker compose -f compose.yaml down
```

上述方式不改变 `Dockerfile`、`compose.yaml`、镜像名或卷路径；vbox 负责执行 Docker
兼容命令和 API。多机编排、Swarm/Kubernetes 等平台能力仍不属于本机 vbox 引擎。

如果私有 registry 暂时不可用，可直接导入 Docker `save` 生成的离线归档，跳过拉取：

```powershell
.\tools\vbox\gitsss.ps1 -Action load -ImageArchive .\gitsss-image.tar
.\tools\vbox\gitsss.ps1 -Action install -ImageArchive .\gitsss-image.tar
.\tools\vbox\gitsss.ps1 -Action verify -ImageArchive .\gitsss-image.tar
# 等价的 Taskfile 调用：task vbox:load IMAGE_ARCHIVE=.\gitsss-image.tar
```

验证使用 vbox 的 `--volume` 将 `%LOCALAPPDATA%\gitsss\vbox-data` 持久化到
镜像 `/data`，健康检查地址为 `http://127.0.0.1:5030/api/healthz`。详见
[vbox 本机验证](docs/operations/virtualbox.md)。

## 检查更新

启动时不会访问 GitHub。管理员在登录后打开「管理后台 → 版本更新」，或在服务器上运行：

```sh
gitsss update check --json
gitsss update check --mirror https://mirror.example --mirror https://backup.example/{url} --save
gitsss update download --output /tmp
```

直连 GitHub 与配置的 HTTP 镜像会同时探测。官方清单可达时，用它的 sha256 校验从最快镜像下载的包；官方清单不可达时，按延迟从低到高回退，并在结果里标明校验和只绑定所选镜像。镜像留空时使用 `https://ghfast.top`。`gitsss update download` 只写出校验通过的文件，不替换正在运行的进程。

## 开发

```sh
# 后端工具链：Go 1.27.2
# 没有 Docker 时 task 直接在本机执行。GITSSS_TASK_NATIVE=1 也可以强制本机。
pnpm install --frozen-lockfile
make backend-quick
make release-native VERSION=1.3.0
```

## 相关文档

- [HTML 文档站](docs/site/index.html)
- [English HTML manual](docs/site/en/index.html)
- [离线生产策略](docs/operations/offline-production.md)
- [Gitea HTTP 迁移](docs/operations/gitea-http-import.md)
- [Mac mini M4 部署](docs/operations/mac-mini-m4.md)
- [生产就绪审计](docs/verification/production-readiness-2026-07-16.md)

## License

[MIT](LICENSE)

## 企业默认行为

正式切换需等待管理员明确通知。完整保留原密码、SSH/API/Runner 凭据与 Actions 历史时，必须停止两套应用后执行原生数据库与原存储路径接管；HTTP 试点与端口别名不能代替此步骤。操作系统 SSH 的账号、密码与 22 端口保持不变。

界面默认自动识别系统/浏览器语言，可在页脚或外观设置保留手动偏好；浅色/深色菜单与辅助文字保证清晰。组织入口直接打开单个全局看板，可快速记任务、搜索、@成员指派与拖动状态，不需要创建项目或仓库；仓库仍各自保留看板。桌面界面充分利用浏览器宽度，个人资料提供 24 个可离线使用的现成头像，并支持上传图片后自动裁剪、缩放与压缩。

默认监听 `0.0.0.0:5030`，关闭自主注册并要求登录；首页优先显示所属组织。权限组支持修改显示名称（备注），不改变稳定标识、成员关系与授权。详情见[企业运维说明](docs/operations/enterprise.md)。

离线 HTML 说明书随程序发布，入口 `/help/`，默认英文。原生 Actions Runner 需要 Git、Git LFS 与 Node.js。运维入口为 `tools/verify-git.py`、`tools/agent-ops.py`、`tools/rehearse-native.py`，参数见 `--help`。

## 原生二进制安装

从 Releases 下载匹配系统/架构的二进制与 `.sha256` 并校验。无需 Docker；安装 Git、Git LFS，JS Actions 另需 Node.js。运行 `gitsss web --work-path /绝对路径/gitsss-data`（Windows 使用 `gitsss.exe` 和 Windows 绝对路径），访问 5030 并在安装向导设置管理员密码。已有安装保留配置。

组织动态、仓库、看板和团队管理使用统一导航；组织/团队下拉框支持搜索，动态页切换团队就地更新内容并保留筛选，看板记任务与编辑也在原页面完成。

### 紧凑工作台与自动化

动态页采用仓库 / 活动 / CI/CD 三栏，组织超链接为独立入口；14px 默认字号、紧凑页头和单行成员表格。组织设置支持按仓库名正则自动分配团队，可预览并单独应用到已有仓库，保留原有授权。原生 Actions 内置 [Express233 上传](docs/operations/express233-upload.md)，流式上传到新草稿版本，显式启用后才发布。

![紧凑的组织成员表格](docs/site/assets/screenshots/members.png)

管理后台正文、侧栏及表格统一使用 15px 字号，说明和按钮为 14px，磁盘统计横向四栏显示。

![清晰的管理后台与磁盘及 Git/LFS 统计](docs/site/assets/screenshots/storage.png)

以下 HTML Docs 与头像风格截图来自 2026-10-17 的隔离演示实例。

![Repository HTML Docs](docs/site/assets/screenshots/html-docs.png)

![Avatar styles](docs/site/assets/screenshots/avatar-styles.png)

## 组织工作区与中心

- 单层桌面导航，组织优先入口，全局搜索与键盘访问。
- 软件中心：目录树、默认 100 GiB 配额、拖拽及文件夹上传、分块断点续传、批量 ZIP 下载、移动、搜索、重命名、批量删除及内容去重。
- 原生 Docker/OCI 镜像仓库，沿用软件包权限与存储。
- 仓库每日、每周、每月贡献统计与 CSV，计数口径明确。

以下软件中心截图来自 2026-10-18 的隔离演示实例，贡献统计截图拍摄于 2026-10-17。

![组织软件中心](docs/site/assets/screenshots/software-center.png)

![仓库贡献统计](docs/site/assets/screenshots/contributions.png)

参见 [HTML 说明书](docs/site/workspace-centers.html) 与 [兼容性报告](docs/features/workspace-centers.md)。

软件中心的上传、下载统一在传输面板中管理，支持进度、速度、暂停、继续、取消和失败重试。浏览器 IndexedDB 缓存源文件及已接收的 8 MiB 分块，同一浏览器配置、账号和网站地址下，刷新或重开浏览器后自动恢复未暂停的任务。下载完成后在面板内保存并确认，释放缓存；浏览器配额、主动清理和空间回收会限制恢复。批量下载仍使用虚拟 ZIP64，服务器不额外保存压缩包。参见[传输 API、本地缓存与回滚说明](docs/features/software-center-transfers.md)。

- 多渠道独立策略、精美邮件卡片、完整多行消息与自动分页、DIY JSON 模板，以及每仓库稳定飞书颜色。
