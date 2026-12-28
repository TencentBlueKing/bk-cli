# MCP 服务配置与环境

增删前确认 context 或配置路径及服务地址。只有用户明确要求安装并选定服务后，才按目录提供的接入指引配置。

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
