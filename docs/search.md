# 搜索与索引维护

Komga Next 使用 PostgreSQL 持久化搜索文档与 GIN 全文索引提供书籍与系列检索，不依赖 Lucene。

## 搜索接口

`POST /api/v1/books/list` 和 `POST /api/v1/series/list` 接受递归过滤条件 `condition` 与全文关键词 `fullTextSearch`。每个条件节点必须仅包含一个字段，可通过 `allOf` / `anyOf` 组合：

```json
{
  "condition": {
    "libraryId": {
      "operator": "is",
      "value": "<LIBRARY_ID>"
    }
  },
  "fullTextSearch": "example"
}
```

- 分页从 `0` 开始，默认 `size=20`，可通过 query 指定分页与排序（例如 `?page=0&size=20&sort=relevance,asc`）。
- 请求体中也接受 `page`、`size`、`sort`、`unpaged` 字段，当对应字段为空或零值时与 query 参数合并；建议统一通过 query 或 body 之一传递，避免冲突。
- 所有查询都会自动叠加当前用户的书库授权、年龄分级与共享标签过滤条件。
- 已知限制：Swagger 2.0 中的 `CondWrapper.Condition` schema 无法完整表达递归条件树，具体条件名称与操作符以 [book_search_dto.go](../internal/interfaces/api/dto/book_search_dto.go) 和 [series_search_dto.go](../internal/interfaces/api/dto/series_search_dto.go) 为准。

## PostgreSQL 全文搜索与 Lucene 的差异

- 主查询通过 `book_search_document` / `series_search_document` 与 `websearch_to_tsquery('simple', ?)` 执行匹配，并使用 `ts_rank` 计算相关性。
- 接口排序 `relevance,asc` 表示“相关性更高者排在前面”（对应数据库 `ts_rank DESC`），最后以实体 ID 保证排序稳定；存在 `fullTextSearch` 且未指定排序时默认按相关性排序。
- PostgreSQL `simple` 分词配置在 CJK 分词、子串匹配、特殊查询语法与相关性评分上均不等同于上游 Komga 的 Lucene。

## 启动初始化与索引维护任务

首次启动或从 SQLite 迁移后，启动迁移器（[migrator.go](../internal/infrastructure/database/migrator.go)）会自动在主库锁保护下完成：

1. 执行数据库 schema 迁移（包含搜索文档表、计算函数与维护触发器）；
2. 分批回填并校验 `book_search_document` 与 `series_search_document` 覆盖率；
3. 执行 `ANALYZE`，创建并校验两个 GIN 索引（`idx_book_search_document_gin`、`idx_series_search_document_gin`）后激活搜索文档。

后台任务接口提供两项索引维护任务：

| 任务 | 实际行为 |
| --- | --- |
| `UPGRADE_INDEX` | 校验两个搜索文档 GIN 索引的表、列、opclass、有效性与就绪状态；缺失或无效时返回错误 |
| `REBUILD_INDEX` | 先执行校验，再依次对两个 GIN 索引执行 `REINDEX`，最后再次校验 |

注意：`UPGRADE_INDEX` 与 `REBUILD_INDEX` **不会**重新回填搜索文档内容，也不会重建已缺失的索引。如遇到搜索文档缺失或索引异常，应检查服务启动迁移日志与数据库触发器状态，而非重复触发索引任务。
