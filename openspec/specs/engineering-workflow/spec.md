# engineering-workflow Specification

## Purpose
统一 GitSSS 维护者与自动化工具的工作流程，让行为变更从提案到验收都有可复查的记录，确保交付只包含授权范围并具备可验证的回滚条件。

## Requirements

### Requirement: 规范与变更
工程变更 MUST 以 openspec/specs 下的现行规范和对应 openspec/changes 下已确认的增量为依据。历史归档、用户帮助和技能仅作背景或执行工具。
#### Scenario: 开始维护
- **WHEN** 接收行为变更或重构
- **THEN** 先查看 git status、相关源码、测试、配置、现行规范与进行中的变更。运行 openspec list --specs、openspec list 和 task help，保留其他人的工作并限定修改范围。行为变化在同一变更维护提案、规格、设计取舍和可验收任务，纯工具或文档修订可不写行为增量。
#### Scenario: 完成交付
- **WHEN** 已验证功能
- **THEN** 同步 Markdown、docs/site 对应 HTML、中英文文案与 CHANGELOG，新页面加入首页和共享导航，流程变化更新 agents.html。逐项记录验证、未执行项、风险与回退。执行 openspec validate --all --strict，完成的变更归档同步到主规范后再复验。

### Requirement: 本地开发和验证
维护者 MUST 运行与改动对应的本地验证，并隔离试运行实例。
#### Scenario: 校验代码
- **WHEN** 变更代码
- **THEN** 新 Go 文件加当年版权与 SPDX，保留有效注释，新增注释简要解释原因。去除行尾空格。修改 go.mod 后执行 task tidy。Go 执行 task fmt 与 task lint:go，TypeScript 执行 task lint:js。先核对 package.json 的 Node、pnpm 版本并冻结依赖。无 Docker 时可设置 GITSSS_TASK_NATIVE=1 使用本机 Make。
- **AND** 优先单元测试，使用 go test -run、pnpm exec vitest、GITEA_TEST_E2E_FLAGS 配合 task test:e2e 定向验证。集成和端到端用例以本机单例低于两秒为目标。集成套件使用独立数据库。未执行的容器检查单列。
#### Scenario: 试运行
- **WHEN** 启动测试或演练
- **THEN** 隔离 HOME、USERPROFILE、SSH_ROOT_PATH、会话 Cookie，关闭 SSH_CREATE_AUTHORIZED_KEYS_FILE 和 SSH_CREATE_AUTHORIZED_PRINCIPALS_FILE，核对宿主 SSH 授权文件未变。开发实例可用 gitsss web --port 5030 --pid /tmp/gitsss.pid，检查 /api/healthz，使用独立 SQLite，禁用 SSH 或分配独立端口。测试不得对生产发消息、运行生产任务或接管端口。

### Requirement: 界面与可访问性
UI 改动 SHALL 复用 .agents/skills/oil-ui/SKILL.md 和现有 Go 模板、TypeScript/CSS、Fomantic、Vue、React 与双 Vite 入口。
#### Scenario: 编辑界面
- **WHEN** 设计、调整或审查交互
- **THEN** 保留原入口、Primer 配色与既有框架。优先 flex 布局帮助类，需要覆盖时使用 tw 工具类。确定存在的 TS 值用非空断言。核对焦点、悬停、按下、加载、错误、减少动效、键盘、明暗主题、窄屏与低高度。拖放提供等效表单路径，删除操作需要确认。浏览器核对真实交互与资源版本。
- **AND** 仓库资产预览禁止执行未知内容。离线解码不可用时展示元数据和原始文件链接。

### Requirement: 提交与发布
维护者 MUST 使用本地完整门禁，禁止创建、修改、启用或运行 .github/workflows 下任何工作流或 GitHub Actions。
#### Scenario: 提交
- **WHEN** 提交代码或创建拉取请求
- **THEN** 使用 Conventional Commits，测试专用变更使用 test，破坏性变更加感叹号。提交尾注使用 Assisted-by: AGENT_NAME:MODEL_VERSION，不添加 Co-Authored-By 和 Signed-off-by。议题、拉取请求评论注明作者。未经明确要求不强推、不修订已提交记录、不压缩提交。
- **AND** 私有漏洞按 SECURITY.md 报告。凭据、邀请码、令牌、内网标识与私有数据禁止进入公开源码、提示词、日志、截图和报告。使用仓库外的禁止列表检查公开内容。
#### Scenario: 发布
- **WHEN** 用户授权发布
- **THEN** 完成全部功能、迁移相关演练、格式、静态检查、测试、竞态、前端资源验证和自上次正式版至今的变更日志核对后，最终一次本机打包全部支持的 Linux、macOS 和 Windows 目标。检查 SHA256SUMS 与已配置的签名。全部通过才使用 gh 发布一次汇总标签和包，禁止以 GitHub CI 为门禁或按单项功能发布。
- **AND** 全平台只用一个输出目录。打包前确认精确路径位于仓库内且仅含生成包才清理旧产物。失败修复后重跑全矩阵，不备份历史包。核实远端发布后清理本地包和临时副本，保护源文件、用户数据与部署回滚副本。
