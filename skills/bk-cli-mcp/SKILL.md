---
name: bk-cli-mcp
description: 用 bk-cli mcp 查询蓝鲸 API 网关公开的 MCP Server，按环境管理本地 MCP 配置，检查连接、发现工具、查看参数和调用工具。
---

# bk-cli mcp 目录查询与工具调用

`mcp search` 浏览公开目录，`mcp get --id <id>` 查看网关中的远端服务详情。配置完成后，用 `mcp show <name>` 按本地配置名离线核对服务，再连接服务并调用工具。

通用输出、`--jq` 和退出码规则见 [共享使用指引](../bk-cli-shared/SKILL.md)。

## 搜索公开的 MCP Server

按[共享使用指引](../bk-cli-shared/SKILL.md)配置 context 并登录。搜索和查看详情仅需应用认证，无需申请接口权限。两个命令都不会读取本地 MCP 配置、安装服务或调用工具。

```bash
# 浏览第一页
bk-cli mcp search

# 用系统名、业务词或工具名搜索，按分类标识精确筛选
bk-cli mcp search --keyword cmdb --category official

# 查看下一页
bk-cli mcp search --keyword cmdb --category official --limit 10 --offset 10

# 只看官方服务，或只看非官方服务
bk-cli mcp search --is_official=true
bk-cli mcp search --is_official=false

# 查看候选服务及接入信息
bk-cli mcp search --keyword cmdb \
  --jq '.data.data.results[] | {id, name, is_official, title, tool_names, protocol_type, url, detail_url, install}'
```

- `--keyword` 模糊匹配服务名称、标题、描述、标签、资源名或工具名。没有结果时，去掉分类限制或换用单个关键词。
- `--is_official=true` 只返回官方 MCP Server，`--is_official=false` 只返回非官方 MCP Server。省略时不限制官方状态。结果中的 `is_official` 表示服务的官方状态，`gateway.is_official` 表示所属网关的官方状态。
- `--limit` 必须为正，`--offset` 从 0 开始。服务端默认每页 10 条。若偏移量加本页条数小于 `.data.data.count`，可继续翻页。
- 使用 `--context` 选择部署。用 `--dry-run` 核对网关地址、查询条件和租户。搜索成功不代表有权限调用该服务的工具。

## 按 ID 查看远端详情

从搜索结果 `.data.data.results[]` 选取服务，将示例中的 `42` 替换为该服务的正整数 `id`。已知 ID 时可直接查询。请保持相同的 context 和租户。

```bash
bk-cli mcp get --id 42
bk-cli mcp get --id 42 --jq '.data.data.tools[].tool_name'
```

详情位于 `.data.data`，包含工具 `tools` 和提示词 `prompts`。搜索结果和详情都可以通过 `install` 查看服务端提供的安装指引。

## 查看安装指引

服务端提供 `install` 时，`install.prompt` 说明可用的认证方式，`install.headers` 可能包含租户请求头。只有用户明确要求安装并选定服务后，才核对目标地址、协议和租户，再按客户端要求配置。缺少 `install` 时，可打开 `detail_url` 查看接入方式。

## 确认本地配置所在的环境

同名服务在不同环境中可能指向不同地址，也可能使用不同身份。用户指定了环境时，在每条命令上保留 `--context`，避免修改默认环境。下面以已有的 `test` 环境为例。

```bash
bk-cli context list                        # 查看 data.active 和可用环境
bk-cli mcp list --context test             # 核对 data.config_file 和服务地址
bk-cli mcp show demo --context test        # 只读查看 demo 的 URL 和已脱敏的 headers
bk-cli mcp tools demo --context test       # 确认环境后再联网发现工具
```

如果当前环境是 `prod`，省略 `--context test` 会使用 `prod`。即使两个环境都有 `demo`，调用也可能成功。写操作前先核对地址，可用 `--body @arguments.json --dry-run` 离线预览。只有需要修改后续命令的默认环境时，才执行 `bk-cli context use test`。

## 配置 server

