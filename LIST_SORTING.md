# 管理端列表排序

用户点击列标题可以按筛选后的完整结果升序、降序或取消排序。切换排序后回到第一页。记录值相同时，保留原有次序并在需要时补充唯一键。取消后恢复原默认顺序。

## 接口约定

请求传 `sortField` 和 `sortOrder`，例如 `GET /api/v1/users?page=1&pageSize=20&sortField=createdAt&sortOrder=desc`。方向仅接受 `asc`、`desc`。取消排序时省略这两个参数。日志接口使用原有的 JSON 请求体。接口的权限、筛选和分页参数保持原状。

分页响应顶层的 `sortableFields` 返回当前列表允许的逻辑键。没有数据时也返回名单。前端把它与当前列的 `prop` 取交集，勾选、序号和操作列没有排序入口。后端复用同一份名单校验请求并解析实际 SQL 输出列，拒绝外部传入的表名、表达式或非法方向。

基础列表的规则在 [list_sort.go](app/handle/v1/list_sort.go)，通知规则在 [通知 list_sort.go](app/notification/handle/v1/list_sort.go)。框架开发方式见 Owl 仓库的 `docs/10-result-sort.md`，表格绑定方式见 Owl UI 仓库的 README。

## 逐页验收清单

路径以 `/api/v1/` 为前缀。两个日志接口使用 POST，其余使用 GET。箭头表示默认升降序。以下按视图列出需要测试的字段，非数据列统一排除。

| 视图 | 接口 | 排序键 | 默认顺序 | 例外和字段含义 |
| --- | --- | --- | --- | --- |
| 用户管理 | `users` | nickname、sex、phone、source、status、createdAt | 创建时间↓ | 角色、部门为多值关联。用户列按昵称排序。 |
| 角色 | `roles` | name、status、remark、createdAt、dataScopeName | 创建时间↓ | 数据范围按枚举值排序。 |
| 用户组 | `user-groups` | name、sort、status、remark、createdAt | 排序值↑、主键↑ | — |
| 岗位 | `position` | name、remark、status、createdAt | 创建时间↓ | — |
| 字典 | `dict` | name、type、status、desc、sort | 排序值↑、主键↑ | 仅字典主表分页。 |
| 应用版本 | `app-versions` | version、versionName、apkType、apkUrl、content、status、createTime | 主键↓ | 后端时间字段使用 createTime。 |
| 租户 | `tenants` | code、name、contactName、contactPhone、status、remark、createdAt | 平台优先、创建时间↓、编码↑ | 租户超管在分页后补齐。 |
| 组织授权 | `tenant-managers` | username、nickname、phone、status、updatedAt | 最近更新↓、用户键↓ | 组织为多值，备注取自授权明细。状态和时间按完整授权汇总。 |
| 登录日志 | `monitor/login-logs` | userName、ip、userAgent、loginTime | 登录时间↓、创建时间↓ | 地点缺少返回字段。 |
| 操作日志 | `monitor/operation-logs` | userName、userType、method、path、apiName、costMs、userAgent、ip、status、createdAt | 创建时间↓ | 租户名称后补，请求正文不开放。 |
| 事件发件箱 | `events/outbox` | eventType、eventId、source、subject、priority、status、retryCount、createdAt、publishedAt | 主键↓ | — |
| 事件收件箱 | `events/inbox` | eventId、consumerGroup、status、processedAt、createdAt、errorMsg | 主键↓ | — |
| 定时任务 | `scheduler/jobs` | name、ownerApp、cron、lastRunAt、runCount、status | 来源↑、主键↑ | — |
| 执行记录 | `scheduler/runs` | jobName、triggerType、status、plannedAt、startedAt、durationMs、attempt、errorMsg | 主键↓ | — |
| 条款 | `legal/documents` | name、key、status、kindLabel | 主键↓ | 当前版本和所在场景后补。 |
| 条款版本 | `legal/versions` | version、title、publishedAt、statusLabel、changeLabel | 主键↓ | 状态及变更标签按原字段排序。 |
| 条款场景 | `legal/scenes` | name、key、kindLabel | 主键↓ | 条款摘要后补。 |
| 同意记录 | `legal/events` | documentName、version、createdAt、actionLabel、sceneName | 主键↓ | 用户标签由多项数据组合。 |
| 公告 | `notify/announcements` | title、level、displayMode、targetScope、status、startAt、endAt | 主键↓ | — |
| 消息类型 | `notify/types` | name、code、kind、status | 主键↓ | 默认渠道为数组。 |
| 消息模板 | `notify/templates` | typeCode、title、link | 主键↓ | 类型按编码排序。 |
| 发送记录 | `notify/deliveries` | title、kind、successCount、failedCount、channelCount、senderName | 最大投递键↓ | 投递和异常分别按成功数和失败数排序。 |
| 定时发送 | `notify/schedules` | title、kind、planAt、audienceSummary、status | 计划时间↓、主键↓ | 渠道为数组。 |
| 我的消息 | `notify/my/inbox` | title、typeName、kind、readStatus、todoStatus、dueAt、createdAt | 收件记录键↓ | 接收人列表后补。 |
| 消息记录 | `notify/messages` | title、kind、typeName、readCount、todoPending、deliveryFailed、senderName、createdAt | 消息键↓ | 接收人列表后补。接收 / 已读按已读数排序。 |

## 回归验证

- 在本仓库运行 `go test -count=1 -v ./app/handle/v1 ./app/notification/handle/v1 -run 'PageSorting|EmptyDeliverySortMetadata'`。测试使用内存 SQLite 和真实处理器。每个字段分别按两个方向查询，再按每页一条逐页对照完整列表，并检查默认顺序和声明的字段。
- 通过 `go test -count=1 ./app/...` 验证租户、数据范围及应用逻辑。三种数据库的运行条件见[租户测试说明](app/tenant/README.md#测试)。不使用开发库作为专用测试库。
- 在 `frontend/admin` 运行 `node --experimental-strip-types --test src/views/latestRequest.test.ts` 和 `pnpm build`。用支持 TypeScript 类型擦除的 Node.js 版本。界面检查包括快速连续点击、列顺序和显隐、筛选为空、排序后翻页与取消。
