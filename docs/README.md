# 文档索引

## 部署与迁移

- [快速开始与配置](../README.md)：Docker Compose 部署、常用环境变量、源码构建入口。
- [SQLite → PostgreSQL 迁移](sqlite-to-postgresql.md)：原版 Komga 数据快照、路径映射、离线导入与验证。

## 使用、兼容与运维

- [兼容性与差异](parity.md)：Komga REST、OPDS、KOReader、Mihon、Kobo、搜索及媒体的支持范围与已知限制。
- [搜索与索引维护](search.md)：条件查询、PostgreSQL 全文搜索机制及索引维护任务说明。
- [运行与维护](maintenance.md)：备份、阅读进度并发语义、运行时配置、CORS/OIDC 与媒体边界。
- [监控与指标](monitoring/README.md)：Prometheus/Actuator 指标端点、业务快照说明与 Grafana 面板样例。

## 开发与脚本

- [脚本说明](../scripts/README.md)：前端构建、许可清单收集、健康检查与数据库初始化脚本。
- [贡献指南](../CONTRIBUTING.md)：本地开发环境、测试检查与依赖许可更新说明。
- [AI 协作说明](../AGENTS.md)：仓库结构地图、验证命令与提交约束。

## API 文档

服务运行后可访问 `/swagger/index.html` 查看 Swagger 2 文档。仓库中的 [docs.go](docs.go)、[swagger.json](swagger.json) 和 [swagger.yaml](swagger.yaml) 由 `task backend:swag` 生成，接口覆盖范围以源码注释为准。
