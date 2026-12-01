# 运行与维护

快速部署与基础环境变量见[根 README](../README.md)，协议与客户端支持范围见[兼容性与差异](parity.md)。

## 备份与健康检查

- 在版本升级、数据库变更或执行离线 SQLite 迁移前，请先备份 PostgreSQL 数据库及需保留的本地数据目录（缩略图、自定义字体等）。
- `GET /health` 与 `GET /actuator/health` 仅用于判断 HTTP 服务进程存活，不检查数据库连接或后台任务队列状态。

## 阅读进度与多端同步

- 内置 Web 漫画与 EPUB 阅读器使用服务端版本号（revision）进行并发冲突检测：同一最新操作的重复重试会幂等确认；若发生过期写入冲突，客户端会放弃依赖旧状态的本地队列并恢复服务端最新进度，不会强行覆盖。
- 浏览器端会尝试把尚未送达的阅读事件持久化到 `localStorage` 并在恢复网络或重新进入时重试；但在禁用/清理浏览器存储、会话失效、永久断网等场景下仍可能无法送达。
- 不携带版本号字段的旧版客户端仍可调用进度接口，其写入顺序会受客户端本地时钟影响。

## 运行配置与设置接口

- 配置项与默认值以 [config.go](../internal/config/config.go) 为准，工作目录中的 `.env` 会覆盖同名进程环境变量。
- 主数据库连接池通过 `DATABASE_MAX_IDLE_CONNS`、`DATABASE_MAX_OPEN_CONNS`、`DATABASE_CONN_MAX_LIFETIME` 控制，默认值分别为 `3`、`10`、`5m`。
- 后台任务队列直接使用主 PostgreSQL 数据库；文件哈希、页哈希与 KOReader 哈希开关均在各书库设置中独立启用。
- `GET /api/v1/settings` 对所有已认证用户开放（非管理员仅返回公共字段），`PATCH /api/v1/settings` 仅限管理员：
  - 通过接口保存的 `serverPort` 会在重启后按配置优先级生效（不会动态变更当前监听端口）。
  - `serverContextPath`、`renewRememberMeKey`、`koboProxy`、`koboPort` 与 `kepubifyPath` 当前不提供对应功能。
- `CORS_ALLOWED_ORIGINS` 接受逗号分隔的完整 origin 白名单；留空时同源及无 `Origin` 请求正常放行，但不允许跨域访问。
- OIDC 为单提供商模式；请确保反向代理传递正确的 Host 与协议，并在身份提供商侧登记实际回调地址。退出 Komga 会话不会同时退出上游身份提供商。

## 搜索与媒体运行边界

- 全文搜索依赖 PostgreSQL 持久搜索文档与 GIN 索引，具体维护方式见[搜索与索引维护](search.md)。
- 修改 `EPUB_DIVINA_LETTER_COUNT_THRESHOLD` 后不会自动重新分析已入库书籍，如需对已有书籍生效请手动触发重新分析。
- 从原版 Komga SQLite 导入数据会重置派生的 KOReader 哈希；如需启用 KOReader 同步，在对应书库开启 `hashKoreader` 后通过扫描与后台任务重新计算即可，详见[迁移指南](sqlite-to-postgresql.md)。
