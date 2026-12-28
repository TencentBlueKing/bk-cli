# AIDev 智能体与标签

## 智能体

### `list_agents`

```bash
bk-cli aidev list_agents --space_id demo-space --page 1 --page_size 20
bk-cli aidev list_agents --space_id all --agent_code demo-agent --agent_name Demo
```

- 按空间、agent_code 或名称查找智能体并取得 ID；结果可能分页。适用于同步前判断资源是否已存在，不应将模糊匹配结果直接当作唯一目标。
- 常用筛选：`fuzzy`、`agent_code`、`agent_name`、`generate_type`、`created_by`、`tag_id`、`tag_name`。

### `create_agent`

```bash
bk-cli aidev create_agent \
  --body '{"space_id":"demo-space","agent_name":"Demo Agent","agent_code":"demo-agent"}'
```

- 创建指定空间的智能体，返回供后续配置更新使用的 Agent ID。适用于该 agent_code 尚不存在时；创建可能联动开发者中心，请先确认空间、编码和名称。
- 请求体结构以 `bk-cli aidev create_agent -h --body-schema` 为准。

### `get_agent`

```bash
bk-cli aidev get_agent --agent_id 1 --space_id demo-space
bk-cli aidev get_agent --agent_id 1 --space_id demo-space --version v1.0.0
```

- 读取指定智能体的配置：不传 version 返回当前草稿配置；传 version 返回指定已发布版本。适用于同步前比对草稿、核对依赖或读取已发布子智能体配置。
- 必填：`agent_id`、`space_id`；`version` 不传时返回当前草稿配置。

### `archive_agent`

```bash
bk-cli aidev archive_agent --agent_id 1 --body '{"space_id":"demo-space"}'
```

- 归档指定智能体；已发布的插件应用可能异步下架。适用于明确要移除智能体时，先核对目标 ID 和资源引用。
- 必填：`agent_id` 和包含真实 `space_id` 的 DELETE 请求体；通过 `--body` 显式传入空间 ID，不支持 `all`。

### `publish_agent`

```bash
bk-cli aidev publish_agent \
  --agent_id 1 \
  --body '{"space_id":"demo-space","agent_id":1}'
```

- 提交指定智能体的发布请求并返回版本与状态。建议不传 version，由平台自动生成：首次为 1.0.0，后续递增末位；仅在确需指定版本号时传入。pending 或 running 表示后台处理中，不等于发布或部署完成。
- 必填：`agent_id` 和请求体。

### `update_agent`

```bash
bk-cli aidev update_agent \
  --agent_id 1 \
  --body '{"space_id":"demo-space","agent_id":1}'
```

- 更新已有智能体的配置，包括模型、Prompt、知识库、Skill 和 MCP 等引用。适用于完成依赖解析及差异核对后同步配置；会改变线上智能体。
- 必填：`agent_id` 和请求体。

### `append_agent_admins`

```bash
bk-cli aidev append_agent_admins \
  --agent_id 1 \
  --body '{"space_id":"demo-space","agent_id":1,"admins":["username"]}'
```

- 向智能体对应的开发者中心插件追加管理员，保留原有成员；不修改 Agent 使用者或空间权限。适用于 Agent 创建后补充管理员。
- 必填：`agent_id` 和请求体；`admins` 必须包含要追加的用户名，省略、`null` 或 `[]` 不会追加任何人。调用方需要空间访问和智能体管理权限。

## 标签

### `list_tags`

```bash
bk-cli aidev list_tags
bk-cli aidev list_tags --scope_name BUSINESS
```

- 获取当前租户指定范围的全量标签树，供智能体配置时选择标签；无需指定空间或智能体。
- 可选：`scope_name`。省略时使用部署配置的智能体标签范围（默认 `default`），业务范围为 `BUSINESS`。`agent` 不是范围名；未识别的值会回退到通用默认范围。
