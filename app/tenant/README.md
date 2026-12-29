# 多租户插件

租户和分页排序共用框架的 `provider/db/sqlast`。租户策略先检查全部查询层级，排序只调整标记的结果层。接线和测试见[管理端列表排序](../../LIST_SORTING.md)。

## 数据库与 SQL 范围

在 `conf/database.yaml` 中设置 `driver`。本轮验证使用 PostgreSQL 14、MySQL 8.0 和项目内置的 SQLite 驱动。

| 驱动 | 实现 | 使用限制 |
| --- | --- | --- |
| `pgsql` | 按配置的 schema 解析和重写 PostgreSQL SQL，未指定时使用 public | 仅处理已注册模型和插件支持的语句 |
| `mysql` | 先规范化 GORM 的反引号和问号参数，再重写并恢复参数顺序 | 使用当前数据库。冲突更新支持 GORM 生成的简单赋值、参数和 VALUES 引用 |
| `sqlite` | 使用当前连接，恢复问号参数和反引号，支持 ON CONFLICT | 不处理附加数据库的跨库查询 |

三种驱动共用 PostgreSQL 语法树。业务代码优先使用 GORM 查询和绑定参数。手写 SQL 需同时满足解析器和目标数据库的语法要求。MySQL 专有的多表更新、复杂冲突表达式、SQLite 专有的 INSERT OR REPLACE 等语法不在兼容范围内。不支持的语句可能返回 `tenant.ErrUnsupportedSQL` 或数据库语法错误。

## 开发约定

- 将模型加入子应用的迁移清单。租户模型嵌入 `tenant.Owned` 或声明 `tenant_id` 列。关联表也要注册并迁移对应字段。
- 请求和后台任务通过 `db.WithContext(ctx)` 传递租户上下文。批处理可用 `tenant.Each` 遍历启用的租户。
- 插件负责写入租户字段。复合唯一索引和冲突更新的目标列需保持一致。修改索引时同时检查新库和升级库的实际索引定义。
- DryRun 仅展示 GORM 构造的原始语句。验证最终 SQL 请运行数据库集成测试。

## 测试

在 owl-admin 根目录运行 `go test -count=1 ./app/...`。SQLite 使用内存库。以下变量仅用于专用测试数据库，未设置时跳过对应实库测试。

| 变量 | 连接要求 |
| --- | --- |
| `OWL_TENANT_TEST_DSN` | PostgreSQL DSN，测试会创建并清理独立 schema |
| `OWL_MYSQL_TEST_DSN` | MySQL DSN，启用 parseTime，允许创建临时表 |

单独运行插件测试可用 `go test -count=1 -v ./app/tenant`。
