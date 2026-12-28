# 搭建 bk-cli 开发环境

准备 Go 1.25.5 或更高版本和 GNU Make。以下命令从仓库根目录运行。若有 `.envrc`，先按本地环境要求加载。

## 构建与测试

```bash
git clone https://github.com/TencentBlueKing/bk-cli.git
cd bk-cli
make build
./bk-cli version
```

`make init` 会下载并安装 [Ginkgo](https://onsi.github.io/ginkgo/)、检查和发布工具到仓库的 `bin/`。工具就绪后用 `make fmt`、`make lint`、`make test` 检查改动。也可用 Go 直接构建、测试或排查单个包。

```bash
go build -o bk-cli .
go build -ldflags="-s -w" -o bk-cli .
go test ./... -count=1
go test ./internal/config/ -v -count=1
```

## 集成测试

测试使用真实 CLI 和隔离的本地服务。Docker Compose 可用时，按需选择完整套件、单个场景 ID 或精确路径。无可用 Docker 时按[本地验证示例](../tests/integration/README.md#无可用-docker-时的本地验证)操作。

```bash
make test-integration
make test-integration SCENARIO=CTX-001
make test-integration CASE=tests/integration/cases/context/CTX-001-context-create-use-list.yaml
```

## 开发约定

- 每个包职责单一，`internal/*` 禁止导入 `cmd/*`。函数尽量控制在 30 行内，删除无用代码和注释掉的代码。新增依赖要说明理由。
- 请求命令默认向 stdout 写 JSON 信封，CLI 错误写到 stderr。按[设计契约](design.md)核对预览支持范围，并在帮助里提供示例。
- 单元测试与源码同目录，使用 `*_test.go` 和 Ginkgo v2 + Gomega。用 `Describe` / `Context` / `It` 说明功能、场景和预期结果。配置测试用 `BK_CLI_CONFIG_DIR` 指向临时目录，HTTP 请求在网络边界模拟。
- 集成测试在 `tests/integration/` 下按场景编写 YAML。每个场景一个文件，包含唯一 ID、命令步骤与预期结果。详见[集成测试指南](../tests/integration/README.md)。

## 发布维护

准备发布 PR 时按[发布指引](../.agents/skills/prepare-bk-cli-release/SKILL.md)手动维护版本和变更日志。下表仅说明 Makefile 的发布目标，`0.1.0` 为示例。`make changelog` 会覆盖手写历史，`make release` 会创建标签并向 npm 发布，准备 PR 时请勿运行这两个目标。

| 任务 | 命令 |
| --- | --- |
| 用 GoReleaser 构建跨平台快照 | `make release-build VERSION=0.1.0` |
| 从 Conventional Commits 生成变更日志 | `make changelog VERSION=0.1.0` |
| 发布 npm 包 | `make npm-publish` |
| 创建标签、生成变更日志、更新版本、构建并发布 npm 包 | `make release VERSION=0.1.0` |
