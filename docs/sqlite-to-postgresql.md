# 从原版 Komga SQLite 迁移至 PostgreSQL

Komga Next 仅支持 PostgreSQL，并在主二进制与 Docker 镜像中内置纯 Go（`CGO_ENABLED=0`）离线迁移子命令 `komga-next migrate-sqlite`（源码入口 `go run ./cmd/sqlitepg-migrate` 使用同一套实现与参数）。

本文说明如何将原版 Komga 的 SQLite 数据（`database.sqlite` 与 `tasks.sqlite`）离线导入到 PostgreSQL。

> **上游版本基线**：当前迁移器以原版 Komga **`v1.28.0`** 的 SQLite 表结构为验证基线（主库 Flyway 迁移至 `V20260921111319`，任务库至 `V20231013114850`）。
> - 低于 `v1.28.0` 的旧库，建议先升级到 `v1.28.0` 并启动完成其自身迁移后再导出快照；
> - 高于 `v1.28.0` 的后续版本若上游变更 SQLite schema，**不保证实时兼容**，正式导入前请务必先执行 `dry-run` 核验报告。

## 迁移与归档范围

- **导入至 PostgreSQL**：
  `library`（含排除规则、ComicInfo/EPUB/扫描开关）、`user`（角色、授权书库、年龄与标签限制）、`user_api_key`、`authentication_activity`、`series`、`series_metadata`、`book`（规范化 `one_shot`）、`book_metadata`、`book_metadata_aggregation`（含作者与标签关系）、`media`（含页宽高、文件列表与解压后的 EPUB 扩展）、`read_progress`（含解压后的 Readium `locator`）、`collection`、`readlist` + `readlist_book`、`thumbnail_book`、`thumbnail_series`、`thumbnail_collection`、`thumbnail_readlist`、`historical_event`、`sidecar`、`sync_point*`、`page_hash_known`（含 `delete_count` 与 `last_modified`）、`page_hash_thumbnail`、`server_settings`、`client_settings_*`。
- **导入时主动重置**：
  `book.file_hash_koreader` 会写入空字符串而非直接复制。该字段属于 KOReader 的 partial-MD5 派生缓存而非用户数据；在对应书库启用 `hashKoreader` 后，可通过正常扫描与后台任务重新计算。
- **仅归档到 `<out-dir>/archive/*.ndjson`（不导入数据库）**：
  `announcements_read`、`read_progress_series`、`sync_point_book_removed_synced`、`sync_point_readlist_removed_synced`、`book_projection`、`main_flyway_schema_history`（来自 `database.sqlite`）、`tasks_flyway_schema_history`（来自 `tasks.sqlite`）以及 `tasks_task`（任务队列语义与上游不同）。

---

## 1. 获取一致的 SQLite 快照

原版 Komga 默认以 WAL 模式打开 SQLite。服务运行期间直接复制 `database.sqlite` 可能会遗漏 `-wal` 中已提交的数据或得到不一致的快照。

### 方式 A：停止原版 Komga 后备份（推荐）

1. 正常停止原版 Komga 容器或进程，使 WAL 完成 checkpoint。
2. 备份配置目录中的 `database.sqlite`、`tasks.sqlite`（以及可能存在的 `-wal` / `-shm` 文件）。

### 方式 B：使用 `sqlite3` 在线备份

如果暂无法停机，请先暂停扫描等重写入操作，再使用 `sqlite3` 导出快照：

```bash
mkdir -p /tmp/komga-snapshot
sqlite3 /path/to/komga/config/database.sqlite ".backup '/tmp/komga-snapshot/database.sqlite'"
sqlite3 /path/to/komga/config/tasks.sqlite ".backup '/tmp/komga-snapshot/tasks.sqlite'"
```

`komga-next migrate-sqlite` 以只读模式（`mode=ro`、`query_only=1`）打开 SQLite，不会修改源文件。注意两次在线 `.backup` 不是跨库原子快照；对跨库一致性有严格要求时请先停机再备份。

---

## 2. 规划路径映射（`--path-map`）

原版 Komga 以 `file://` URI 存储路径（例如 `file:///data/comics/Series%20(2024)/Vol%201.cbz` 或 `file:///C:/Comics/...`）。

