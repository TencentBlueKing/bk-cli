# MCP 工具发现、参数和调用

调用前核对服务地址、凭据与 Schema。对结果不明的调用，先查业务状态。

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
