# MCP 目录与客户端设计

`bk-cli mcp` 在同一个根级命令下提供公开目录查询以及已配置 Streamable HTTP 服务的操作。Cobra 解析固定子命令，只有 `mcp call <name> <tool>` 解析 Schema 对应的动态选项。目录查询使用网关 ID，本地操作使用配置中的服务名。

| 层 | 职责 | 入口 |
|---|---|---|
| 公开目录 | 经共享网关请求层按应用身份查询目录 | [cmd/mcp_market.go](../cmd/mcp_market.go) |
| 本地命令 | 解析模式、选择配置和分类结果 | [cmd/mcp](../cmd/mcp) |
| MCP 客户端 | 存储配置、发现工具、执行单次调用 | [internal/mcpclient](../internal/mcpclient) |

共享请求与输出契约见[总设计](design.md)。配置格式、命令示例和排障见 [MCP 使用指引](../skills/bk-cli-mcp/SKILL.md)。

## 公开目录

`mcp search` 与 `skills search` 共用市场搜索逻辑，使用所选 context 的应用认证访问 `bk-apigateway` 的 `GET /api/v2/open/mcp-servers/`。只发送显式指定的 `--keyword`、`--category`、`--is_official`、`--limit` 和 `--offset`。`--is_official` 按 MCP Server 的官方状态筛选，显式传入 `false` 时只查询非官方服务，省略时不发送该参数。每次读取一页，保留 `.data.data.results[]` 中服务端提供的 `install` 等字段，不执行安装指引或读取本地 MCP 配置。

`mcp get --id <ID>` 复用相同的应用认证，校验十进制正整数 ID 后直接调用 `GET /api/v2/open/mcp-servers/{mcp_server_id}/`。详情位于 `.data.data`，不额外请求列表或连接 MCP Server。

## 本地配置与认证

`mcp list` 和 `mcp show <name>` 离线读取配置。后者返回 `data.config_file` 和含脱敏 headers 的 `data.server`。`mcp check <name>` 检查连接和完整发现流程，`mcp tools <name>` 列出工具与 Schema，`mcp call <name> <tool> --help` 联网生成参数帮助。

### 配置选择

`--config <path>` 指定独立文件，完全绕过 context，与 `--context` 互斥。否则依次使用显式 `--context <name>`、进程变量 `BK_CLI_CONTEXT`、当前激活的 context，读写 `config.ContextDir(name)/mcp.json`。只校验 context 名和目录，不加载 API 配置，不自动选择第一个环境，不改写 `current`，不合并或回退到全局文件。没有可用的 context 时本地报错。通用帮助和增删命令的帮助无需配置。

### 生命周期

`context init/create` 不创建 MCP 文件。首次 `mcp add` 创建文件，`context delete` 连同目录一起删除。已有 context 缺少该文件时，`mcp list` 返回空列表，调用工具则报 `mcp_config_not_found`。显式 `--config` 指定的文件缺失时，读取始终报错。

### 认证隔离

认证只来自所选 server 的 `headers`，值按字面发送。不加载 context 凭据、tenant 或 stage，`auth login/logout` 不改变 MCP 配置。所有展示位置的 header 值都显示为 `***`。文件级结构错误使整个文件不可用；单个条目不合法（如 stdio 或其他客户端的扩展字段）只在被选中时报错，便于复用其他客户端的 `mcp.json`。`type` 接受 `http` 和 `streamable-http`。

### 写入与并发

`mcp add/remove` 修改 MCP 服务列表。按配置文件实际路径使用同目录的 `.lock` 文件加跨进程排他锁，覆盖读取、校验和原子替换全过程。

- Unix 临时文件权限为 `0600`。Windows 创建临时文件时限制为仅当前用户可访问，文件系统不支持持久化 ACL 时拒绝写入。
- 拒绝覆盖同名 server，保留不认识的条目。紧凑编码后超过读取上限 16 MiB 时保留原文件。

## 协议与单次调用

### 协议交给官方 SDK

`github.com/modelcontextprotocol/go-sdk` 负责版本协商、会话和 SSE。客户端关闭 SDK 的重连重试和多轮补充输入。

`internal/mcpclient` 通过 `http.RoundTripper` 附加配置 headers，禁止跟随重定向，限制响应读取大小，并记录 HTTP 状态以便分类错误。按 JSON-RPC ID 保存原始响应，保留工具定义和错误信息，输出用 `json.Number` 无损解码。同一 ID 只接受首个匹配的响应。

### 单次调用

1. 完成全部分页发现。原始工具定义与 SDK 接受的目录不一致，或根 Schema 明确不接受对象参数时，返回协议错误。
2. 按 Schema 在本地做必填、类型和 enum 校验，具名参数拒绝非法 UTF-8。参数校验失败以退出码 1 返回，调用尚未发出。
3. 最多发送一次 `tools/call`。调用后禁止 SDK 隐式刷新目录或重发请求。
4. 如果没有拿到可判定的响应，例如超时、网络中断、5xx、超大或畸形结果，输出 `data.execution_state: "unknown"`。提示调用方先核实再决定是否重跑。已知内容块缺少必要字段或异步任务标识无效时，按畸形结果处理。
5. 如果只收到服务端交互请求，未收到可判定的最终响应，同时保留 `data.unsupported_request` 和未知执行状态。

## 错误与输出

### 错误提示

按 context 选择文件后，错误提示沿用本次解析出的环境名和路径，不重新读取 `current`，不扫描其他环境。找不到服务或认证失败时给出只读核对命令。执行状态未知时优先提醒核实结果。独立文件模式的认证错误给出实际配置路径及同文件核对命令，不提示切换 context。协议错误不直接回显可能包含会话 ID 的 SDK 错误文本。

### 输出

本地配置和参数错误写 stderr，退出码 1。远端失败输出 `ok:false` envelope 到 stdout，保留已完成阶段和脱敏后的响应 headers，退出码 2。最终 envelope 走共享 `--jq`。调用发出后若 stdout 写入失败，返回 `mcp_output_error`（退出码 2），提示先核实业务结果，避免向可能已部分写入的 stdout 追加输出。连接已配置的服务时，只有 `mcp call` 支持 `--dry-run`，且必须提供完整的 `--body`，不能同时传具名工具参数或 `--help`。预览不发出任何请求。
