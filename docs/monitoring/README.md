# 监控与指标

应用在 [metrics.go](../../internal/infrastructure/observability/metrics.go) 中注册 `/metrics`、`/actuator/metrics` 与 `/actuator/metrics/:name`（当 metrics provider 初始化成功时由 [app.go](../../internal/app/app.go) 挂载）。

- 这些端点直接挂在根路由上，不经过 `/api` 认证中间件；生产部署请通过反向代理或网络策略限制抓取来源。
- 应用默认不暴露 `pprof` HTTP 路由。

## 业务指标快照

6 项业务总量指标由 [business_snapshot.go](../../internal/infrastructure/observability/business_snapshot.go) 共享统一快照，刷新 TTL 为 60 秒：

- 刷新失败时保留最近一次成功快照并标记 stale；启动后尚未产出完整快照时，不输出业务总量，且 `/actuator/metrics/:name` 查询对应指标返回 `503`。
- 观察书籍数或文件总大小等业务总量时，建议同时查看 `komga_business_snapshot_available`、`komga_business_snapshot_stale`、`komga_business_snapshot_age_seconds` 及刷新失败计数。
- Go runtime、HTTP、后台任务与数据库连接池指标不受此 60 秒快照 TTL 控制。

## Grafana 面板样例

仓库提供开箱即用的运行与业务总览面板：[komga-next-dashboard.json](grafana/komga-next-dashboard.json)（覆盖 CPU、内存、HTTP QPS/延迟/状态码、书库总量、任务队列、SSE 与数据库连接等指标）。

导入后请根据实际 Prometheus 配置调整 `job`、`namespace` 与 `instance` 等标签过滤条件。
