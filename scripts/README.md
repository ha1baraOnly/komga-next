# 脚本说明

以下命令均在仓库根目录运行。完整的 Task 入口以 [Taskfile.yml](../Taskfile.yml) 及 `task --list-all` 为准。

| 脚本 | 说明 |
| --- | --- |
| [webui.sh](webui.sh) | 检查 Node `24.22.2` / npm `12.2.1` 版本，执行 `deps`、`build`、`dev`、`test`、`lint`、`typecheck`、`e2e` |
| [quality/collect_react_licenses.mjs](quality/collect_react_licenses.mjs) | 根据已安装的生产依赖与 `package-lock.json` 生成前端许可清单；说明见[前端许可](../webui/react/licenses/README.md) |
| [quality/go_files.sh](quality/go_files.sh) | 收集用于 Go 格式化检查的源码文件列表 |
| [healthcheck.sh](healthcheck.sh) | 容器健康检查脚本，通过 `wget` 请求本机 `/health` |
| [init-db.sql](init-db.sql) | 初始化 PostgreSQL 所需扩展（Compose 仅在数据卷首次初始化时执行） |

## 常用 Task 命令

- `task webui:deps` / `task webui:build`：安装锁定前端依赖并构建至 `webui/dist/`。
- `task build:full-local`：构建前端并编译嵌入 WebUI 的本机 Go 二进制（需 Go、Node、npm、Task 与 `swag` v1.16.6）。
- `task backend:build-linux LINUX_ARCH=arm64`：交叉编译 Linux ARM64 后端（默认 `amd64`）。

不使用 Task 的直接构建命令见[根 README](../README.md#从源码构建)；离线数据迁移步骤见 [SQLite → PostgreSQL 迁移指南](../docs/sqlite-to-postgresql.md)。
