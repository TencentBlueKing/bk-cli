# AIDev 资源引用与集合

## 资源引用与资源集合

### `list_resource_references`

```bash
bk-cli aidev list_resource_references --instance_id 1 --resource_type skill --space_id demo-space
```

- 查询哪些 Agent 引用了指定类型和 ID 的资源。适用于删除或变更 Skill、MCP、知识库等资源前评估影响。
- 必填：`instance_id`、`resource_type`、`space_id`；`resource_type` 常见值包括 `agent`、`collection`、`knowledgebase`、`llm`、`mcp`、`skill`、`tool`。

### `list_collections`

```bash
bk-cli aidev list_collections --space_id demo-space --collection_name Demo
bk-cli aidev list_collections --space_id all --collection_code demo-collection
```

- 按空间和 collection_code 查找角色 Prompt Collection，取得 collection_id；结果可能分页。适用于 Agent 引用解析或同步前查重。
- 常用筛选：`collection_code`、`collection_name`、`page`、`page_size`。

### `upsert_collection`

```bash
bk-cli aidev upsert_collection \
  --body '{"space_id":"demo-space","collection_code":"demo-collection","collection_name":"Demo Collection","content":[{"role":"system","content":"你是示例角色"}]}'
```

- 按 collection_code 创建或更新角色 Prompt Collection，并返回 collection_id。适用于同步 Agent 所引用的角色指令；已有编码会更新线上内容。
- `content` 至少包含一条消息，第一条 `role` 必须为 `system`，消息 `content` 不能为空。
- 请求体结构以 `bk-cli aidev upsert_collection -h --body-schema` 为准。

### `get_collection`

```bash
bk-cli aidev get_collection --collection_id 1 --space_id demo-space
```

- 读取指定角色 Prompt Collection 的消息内容及配置。适用于同步前比对，或确认 Agent 引用的现有 Collection。
- 必填：`collection_id`、`space_id`。

### `apply_cross_space_resources`

```bash
bk-cli aidev apply_cross_space_resources \
  --body '{"space_id":"demo-space","resource_type":"skill","resource_ids":[1]}'
```

- 为指定资源发起跨空间使用申请，返回请求 ID 和审批工单信息。适用于目标空间尚无资源使用权限时；提交申请不等于授权已生效。
- 请求体结构以 `bk-cli aidev apply_cross_space_resources -h --body-schema` 为准。
