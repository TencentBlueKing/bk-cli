---
name: bk-cli-mcp
description: 用 bk-cli mcp search 浏览蓝鲸 API 网关公开的 MCP Server，按关键词、分类或是否官方筛选，用 bk-cli mcp get 按 ID 查看远端服务详情和工具。
---

# 搜索公开的 MCP Server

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

开发或扩展命令请参阅 [AGENTS.md](../../AGENTS.md) 和 [设计文档](../../docs/design.md)。