- 不指定 `--path-map` 时，迁移器会将 `file://` URI 解码为规范正斜杠路径并原样保留。
- 通过可重复的 `--path-map <src_prefix>=<dst_prefix>` 参数，可按最长路径段前缀重写 `library.root`、`series.url`、`book.url`、`sidecar.url`、`sidecar.parent_url`、`thumbnail_book.url` 和 `thumbnail_series.url`：

```bash
# 容器挂载路径从 /comics 变为 /mnt/media/comics
--path-map "/comics=/mnt/media/comics"

# 多书库或子目录（最长前缀优先）
--path-map "/comics=/mnt/media/comics" \
--path-map "/comics/special=/fast-ssd/special"

# 从 Windows 宿主迁移至 Linux / Docker
--path-map "C:\Media\Comics=/data/comics"
```

未命中任何 `--path-map` 规则的路径会原样保留，并在输出报告 `summary.md` / `summary.json` 中给出警告汇总。

---

## 3. 执行只读预检（`dry-run`）

`dry-run` 对 PostgreSQL 严格只读：目标库为空时不会创建任何表，同时会完整校验源表结构、`file://` 解码、`--path-map` 规则与行级转换。

### 使用单二进制

以下示例假设 `komga-next` 位于 `PATH` 中（当前目录二进制请改为 `./komga-next`）：

```bash
export PG_DSN="host=localhost port=5432 user=komga password=komga dbname=komga sslmode=disable"

komga-next migrate-sqlite dry-run \
  --sqlite-main /tmp/komga-snapshot/database.sqlite \
  --sqlite-tasks /tmp/komga-snapshot/tasks.sqlite \
  --pg-dsn "$PG_DSN" \
  --path-map "/comics=/mnt/media/comics" \
  --out-dir ./migration-dry-run
```

### 使用 Docker Compose

先执行 `docker compose build komga` 构建镜像，确保 PostgreSQL 已启动且没有应用实例正在写入目标库。将快照放入 `./migration-snapshot`，并准备 UID/GID `1000` 可写的输出目录 `./migration-out`：

```bash
docker compose stop komga
docker compose up -d postgres
docker compose run --rm \
  -v "$(pwd)/migration-snapshot:/snapshot:ro" \
  -v "$(pwd)/migration-out:/out" \
  komga \
  migrate-sqlite dry-run \
  --sqlite-main /snapshot/database.sqlite \
  --sqlite-tasks /snapshot/tasks.sqlite \
  --path-map "/old/comics=/comics" \
  --out-dir /out/dry-run
```

先仔细核对输出目录中的 `summary.md`、`summary.json` 以及 `failures.ndjson`（仅发生映射错误时生成），确认无误后再执行 `apply`。

---

## 4. 执行正式导入（`apply`）

准备一个空的 PostgreSQL 数据库（或可覆盖的同版本 `komga-next` 目标库）：

- **Schema 校验**：`apply` 要求目标库要么完全为空（此时默认开启的 `--init-schema` 会通过 `goose` 初始化 schema），要么其 `goose_db_version` 与当前二进制内置版本完全一致；若存在未托管表或版本不匹配会立即中止。
- **目标库清空行为**：默认会在导入前对全部应用表执行 `TRUNCATE ... CASCADE`（包括 `task`、`book_search_document`、`series_search_document`、`search_document_activation`、`read_progress_state`、`scan_session`、`series_metadata_refresh_intent`、`page_hash_thumbnail` 等派生/运行表）。指定 `--skip-reset-target` 可跳过 `TRUNCATE`，但此时**要求所有目标表本身已为空**，否则中止。
- **输出目录保护**：每次运行请指定新的 `--out-dir`，迁移器不会覆盖已有的 `archive/*.ndjson` 文件。

```bash
komga-next migrate-sqlite apply \
  --sqlite-main /tmp/komga-snapshot/database.sqlite \
  --sqlite-tasks /tmp/komga-snapshot/tasks.sqlite \
  --pg-dsn "$PG_DSN" \
  --path-map "/comics=/mnt/media/comics" \
  --out-dir ./migration-apply
```

使用 Docker Compose 时，将第 3 步命令中的 `dry-run` 替换为 `apply` 并更换新的 `--out-dir`（如 `/out/apply`）。任意行写入失败时进程返回非零退出码，详情记录在 `<out-dir>/failures.ndjson`。

