<div align="center">

<img src="webui/react/src/assets/logo.svg" width="84" height="84" alt="Komga Next" />

# Komga Next

**以 [Komga](https://komga.org/) 为兼容目标的自托管漫画、杂志与电子书媒体服务器**

Go `1.26` · PostgreSQL · React + shadcn/ui · 无 CGO 单二进制部署

[界面预览](#界面预览) · [核心特性](#核心特性) · [快速开始](#docker-compose-快速开始) · [协议兼容](#客户端与协议支持) · [数据迁移](#从原版-komga-迁移) · [常用配置](#常用配置)

<br />

<img src="docs/assets/dashboard-dark.webp" alt="Komga Next 首页与继续阅读（暗色 Catppuccin Mocha）" width="100%" />

</div>

> [!NOTE]
> 本项目为独立实现的非官方项目，不承诺与上游 Komga 的全部接口、细节或客户端行为完全一致。接口边界、权限与已知差异见[兼容性与差异](docs/parity.md)。

## 核心特性

| 方向 | 说明 |
| --- | --- |
| **架构与部署** | Go 后端 + PostgreSQL 存储 + React/shadcn/ui 前端，支持通过 `embed_ui` 嵌入为单个无 CGO 二进制文件 |
| **书库与阅读** | 书库扫描、系列/收藏/阅读列表管理、元数据与阅读进度同步，内置漫画（单页/双页/条漫）、EPUB 与 PDF Web 阅读器 |
| **主题与交互** | 内置暗色（Catppuccin Mocha）与浅色（Catppuccin Latte）主题，提供清晰分层的系列与书籍详情页 |
| **协议与迁移** | 支持 OPDS v1.2/v2、Mihon/Tachiyomi、KOReader 与单提供商 OIDC，内置 `komga-next migrate-sqlite` 离线迁移工具 |

## 界面预览

| 系列详情（浅色 Catppuccin Latte） | 书籍详情（暗色 Catppuccin Mocha） |
| :---: | :---: |
| ![系列详情（浅色 Catppuccin Latte）](docs/assets/series-light.webp) | ![书籍详情（暗色 Catppuccin Mocha）](docs/assets/book-dark.webp) |

<p align="center">
  <img src="docs/assets/reader-dark.webp" alt="Web 漫画阅读器（暗色）" width="100%" />
  <br />
  <sub>Web 漫画阅读器 — 顶部工具栏、快捷键与底部页码进度条</sub>
</p>

## Docker Compose 快速开始

需要 Docker 和 Docker Compose。根目录的 [docker-compose.yml](docker-compose.yml) 会从源码构建应用镜像并启动 PostgreSQL 18。

1. 克隆仓库，并准备书库目录（默认使用当前目录下的 `./comics`）：

   ```bash
   mkdir -p comics
   ```

2. 在仓库根目录创建或编辑 `.env`，设置强随机密钥（请妥善保存以便后续启动沿用）：

   ```dotenv
   POSTGRES_PASSWORD=replace-with-a-strong-database-password
   JWT_SECRET=replace-with-a-long-random-secret
   # COMICS_DIR=/absolute/path/to/comics
   # KOMGA_PORT=25600
   ```

3. 构建并启动：

   ```bash
   docker compose up -d --build
   docker compose logs -f komga
   ```

访问 `http://localhost:25600`（如修改了 `KOMGA_PORT` 则使用对应端口），按界面提示创建首个管理员账号，再以容器内路径 `/comics` 添加书库并扫描。

<details>
<summary>部署注意事项</summary>

- 容器内应用以 UID/GID `1000` 运行，挂载的媒体目录需对其可读。
- Compose 使用命名卷保存数据库、应用数据、配置与缓存；升级或迁移前请先做好备份。
- PostgreSQL 卷初始化后，修改 `.env` 中的 `POSTGRES_PASSWORD` 不会自动更新已有数据库账号密码，需同步在数据库中修改。
- `GET /health` 与 `/actuator/health` 仅反映 HTTP 进程存活，不检测数据库或后台任务状态。

</details>

## 客户端与协议支持

| 客户端 / 功能 | 支持范围 |
| --- | --- |
| **OPDS** | 支持 v1.2 Atom（`/opds/v1.2/catalog`）与 v2 JSON（`/opds/v2/catalog`） |
| **Mihon / Tachiyomi** | 实现主要 Komga REST 与媒体接口 |
| **KOReader** | 支持基于 API key 的进度同步 |
| **Kobo** | 不支持；已注册的 Kobo 路由在认证和角色检查后统一返回 `503` |
| **Updates / Announcements** | 当前版本未提供上游更新检查与公告拉取；对应接口返回空数组 |
| **全文搜索** | 基于 PostgreSQL 全文搜索实现，与上游 Lucene 的分词与排序存在差异 |

详细接口边界、权限与已知差异见[兼容性与差异](docs/parity.md)。

## 从原版 Komga 迁移

主二进制与 Docker 镜像内置 `komga-next migrate-sqlite` 子命令，可将原版 Komga 的 `database.sqlite` 与 `tasks.sqlite` 离线导入 PostgreSQL（以 **Komga `v1.28.0`** 为验证基线，更高版本不保证实时兼容）：

1. 先生成一致的 SQLite 快照，并备份目标 PostgreSQL 数据库；
2. 使用 `dry-run` 验证路径映射（`--path-map`）与转换报告；
3. 确认无误后执行 `apply`（默认清空目标应用表后导入，切勿指向正在使用的生产库）。

完整步骤、参数说明与导入后校验见 [SQLite → PostgreSQL 迁移指南](docs/sqlite-to-postgresql.md)。

## 常用配置

使用 Docker Compose 时，通常只需配置 `COMICS_DIR`、`KOMGA_PORT`、`POSTGRES_PASSWORD` 和 `JWT_SECRET`。独立部署时可复制 [.env.example](.env.example) 为 `.env`，连接已创建的 PostgreSQL 数据库（应用会自动执行 schema 迁移，但不会自动创建数据库）。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `SERVER_HOST` / `SERVER_PORT` | `0.0.0.0` / `25600` | HTTP 监听地址与端口（Compose 容器内使用 `8080`） |
| `DATABASE_HOST` / `DATABASE_PORT` | `localhost` / `5432` | PostgreSQL 地址与端口 |
| `DATABASE_NAME` / `DATABASE_USER` | `komga` / `postgres` | 目标数据库名与账号 |
| `DATABASE_PASSWORD` / `DATABASE_SSLMODE` | 空 / `disable` | 数据库密码与 TLS 模式 |
| `JWT_SECRET` / `JWT_EXPIRATION` | 必填 / `24h` | 会话 JWT 签名密钥与有效期 |
| `DATA_DIR` | `./data` | 应用数据根目录（容器内为 `/data`） |
| `THUMBNAILS_DIR` / `FONTS_DATA_DIRECTORY` | `$DATA_DIR/thumbnails` / `$DATA_DIR/fonts` | 缩略图与自定义字体目录 |
| `CORS_ALLOWED_ORIGINS` | 空 | 允许跨域的完整 origin 列表（逗号分隔）；同源访问无需配置 |
| `STATIC_PATH` | 空 | 指定外部 WebUI 构建目录；留空时使用内嵌前端 |
| `TASK_POOL_SIZE` | `1` | 后台任务并发槽位数（有效范围 `1..16`） |

工作目录中的 `.env` 会覆盖同名进程环境变量；完整配置项与默认值以 [config.go](internal/config/config.go) 为准。

服务支持单提供商 OIDC：配置 `OIDC_ISSUER_URI`、`OIDC_CLIENT_ID`、`OIDC_CLIENT_SECRET` 和 `OIDC_REDIRECT_URI`，并在身份提供商侧登记回调路径 `/login/oauth2/code/{registrationId}`。反向代理需正确透传 Host 与协议（OPDS 链接的代理说明见[兼容性与差异](docs/parity.md#opds)）。

## 从源码构建

环境要求：Go `1.26.6`、Node `24.22.2`、npm `12.2.1`。在仓库根目录运行以下命令可构建包含嵌入式 WebUI 的本机单二进制文件：

```bash
./scripts/webui.sh deps
./scripts/webui.sh build
CGO_ENABLED=0 go build -tags='go_json,embed_ui' -o komga-next ./cmd/komga
./komga-next
```

前端构建产物输出到 `webui/dist/`，并通过 `embed_ui` 标签打入 Go 二进制。如果安装了 [Task](https://taskfile.dev/) 和 `swag` v1.16.6，也可直接运行 `task build:full-local`，或执行 `task --list-all` 查看其他构建与测试任务。

服务启动后可访问 `/swagger/index.html` 查看 Swagger 2 接口文档。

## 文档与贡献

- [文档索引](docs/README.md)：兼容性、迁移、搜索、运维与监控指南。
- [脚本说明](scripts/README.md)：构建、许可生成与辅助脚本入口。
- [贡献指南](CONTRIBUTING.md)：开发环境、测试命令与提交说明。

## 许可证

本项目基于 [MIT 许可证](LICENSE) 发布。上游归属及 Go / 前端第三方依赖的完整许可说明见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
