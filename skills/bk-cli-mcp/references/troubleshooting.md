# MCP 连接与调用排障

先区分配置错误、连接失败和调用后结果未知。保留原来的 context 或配置路径，避免跨环境重试。

## 判断连接和调用结果

| 情况 | 输出与退出码 | 下一步 |
|------|--------------|--------|
| 本地配置、参数或用法错误 | stderr 结构化错误，退出 1 | 修正配置或参数；工具未被调用 |
| 发现后参数校验失败、工具不存在 | stderr，退出 1（`invalid_mcp_arguments` / `mcp_tool_not_found`） | 用 `mcp call <name> <tool> --help` 或 `mcp tools <name>` 核对；工具未被调用 |
| `mcp check` / `mcp tools` 成功 | stdout `ok:true`、`complete:true`，退出 0 | 只说明本次发现被接受，不代表拥有所有业务权限 |
| 工具调用成功 | stdout `data.result`，退出 0 | 按工具自身契约判断业务数据。任务 ID 需要另行查询任务进度 |
| 工具调用已发出，stdout 写入失败 | stderr `mcp_output_error`，退出 2 | 检查输出目标并核实业务结果，再决定是否重跑 |
| `mcp_auth_required`（401） | stdout `ok:false`，退出 2 | 检查所选 server 的认证 header；不会自动登录或换身份 |
| `mcp_permission_denied`（403） | 同上 | 检查该身份对 server、工具和业务资源的权限 |
| `mcp_tool_error` | 同上，`data.result.isError` 为 true | 查看 `data.result` 中的错误内容 |
| `mcp_protocol_error` | 同上，可能带 `data.rpc_error` | 查看服务端返回的 JSON-RPC 错误 |
| `mcp_capability_unsupported` | 同上 | 工具需要补充输入、交互或异步处理，CLI 不会继续、轮询或重试 |
| `data.execution_state: "unknown"` | 同上 | 调用可能已在服务端执行但结果丢失；**先通过业务查询核实，不要直接重跑写操作** |

远端失败时 stdout 的 envelope 会保留已完成的阶段（`mcp check` 的 `data.checks`）和响应 headers（认证类 header 已脱敏），便于定位网关错误码。

## 排障

先核对 `error.hint` 中的 context 和报错里的文件路径。若环境与预期不同，用 `bk-cli mcp list --context test` 核对目标服务。不要自动切换环境重试，也不要将其他环境的认证票据复制过来。

- `context_not_found` 时先运行 `bk-cli context list`。已有环境可用 `--context` 临时指定，没有环境时用 `bk-cli context init` 初始化，或用 `--config` 指定独立文件。
- `mcp_config_not_found` 表示选定文件不存在。新环境的 `list` 返回空列表，确认环境后用 `mcp add` 创建配置。显式指定文件时先核对 `--config` 路径。
- 遇到 401 或 403，先核对 `data.config_file`，再检查该服务的 headers 和授权。使用独立配置时，可运行错误提示里的 `bk-cli mcp list --config …` 查看实际使用的文件。`auth login` 不更新 MCP 票据。
- `invalid_mcp_config`：按错误信息修正字段；错误信息只包含 server 名和 header 名，不回显 header 值。
- `mcp_server_not_found`：server 名大小写敏感，用 `bk-cli mcp list` 核对，保留原命令中的 `--context` 或 `--config`。
- `mcp_server_exists`：`add` 不覆盖已有 server，替换前先确认目标文件，再执行 `bk-cli mcp remove <name>`，保留原命令中的 `--context` 或 `--config`。
- `mcp_connection_error`：检查 URL、网络和证书；重定向不会被跟随，请直接配置最终 endpoint。
- `mcp_capability_unsupported` 返回 `data.unsupported_request` 时，检查是否同时有 `data.execution_state: "unknown"`。如果有，先核实业务状态再决定是否重试。
- `mcp_timeout`：服务较慢时加大 `--timeout`；如果发生在调用阶段，会同时标记 `execution_state: "unknown"`。
- `mcp_response_too_large` / `mcp_discovery_incomplete`：单个响应或 SSE 事件超过 16 MiB、工具目录累计超过 32 MiB，或分页超过 100 页、游标重复；不会截断后返回成功。
- 需要看请求过程时加 `-v`，诊断输出到 stderr，所有配置的 header 值都显示为 `***`。

## 一期不支持

OAuth 自动登录、stdio 和旧版 HTTP+SSE transport、resources/prompts、sampling/elicitation、`input_required` 接续、异步任务轮询、跨 server 批量调用。每次执行最多发送一次 `tools/call`，任何情况下都不会自动重试调用。
