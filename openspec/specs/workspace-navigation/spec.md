# workspace-navigation Specification

## Purpose
用统一键盘入口帮助用户从工作台、仓库和代码审查等页面定位日常工作，减少重复导航，同时保留原有菜单、普通搜索和服务端访问控制。

## Requirements

### Requirement: 按上下文跳转
已登录用户 SHALL 能够在工作区搜索中使用页面指令和分类检索。
#### Scenario: 本地指令
- **WHEN** 在仓库使用大于号指令或输入提交哈希
- **THEN** 提供权限允许的仓库跳转项，本地指令不查询服务器
#### Scenario: 搜索范围
- **WHEN** 指定仓库、议题或组织分类
- **THEN** 只显示所选分类，旧请求无法覆盖新结果

### Requirement: 列表常用条件
议题和合并请求页面 SHALL 提供个人常用条件快捷入口。
#### Scenario: 筛选
- **WHEN** 已登录用户选择分配给我或由我创建
- **THEN** 使用当前列表已有筛选逻辑并从第一页展示，可恢复全部
