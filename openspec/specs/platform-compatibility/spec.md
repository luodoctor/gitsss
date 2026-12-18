# platform-compatibility Specification

## Purpose
明确 GitSSS 对已部署实例、客户端、数据与离线环境的兼容责任。规范保存升级边界和验收条件，历史设计中的一次性实施任务不再作为现行要求。

## Requirements

### Requirement: 平台来源与边界
GitSSS MUST 使用统一的产品入口、账户和仓库模型，保留来源与许可信息。
#### Scenario: 更新平台
- **WHEN** 同步上游实现
- **THEN** 核对 Gitea v1.27.1 快照 a62dfffbe7d3a454c2f2d3c4b2788ba432724a5f 和独立 runner 模块的 Gitea Runner v1.0.8 来源，保留 LICENSE、NOTICE、runner/LICENSE 和原有版权。排除上游 Git 元数据、CI、Agent 说明与产品 README。生产代码不导入 Gitea 应用模块。模块为 github.com/neko233-com/gitsss，命令为 gitsss。
- **AND** 保留组织与团队授权、任务看板、审批、保护分支、CODEOWNERS、合并请求模板、制品、标签与检查后合并等协作行为。新功能复用现有入口、权限与模型。前端插件位于 custom/public/assets/plugins/，后端不执行插件。

### Requirement: 数据和协议
系统 MUST 保持 Git 协议、数据库迁移、路径、API、Git LFS、Actions 工作流目录、配置键与环境别名的兼容性。
#### Scenario: 更新存储
- **WHEN** 修改 Git、LFS、本地、S3、MinIO、Azure、包、制品、日志或数据库
- **THEN** 默认只追加。重构前记录受影响标识与消费者、容量和性能、迁移、回滚与新旧行为证据。新增存储驱动或观测需要本机验证 CGO 和纯 Go SQLite。数据库保留上游迁移标识，扩展使用 gitsss_schema_version。保留 GITEA_TEST_E2E_* 别名。
- **AND** data/gitsss/layout.json 布局 v1 只能增加 reserved 键或在 data/gitsss/extensions/<id>/ 新增文件。升级不得移动、重命名、重打包或改写裸仓库、对象、引用及 LFS 字节。未知 layout_version 停止且不写这些目录。仅布局兼容变更可换回原二进制，数据库升级另按备份恢复。
#### Scenario: 影响客户端
- **WHEN** 改动 Git 或大文件路径
- **THEN** 验证真实 clone、checkout、fetch、push、协议 v0/v1/v2、浅克隆、部分克隆、LFS、Range 及恢复。大二进制优先 Git LFS，保留写入准入、空间保护及运维观测。

### Requirement: 安装与接管
部署和演练 MUST 保护源站、授权数据和现有客户端。
#### Scenario: 离线与并行
- **WHEN** 新装或升级
- **THEN** 以现行配置为准，新装默认端口 5030，显式配置优先。源站仍服务时不得自动切换 3000。启动、仓库、迁移和已支持的 Actions 可离线运行。运行时与内置动作校验摘要，不自动下载未知动作。集成 Runner 在独立标签演练，保留外部 Runner 授权。镜像变更验证 Linux 两种架构。
#### Scenario: 数据迁移
- **WHEN** 从在线源站迁移
- **THEN** gitsss import-gitea-http 默认仅输出 JSON 计划，读取受保护的令牌或权限 0600 的密码文件。显式 --apply 前独立演练和备份，最终冻结选定仓库写入，使用独立目标。核对账号状态和首次改密、组织所有权、团队和直接权限、默认分支、refs、对象、LFS、协作数据与附件。原凭据等数据库专属状态用停写卷副本接管，升级数据库回退需恢复完整备份。
- **AND** 检查健康、原站 SSH 授权、克隆、推送和最终链接。HTTP 导入范围与脚本依照仓库对应操作手册和实际命令帮助。证据与回滚版本单列。
#### Scenario: 空间管理
- **WHEN** 清理对象或使用组织共享
- **THEN** gitsss admin lfs-gc 默认只扫描，显式 --apply 才清理。默认保留 168 小时，小于 24 小时需 --force。gitsss admin org-share 在独立目录管理文件，不写 Git 或 LFS，默认每组织 100 GB、30 天到期，上传前检查配额和预留空间。管理员接口仍需对应授权。