每个 context 的配置文件为 `~/.bk-cli/contexts/<name>/mcp.json`。`BK_CLI_CONFIG_DIR` 可替换路径中的 `~/.bk-cli`。首次添加前，已有 context 的 `mcp list` 返回空列表。删除 context 会一并删除其中的 MCP 配置。

```bash
bk-cli mcp list                            # 查看当前 context 的服务
bk-cli mcp list --context test             # 仅本次使用已有的 test 环境
bk-cli mcp list --config ./mcp.json        # 独立文件，无需 context
```

`add` 校验 URL 和认证 header，文件不存在时自动创建。Unix 文件权限为 `0600`。Windows 仅允许当前用户访问配置文件，写入时要求文件系统支持持久化 ACL。

```bash
bk-cli mcp add demo https://mcp.example.com/demo/mcp/ --header 'Authorization: Bearer <personal-token>'
bk-cli mcp add public-docs https://mcp.example.com/public/mcp/
bk-cli mcp remove public-docs              # 仅在确定要移除时执行
```

- `--header 'Name: value'` 可重复；同名 server 已存在时报 `mcp_server_exists`，需先 `remove`。
- 命令行里的 token 可能留在 shell 历史中；介意时直接编辑配置文件。
- `add` 和 `remove` 会在配置文件旁保留一个空的 `.lock` 文件，用于协调多个 bk-cli 进程。请勿在命令运行时删除它。新配置紧凑编码后超过 16 MiB 时，命令会报错并保留原文件。

本地配置、连接和调用都只使用一个文件。显式传入 `--config <path>` 时，相对路径按当前目录解析，增删操作也直接修改该文件。否则使用 `--context <name>` 或当前激活的 context，不读取全局配置。两项互斥。临时指定环境或文件后，后续调用请带上同一选项。

也可以直接编辑配置文件。

```json
{
  "mcpServers": {
    "demo": {
      "type": "http",
      "url": "https://mcp.example.com/demo/mcp/",
      "headers": {"Authorization": "Bearer <personal-token>"}
    },
    "demo-app": {
      "type": "http",
      "url": "https://mcp.example.com/demo/mcp/",
      "headers": {"X-Bkapi-Authorization": "{\"access_token\":\"<access-token>\"}"}
    },
    "public-docs": {
      "type": "http",
      "url": "https://mcp.example.com/public/mcp/"
    }
  }
}
```

- 顶层必须是 `mcpServers`；可用的 server 只有 `type`、`url`、`headers` 三个字段，`type` 为 `"http"` 或 `"streamable-http"`。
- 可以用 `--config` 复用 Claude Code、Cursor 等客户端的 `mcp.json`：stdio 等用不了的条目会被跳过，列在 `list` 的 `unsupported_servers` 里（附原因），只有选中它时才报 `invalid_mcp_config`；`add/remove` 会保留这些条目的内容。
- header 的值就是最终发送值：不展开环境变量、不渲染模板，`${NAME}` 会按字面发送。
- 认证只来自所选 server 的 headers，不会读取 context 凭据、tenant 或 stage。切换 context 后，同名服务的地址和身份都可能变化。
- `X-Bkapi-Authorization` 的值是 JSON 字符串，支持三种形态：`{"bk_app_code","bk_app_secret","bk_ticket"}`、`{"bk_app_code","bk_app_secret","bk_token"}`、`{"access_token"}`。
- 不要同时配置 `Authorization` 和 `X-Bkapi-Authorization`；无认证的 server 可以省略 headers。
- 含真实凭据的文件只给当前用户读写，不要提交到版本库。

## 检查连接、发现工具和调用