### 参数与环境变量说明

```text
Usage: komga-next migrate-sqlite <dry-run|apply> [flags]
```

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--mode` | 首个位置参数 | 未通过位置参数指定时，显式设置 `dry-run` 或 `apply` |
| `--sqlite-main` | 必填 | 原版 Komga 的 `database.sqlite` 路径 |
| `--sqlite-tasks` | 必填 | 原版 Komga 的 `tasks.sqlite` 路径 |
| `--pg-dsn` | 读取环境变量 | PostgreSQL DSN；未传时依次回退 `PG_DSN`、`DATABASE_URL`，或 `DATABASE_HOST` / `DATABASE_PORT`（`5432`）/ `DATABASE_NAME` / `DATABASE_USER` / `DATABASE_PASSWORD` / `DATABASE_SSLMODE`（`disable`） |
| `--path-map` | 无 | 可重复的路径前缀重写规则 `<src_prefix>=<dst_prefix>` |
| `--out-dir` | `temp/migration/<mode>-<timestamp>` | `summary.json`、`summary.md`、`failures.ndjson` 与 `archive/*.ndjson` 的输出目录 |
| `--batch-size` | `1000` | 批量写入大小提示 |
| `--skip-reset-target` | `false` | `apply` 时跳过 `TRUNCATE`（仅目标表全为空时允许） |
| `--init-schema` | `apply` 为 `true`，`dry-run` 为 `false` | 对空库通过 `goose` 初始化 schema（`dry-run` 模式禁止开启） |

---

## 5. 启动 `komga-next` 并校验

### 首次启动自动初始化

使用导入后的 PostgreSQL 启动 `komga-next`，启动迁移器（[migrator.go](../internal/infrastructure/database/migrator.go)）会自动完成：

1. 回填并校验 `book_search_document` 与 `series_search_document` 覆盖率；
2. 执行 `ANALYZE`，创建并校验两个全文 GIN 索引（`idx_book_search_document_gin`、`idx_series_search_document_gin`）；
3. 写入 `search_document_activation` 标记以激活全文搜索。

导入的 `read_progress` 记录会在首次读取或更新时按需初始化其 `read_progress_state` 版本号（`0`）。

### 数据库校验

```bash
psql "$PG_DSN" -Atc "SELECT count(*) FROM library;"
psql "$PG_DSN" -Atc "SELECT count(*) FROM series;"
psql "$PG_DSN" -Atc "SELECT count(*) FROM book;"
psql "$PG_DSN" -Atc "SELECT count(*) FROM book WHERE one_shot IS NULL;"
psql "$PG_DSN" -Atc "SELECT count(*) FROM book WHERE url LIKE 'file://%';"
psql "$PG_DSN" -Atc "SELECT count(*) FROM library WHERE root LIKE 'file://%';"
psql "$PG_DSN" -Atc "SELECT count(*) FROM series WHERE url LIKE 'file://%';"
psql "$PG_DSN" -Atc "SELECT count(*) FROM sidecar WHERE url LIKE 'file://%' OR parent_url LIKE 'file://%';"
psql "$PG_DSN" -Atc "SELECT public.search_documents_active();"
```

正常情况下，所有 `one_shot IS NULL` 和 `file://%` 计数应为 `0`，且 `komga-next` 启动完成后 `public.search_documents_active()` 应返回 `t`。

### API 烟测

```bash
curl -fsS -H "X-API-Key: <API_KEY>" "http://127.0.0.1:25600/api/v1/libraries"
curl -fsS -H "X-API-Key: <API_KEY>" "http://127.0.0.1:25600/api/v1/books?page=0&size=1"
curl -fsS -H "X-API-Key: <API_KEY>" "http://127.0.0.1:25600/api/v1/users/me"
```

---

## 6. 回滚与重试

- 如果 `apply` 报告行错误或需要调整 `--path-map` 规则，保持原始 SQLite 快照不动，修正参数或目录权限后，可恢复迁移前备份或更换新的 `--out-dir` 重新执行 `apply`（会自动清空目标表并重导）。
- 切勿让运行中的 `komga-next` 实例指向一次部分失败的导入库。
