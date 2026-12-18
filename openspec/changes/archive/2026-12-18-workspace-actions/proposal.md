# Proposal

## Why
管理员难以在保存前判断规则能否命中，也无法集中核对多个仓库的模板。开发者跨页面查提交、找议题和审查代码时需要多次切换菜单。

## What Changes
- 通知模板支持本地样例推演、使用情况、重复目标提醒、批量切换与恢复独立配置。
- 扩展全站搜索的页面指令、按类型检索和仓库内快速跳转，保留普通搜索和原有入口。
- 在议题、合并请求列表提供常用筛选捷径。

## Capabilities
### New Capabilities
- `notification-management` 管理通知模板的预览、绑定与诊断。
- `workspace-navigation` 跨页定位与项目列表筛选。

- `engineering-workflow` 开发、验收和本地发布规范。
- `platform-compatibility` 来源、存储与运维边界。

### Modified Capabilities

## Impact
Go 服务、管理员路由、工作区与列表模板、TypeScript、中英文文案和帮助。沿用现有权限、存储与搜索服务。