```bash
# 1. 看有哪些 server（只读本地文件，header 值统一显示为 ***）
bk-cli mcp list
bk-cli mcp show demo

# 2. 检查连接、协议协商和完整工具发现，不调用任何工具
bk-cli mcp check demo

# 3. 看全部工具及其 inputSchema
bk-cli mcp tools demo
bk-cli mcp tools demo --jq '.data.tools[].name'

# 4. 看某个工具的参数（会联网读取 Schema，但不调用工具）
bk-cli mcp call demo search --help

# 5. 调用：具名参数，或完整 JSON
bk-cli mcp call demo search --keyword '网关错误' --limit 20 --enabled=true
bk-cli mcp call demo search --body '{"keyword":"网关错误","limit":20}'
bk-cli mcp call demo search --body @arguments.json
bk-cli mcp call demo search --body - < arguments.json

# 离线预览，不连接 server；无参数工具用 --body '{}'
bk-cli mcp call demo search --body @arguments.json --dry-run
```

服务名和工具名可以与子命令同名。例如，`bk-cli mcp search --limit 10` 用 `--limit` 控制目录分页，而 `bk-cli mcp call search search --limit 10` 将 `limit` 传给本地配置 `search` 对应的同名工具，前提是该工具声明了这个参数。

`bk-cli mcp` 显示子命令帮助。`mcp show <name>` 返回配置文件路径、URL 和脱敏后的 headers，可用 `--jq .data.server` 查看服务信息。这两条命令都不发请求。

## 参数规则

工具名以连字符开头时，把所有选项放在 `--` 前，工具名放在 `--` 后。例如，下面两条命令分别查看名为 `--check` 的工具帮助和调用该工具。

```bash
bk-cli mcp call demo --help -- --check
bk-cli mcp call demo --body '{}' -- --check
```

- 具名参数直接使用 Schema 里的字段原名，大小写敏感：`string` 按 UTF-8 原样传递。非法 UTF-8 会在调用前报错。`integer`/`number` 写 JSON 数字；布尔值写成 `--name=true` 或 `--name=false`；数组和对象写 JSON（如 `--ids '[1,2]'`），不支持逗号分隔；以 `-` 开头的参数值写成 `--name=value`（如 `--keyword=-h`、`--limit=-1`），`--body -` 仍表示 stdin。
- 只发送显式传入的值，不注入 Schema 默认值；`"00123"` 这类字符串保持字符串，大整数和高精度小数不会丢失精度。
- `--body` 是完整的 arguments 对象（不是 JSON-RPC 报文），顶层必须是对象，会完全替代具名参数，不做合并。
- 如果 Schema 的 `required` 列出了某个字段，但 `properties` 没有定义它，请用 `--body` 提供该字段。缺少必填字段时命令会在本地退出，不调用工具。
- 字段名与 CLI 选项冲突（如 `body`、`context`、`config`、`help`），或 Schema 不是单一基础类型（联合类型、`anyOf`、可为 null 等）时，只能通过 `--body` 传入；`mcp call <name> <tool> --help` 会列出这些字段。
- 必填项、基础类型和 enum 在调用前本地校验；其他约束由服务端校验。
- `call --dry-run` 要求完整的 `--body`。工具存在性、Schema、认证和业务权限需联网验证。
- 对已配置的服务发起请求时，网关 stage 和租户由服务 URL 及 headers 决定。工具 Schema 中的 `stage` 和 `tenant` 可作为普通工具参数传入。配置用的 `--header` 仅用于 `mcp add`。

## 本地服务选项

| 选项 | 说明 |
|------|------|
| `--context <name>` | 仅本次使用指定环境的 MCP 配置 |
| `--config <path>` | 只使用这个配置文件，不能同时传 `--context` |
| `--timeout <duration>` | `check/tools/call` 的连接、全部发现分页和调用总时间，默认 `60s` |
| `--jq '<expression>'` | 投影最终 envelope；失败 envelope 不投影 |
| `--dry-run` | `call` 离线预览，无网络请求 |
| `-v, --verbose` | `check/tools/call` 在 stderr 输出已脱敏的诊断信息 |
| `--insecure` | `check/tools/call` 跳过 HTTPS 证书校验，仅用于明确需要的调试环境 |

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

## 相关

- 开发或扩展命令请参阅 [AGENTS.md](../../AGENTS.md) 和 [设计文档](../../docs/design.md)。
