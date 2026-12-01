# 贡献指南

感谢参与改进 Komga Next。提交 Issue 或 Pull Request 前，请简要说明问题背景、复现步骤及预期行为；如果涉及客户端兼容性（如 OPDS、KOReader、Mihon），请尽量附上客户端名称与版本、请求路径以及实际响应。

## 开发环境

- Go `1.26.6`、Node `24.22.2`、npm `12.2.1`
- PostgreSQL（用于本地运行服务）；部分 Go 集成测试需要可用的 Docker 以启动隔离的 PostgreSQL 容器
- 可选：[Task](https://taskfile.dev/)；如需通过 Task 重新生成 Swagger 文档，还需安装 `swag`：

  ```bash
  go install github.com/swaggo/swag/cmd/swag@v1.16.6
  ```

从源码构建与配置说明见 [README](README.md#从源码构建)，脚本与 Task 入口见[脚本说明](scripts/README.md)。

## 本地验证

按改动范围运行对应的测试与静态检查，并在 PR 说明中写明已运行的检查项与未覆盖的环境：

```bash
# Go 后端测试
go test ./...

# React 前端依赖、检查与单测
./scripts/webui.sh deps
./scripts/webui.sh lint
./scripts/webui.sh typecheck
./scripts/webui.sh test
```

- 仅修改后端或前端时，可先针对受影响的包或子系统运行检查；涉及数据库、迁移或搜索索引改动时，请确保 PostgreSQL 集成测试实际执行而非跳过。
- 修改 OpenAPI/Swagger 注释后，请运行 `task backend:swag` 同步更新 `docs/docs.go`、`docs/swagger.json` 与 `docs/swagger.yaml`。
- 增删或升级 Go / 前端第三方依赖及随附资源时，请同步核查 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)、[licenses/go/README.md](licenses/go/README.md) 与 [webui/react/licenses/README.md](webui/react/licenses/README.md)。
