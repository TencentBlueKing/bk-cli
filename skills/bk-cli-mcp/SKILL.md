---
name: bk-cli-mcp
description: 用 bk-cli mcp search 浏览蓝鲸 API 网关公开的 MCP Server，按关键词或分类搜索，查看工具、服务地址和安装指引。
---

# 搜索公开的 MCP Server

按[共享使用指引](../bk-cli-shared/SKILL.md)配置 context 并登录。搜索接口仅需应用认证，无需申请接口权限。搜索不会读取本地 MCP 配置、安装服务或调用工具。

```bash
# 浏览第一页
bk-cli mcp search

# 用系统名、业务词或工具名搜索，按分类标识精确筛选
bk-cli mcp search --keyword cmdb --category official

# 查看下一页
bk-cli mcp search --keyword cmdb --category official --limit 10 --offset 10

# 查看候选服务及接入信息
bk-cli mcp search --keyword cmdb \
  --jq '.data.data.results[] | {name, title, tool_names, protocol_type, url, detail_url, install}'
```

- `--keyword` 模糊匹配服务名称、标题、描述、标签、资源名或工具名。没有结果时，去掉分类限制或换用单个关键词。
- `--limit` 必须为正，`--offset` 从 0 开始。服务端默认每页 10 条。若偏移量加本页条数小于 `.data.data.count`，可继续翻页。
- 使用 `--context` 选择部署。用 `--dry-run` 核对网关地址、查询条件和租户。搜索成功不代表有权限调用该服务的工具。

## 查看安装指引

服务端提供 `install` 时，`install.prompt` 说明可用的认证方式，`install.headers` 可能包含租户请求头。只有用户明确要求安装并选定服务后，才核对目标地址、协议和租户，再按客户端要求配置。缺少 `install` 时，可打开 `detail_url` 查看接入方式。

开发或扩展命令请参阅 [AGENTS.md](../../AGENTS.md) 和 [设计文档](../../docs/design.md)。
