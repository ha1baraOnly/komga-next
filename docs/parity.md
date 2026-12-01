# Komga 兼容性与差异

本页说明 Komga Next 与上游 [Komga](https://github.com/gotson/komga)（参考版本 `1.28.0`）的接口覆盖范围及已知差异。具体路由与行为以本仓库源码为准；本项目的接口实现不等同于对全部上游细节或特定第三方客户端版本的完整兼容认证。

## 功能与协议概览

| 功能 / 协议 | 当前支持 | 主要限制与差异 |
| --- | --- | --- |
| 书库、系列、书籍 | 管理、扫描、元数据、阅读内容与阅读进度等主要 REST 接口 | 个别 DTO 字段、错误体或边界副作用可能与上游不同 |
| 合集、阅读列表、用户 | 管理与按用户可见性过滤的查询 | 仅支持单提供商 OIDC 与 JWT/API Key 认证 |
| OPDS v1.2 / v2 | Atom/PSE 与 JSON 目录及媒体别名接口 | 见下方 [OPDS](#opds) 代理与权限说明 |
| Mihon / Tachiyomi | 主要 Komga REST 进度、章节顺序与媒体请求合同 | mihon 兼容 |
| KOReader | 基于 API key 的进度同步 | 需开启书库 `hashKoreader`；EPUB 定位精度有限 |
| Kobo | 不支持 | 已注册的 `/kobo/...` 路由在认证与角色校验后固定返回 `503` |
| Updates | 不支持 | `GET /api/v1/releases` 固定返回 `200 []` |
| Announcements | 不支持 | `GET` 返回空数组，`PUT` 仅保留进程内记录，不持久化 |
| 搜索 | PostgreSQL 全文搜索 | CJK、子串、查询语法与排序不等同于上游 Lucene，见[搜索指南](search.md) |
| API 文档 | Swagger 2（`/swagger/index.html`） | 不提供 OpenAPI 3；递归搜索条件树 schema 表达不完整 |

## OPDS

- **OPDS v1.2**：入口 `/opds/v1.2/catalog`，提供目录、书库、系列、搜索、阅读列表等 Atom feeds；PSE 页码从 `0` 开始。
- **OPDS v2**：入口 `/opds/v2/catalog`，提供 JSON 导航、书籍 publication、搜索与推荐列表；请求页码从 `0` 开始，响应 `metadata.currentPage` 从 `1` 开始，媒体页码从 `1` 开始。
- **认证与权限**：除 `/opds/v2/auth` 外均要求认证，支持 HTTP Basic、JWT 与 `X-API-Key`。下载整书文件需具备 `FILE_DOWNLOAD` 角色，读取页图或原图需具备 `PAGE_STREAMING` 角色；`ADMIN` 角色不自动包含这两项权限。
- **反向代理限制**：生成目录绝对链接时使用后端实际收到的 `Host` 与连接协议，当前不读取 `X-Forwarded-Host` 或 `X-Forwarded-Proto`，且认证文档链接使用根路径。部署在反代或 TLS 终止之后时，请确认客户端拿到的链接协议与域名正确。

## KOReader

使用前需完成三步配置：为用户授予 `KOREADER_SYNC` 角色、创建 API key，并在对应书库设置中启用 `hashKoreader` 等待哈希任务完成。

- 客户端在请求头 `X-Auth-User` 中传递 API key，且客户端与服务端需使用同一份文件（基于 partial MD5 匹配）。
- 匹配仅在当前用户可见且未删除的书籍范围内进行：无匹配返回 `404`，存在多个可见匹配返回 `409`。
- 漫画支持页码、百分比与设备字段；EPUB 通过 DocFragment 与服务端位置表换算，段内位置与客户端百分比不保证精确保留。
- 冲突按服务端接收时间判断，不依赖客户端 `timestamp` 解决离线冲突；普通 EPUB 不会转换为 KEPUB。

## Mihon / Tachiyomi

通过 Komga REST 接口支持系列与阅读列表的进度读写、浮点章节排序、页图、原图及文件下载。

## Kobo 与同步点

- `/kobo/{authToken}/...` 路由在认证失败时返回 `401`，缺少 `KOBO_SYNC` 角色时返回 `403`，通过后固定返回 `503`，不提供同步、代理或转换下载；设置中的 Kobo 相关字段无法启用该功能。
- `GET /api/v1/syncpoints/me` 返回空数组，`DELETE` 返回 `204`（空操作），不会触发完整同步。

## 媒体处理与权限边界

- 支持常见漫画归档（CBZ/CBR/CB7 等）、EPUB 与 PDF 阅读路径；加密或多卷 RAR、加密或高度复杂的 EPUB 不承诺全部兼容。
- 图像格式转换支持 JPEG、PNG、GIF、WebP；可识别 AVIF、HEIF、JXL、SVG 不代表具备对应转码能力。
- EPUB 支持固定版式/流式位置表以及原生 KEPUB 位置，但不提供 EPUB → KEPUB 在线转换下载。
- 所有书籍内容与进度接口均在访问前校验用户的书库可见性、年龄分级与共享标签限制；不可见或不存在的资源返回 `404`。更多运行边界见[运行与维护](maintenance.md)。
