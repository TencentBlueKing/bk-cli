---
name: bk-cli-mcp
description: 用 bk-cli mcp 查询蓝鲸 API 网关公开的 MCP Server，按环境管理本地 MCP 配置，检查连接、发现工具、查看参数和调用工具。
---

# bk-cli mcp — 目录查询与工具调用

开始前先读 [共享使用指引](../bk-cli-shared/SKILL.md)。只通过 CLI 读取内置指引时，执行 `bk-cli skills read bk-cli-shared --raw`。

## 按任务选择命令

| 任务 | 操作 | 按需读取 |
| --- | --- | --- |
| 查询公开目录 | `mcp search` 查候选，`mcp get --id <id>` 按数字 ID 查看工具与接入指引。使用 context 的应用认证，这两条命令无需申请接口权限 | [目录参数和分页](references/catalog.md) |
| 配置本地服务 | 用户明确要求安装并选定服务后，核对地址、协议、租户和身份，按本地名称添加。支持 Streamable HTTP，认证取自该配置的 headers | [配置格式和示例](references/configuration.md) |
| 发现或调用工具 | `show` 离线核对，`check` 检查连接，`tools` 发现工具，`call <name> <tool> --help` 联网读取参数 Schema | [工具参数、预览与示例](references/tools.md) |
| 解读结果或排障 | 区分本地失败、连接失败和调用后结果未知。查看返回的错误码、已完成阶段及状态 | [错误码和退出码](references/troubleshooting.md) |

通过 CLI 读取参考时，在 `bk-cli skills read bk-cli-mcp/references/catalog.md --raw` 中换用表内对应的文件名。

## 调用前后检查

- 核对 `mcp show <name>` 的地址、配置路径与脱敏头。同名服务在不同环境可能有不同地址与身份。显式选择 `--context` 或 `--config` 后，所有后续命令继续使用同一选项。两项互斥。省略两项时先看 `BK_CLI_CONTEXT`，再看当前激活的 context。独立 `--config` 不受环境选择影响。
- 工具调用使用所选服务配置中的 headers，`auth login` 不会更新这些凭据。header 值按字面发送，避免将真实凭据提交到仓库或留在 shell 历史。
- 简单参数可按 Schema 传具名参数。复杂类型、保留字段及完整参数用 `--body '<json>'`、`--body @arguments.json` 或 `--body -`。`--body` 必须是对象，完全替代具名参数。
- 离线预览用完整 `--body` 加 `--dry-run`，无参数用 `--body '{}'`。预览不会校验工具有效性或业务权限。
- 一次执行最多调用工具一次，CLI 不自动重试。若返回 `data.execution_state: "unknown"` 或 `mcp_output_error`，先查实际业务结果。成功后按工具契约解释 `data.result`，异步任务 ID 需另查进度。

## 相关

开发或扩展命令请参阅 [AGENTS.md](../../AGENTS.md) 和 [设计文档](../../docs/design.md)。
