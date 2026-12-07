# 数据权限

owl-admin 的数据权限按角色的「数据范围」决定一个登录用户能看到哪些部门的数据。它只约束业务数据，不约束系统配置。所有新接口都应当按本文的方式接入，不要自己另写一套过滤。

## 五种范围

角色上的 `data_scope`：

| 值 | 名称 | 可见范围 |
| --- | --- | --- |
| 0 | 未指定 | 按「全部数据」处理，兼容老数据 |
| 1 | 全部数据 | 不附加任何条件 |
| 2 | 自定义部门 | 只勾选的部门，不展开下级 |
| 3 | 本部门 | 用户所属部门 |
| 4 | 本部门及下级 | 用户所属部门及其全部下级 |
| 5 | 仅本人 | 本人创建、负责或被指派的记录 |

多角色取并集：任一启用角色是全部数据就不限制；部门范围合并去重；仅本人与部门范围用 OR 连接。停用角色不参与。没有任何启用角色时只能看自己。超管始终不受限制。

范围解析在 `owl-admin/app/service/data_scope.go`：

- `DataScopeService.ResolveActor(ctx)` 读取当前登录用户并解析范围，第二个返回值表示「是否有登录用户」，内部调用与测试没有登录用户时不套范围。
- `DataScope` 携带 `Unrestricted`、`UserID`、`DeptIDs`、`IncludeSelf`。

## 按表有没有部门列选择方法

| 情况 | 方法 |
| --- | --- |
| 表上有部门列（如巡检对象的 `dept_id`） | `scope.Apply(tx, "dept_id", "creator_id")` |
| 记录挂在用户上，没有部门列 | `scope.ApplyUserColumn(tx, "user_id")` |
| 查询的是 `admin_user` 本身 | `scope.ApplyUsers(tx)` |
| 内存里已有结果（如 Redis 会话） | `DataScopeService.VisibleUserIDs(ctx, scope)`，返回 nil 表示不限制 |
| 判断单个对象 | `scope.AllowsUser(userID, deptIDs)` / `scope.AllowsDept(deptID)` |

`ApplyUserColumn` 生成的 SQL 形如：

```sql
user_id IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN (...)) OR user_id = ?
```

没有任何可用条件时是 `WHERE 1 = 0`，不会退化成全量。

`admin_user` 之外的管理端表都没有部门列，所以只能按「记录上的用户 → 该用户所属部门」过滤，这就是 `ApplyUserColumn` 存在的理由。

## 哪些接口受数据范围约束

| 模块 | 接口 | 过滤依据 |
| --- | --- | --- |
| 用户 | `GET /users`、`GET /users/{id}`、`PUT /users/{id}`、`DELETE /users/{id}`、`PUT /users/{id}/status`、`PUT /users/{id}/reset`、`PUT /users/{id}/avatar`、`GET/POST /users/{id}/roles`、批量删除/停用/分配 | 目标用户是否在范围内 |
| 用户 | 创建、更新、批量导入 | 归属部门必须在范围内；受限用户不能建无部门用户 |
| 部门 | `GET /dept` | 只返回范围内部门；父节点被过滤时该节点重新挂到根，前端仍按树渲染 |
| 部门 | 新增、修改、删除 | 目标部门与父部门必须在范围内；受限用户不能建根部门 |
| 部门成员 | `GET /dept/{id}/users` | 部门在范围内，且成员在范围内 |
| 用户组 | `GET /user-groups/{id}/users` | 组成员按范围过滤，计数同步收窄 |
| 审计 | `POST /monitor/login-logs`、`POST /monitor/operation-logs` | 日志上的 `user_id` |
| OAuth | `GET /oauth-grants` | 授权记录的 `user_id` |
| SSO | `GET /sso-sessions`、`DELETE /sso-sessions/{sid}` | 会话所属用户；下线前校验 |
| 条款 | `GET /legal/events` | 同意记录的 `user_id` |
| 通知 | `GET /notify/messages`、`GET /notify/messages/{id}` | 发送人范围内，或接收人范围内 |
| 通知 | `GET /notify/deliveries`、`GET /notify/deliveries/{messageId}` | 接收人 `user_id` |
| 通知 | `GET /notify/schedules`、取消/立即发送/重试 | 定时任务的发送人 |
| 通知 | `GET /notify/recipient-options`、`GET /notify/audience-options`、`POST /notify/audience-estimate` | 候选人与部门树收窄 |
| 通知 | `POST /notify/messages` | 解析出的接收人必须都在范围内 |

## 不受数据范围约束

这些是平台配置或运行设施，没有部门归属，收窄会破坏授权与运维：

- 菜单、接口、字典、系统配置、省市区
- 角色列表与角色选项（否则无法完成授权）
- 用户组列表、岗位列表
- OAuth 客户端、APP 版本
- 定时任务与执行记录（`/scheduler/*`）
- 事件发件箱与收件箱
- 公告列表与公告已读情况（管理员配置能力，按你的选择保持全员）

## 新增接口怎么做

1. 找到能代表「这条记录属于谁」的列：优先部门列，其次用户列。
2. 在服务层解析一次范围，不要每个仓储各解析一次：

```go
scope, ok, err := i.dataScope.ResolveActor(ctx)
if err != nil {
    return err
}
if ok {
    scope.ApplyUserColumn(tx, "user_id")
}
```

3. 详情类接口先用 `ensureUsersInScope` / `AllowsDept` 校验，再返回数据，避免通过详情绕过列表过滤。
4. 写操作先校验归属部门或目标用户在范围内，再落库。
5. 带分页的查询过滤条件要加在 `Count` 与 `Find` 共用的那层 `*gorm.DB` 上，保证总数与列表一致。
6. 内存过滤（如 Redis 会话）用 `VisibleUserIDs`，返回 nil 表示不限制。

## 已知边界

- 通知消息的可见性按「发送人在范围内」或「接收人在范围内」判断。受限管理员能看到范围外发送、但发给范围内人的消息，这是有意为之，否则收件人看不到自己收到的通知。
- 部门树过滤后不再显示上级部门；需要全局视角的账号应配置「全部数据」。
- 数据范围依赖 `admin_user_dept`，用户没有归属部门时只能通过「仅本人」看到自己的数据。
