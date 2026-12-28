---
name: bk-cli-gse
description: 用 bk-cli gse 按 CMDB 的 bk_agent_id 批量查询 GSE Agent 运行状态或详情。
---

# bk-cli gse — 查询管控平台 Agent

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

从 CMDB 取 `bk_agent_id`，保留前导零。`--agent_id_list` 用逗号分隔，每批最多 1000 个。不能使用 `cloud_id:ip` 或 `0:IP`。

## `list_agent_state`

```bash
bk-cli gse list_agent_state --agent_id_list 02000000000000000000000000000001,02000000000000000000000000000002
```

- 批量查询 Agent 运行状态
- 调用路径：`POST /api/v2/cluster/list_agent_state`

## `list_agent_info`

```bash
bk-cli gse list_agent_info --agent_id_list 02000000000000000000000000000001,02000000000000000000000000000002
```

- 批量查询 Agent 详细信息
- 调用路径：`POST /api/v2/cluster/list_agent_info`
