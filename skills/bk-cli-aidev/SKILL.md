---
name: bk-cli-aidev
description: 当需要通过 `bk-cli aidev` 查询或管理蓝鲸 AIDev 空间、Skill、MCP、Prompt、智能体、知识库、知识文档、凭证、资源引用，或上传/导入相关制品时使用。
---

# bk-cli aidev — 蓝鲸 AIDev 私有 OpenAPI

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

准备创建知识文档时，先看 `bk-cli aidev create_knowledge -h` 的 `Guidance` 和 `Skills`，再用 `-h --body-schema` 核对完整请求体。

完整命令列表以 `bk-cli aidev --help` 为准，单个命令参数以 `bk-cli aidev <action> --help` 为准。

## 输入约定和易错点

- 调用 AIDev 前，按共享 skill 配置当前 context 的登录凭据，并确保身份具有对应空间和 API 权限。支持 Bearer 鉴权的部署可使用个人 token；使用应用与用户凭据时，需要同时提供两种身份并申请对应 API 权限。
- CLI flag 名保持上游 OpenAPI 参数名不变，例如 `space_id`、`skill_id`、`mcp_type`、`agent_code`、`page_size`。
- `list_skills`、`list_agents` 等 GET 列表的 `space_id` 可省略或传 `all`，表示查询当前租户内所有有权限空间；`list_knowledges` 必须在 body 中传真实空间 ID，不支持 `all`。
- 带复杂 request body 的 action 统一通过共享 `--body '<json>'` 传入；执行时要求请求体的 action 会在本地校验 `--body` 非空。
- 查看请求体结构时使用 `bk-cli aidev <action> -h --body-schema`。
- `upload_file` 是文件上传命令，使用 `--file`、`--space_id` 和可选 `--module` 发送 `multipart/form-data`，不使用 `--body`。

## 常用工作流

1. 用 `list_spaces` 确认可访问空间，记录目标 `space_id`。
2. 上传 Skill 或知识 ZIP 时，先用 `upload_file` 或 `get_upload_url` 得到制品地址，再调用 Skill upsert 或知识导入命令。
3. 管理 Skill、MCP、Prompt、智能体前，先用对应 `list_*` 命令定位 ID；写操作优先在测试空间或测试 stage 验证。
4. 管理智能体时，通常按“创建/更新 Agent → 绑定 Skill / MCP / KnowledgeBase → `publish_agent` 发布”的顺序操作。
5. 上传后用 `check_upload_status` 核对制品。导入或重建知识后用 `get_knowledge_status` 查处理状态。
6. 管理凭证时，先用 `list_credential_types` 确认凭证类型，再创建、绑定、解绑或删除凭证。

## 按资源选择命令

先读对应分组链接，核对字段、示例和限制。分页查全并按编码核实 ID。覆盖、归档、删除前检查版本和引用。凭证和临时链接不得回显。下方示例仅示意输入，写操作先核对目标和授权。

### 空间

#### `list_spaces`

```bash
bk-cli aidev list_spaces
bk-cli aidev list_spaces --keyword demo
```

- 列出当前调用身份可访问的空间及 space_id，支持关键词过滤。适用于尚未确定目标空间时；该接口不授予空间权限。
- 不需要传 `space_id`；可用 `--keyword` 按空间名称模糊搜索。

### Skill、MCP 与 Prompt

[字段、限制与完整示例](references/resources.md)

#### `list_skills`

按空间和 fuzzy 关键词筛选 Skill 并取得 ID。

#### `upsert_skill`

按 `skill_code` 创建或更新 Skill。默认允许同版本覆盖，需禁止时传 `"allow_version_overwrite":false`。

#### `get_skill`

读取指定 Skill 的配置。

#### `archive_skill`

```bash
bk-cli aidev archive_skill --skill_id 1 --body '{"space_id":"demo-space"}'
```

#### `get_skill_download_url`

获取指定 Skill 文件的临时下载链接。

#### `list_skill_versions`

列出指定 Skill 的历史版本。

#### `list_mcps`

按空间、mcp_code 和类型列出 MCP 候选，结果可能分页。

#### `create_mcp`

```bash
bk-cli aidev create_mcp \
  --body '{"space_id":"demo-space","mcp_name":"Demo MCP","mcp_code":"demo-mcp","url":"https://mcp.example.com/mcp","protocol":"streamable_http","credential_type":"custom","description":"demo description","credential_id":1}'
```

#### `get_mcp`

按类型和 ID 读取 MCP 详情。

#### `get_mcp_register_json`

获取指定类型和 ID 的 MCP 注册 JSON，供外部客户端注册工具。

#### `get_mcp_by_code`

按 mcp_type 和 mcp_code 精确解析 MCP 的 ID、类型及可用范围。

#### `get_resource_mcp`

读取指定资源型 MCP 的详情。

#### `list_prompts`

按空间和筛选条件列出 Prompt，结果可能分页。

#### `upsert_prompt`

按当前空间的 prompt_code 创建或更新独立 Prompt。

#### `get_prompt`

读取指定 Prompt 的详细配置。

### 智能体与标签

[字段、限制与完整示例](references/agents.md)

#### `list_agents`

按空间、agent_code 或名称查找智能体并取得 ID。

#### `create_agent`

创建指定空间的智能体，返回供后续配置更新使用的 Agent ID。

#### `get_agent`

读取指定智能体的配置，省略 `version` 时返回当前草稿。

#### `archive_agent`

```bash
bk-cli aidev archive_agent --agent_id 1 --body '{"space_id":"demo-space"}'
```

#### `publish_agent`

提交指定智能体的发布请求并返回版本与状态。

#### `update_agent`

更新已有智能体的配置，包括模型、Prompt、知识库、Skill 和 MCP 等引用。

#### `append_agent_admins`

```bash
bk-cli aidev append_agent_admins \
  --agent_id 1 \
  --body '{"space_id":"demo-space","agent_id":1,"admins":["username"]}'
```

#### `list_tags`

获取当前租户指定范围的全量标签树，供智能体配置时选择标签。

### 知识库与文档

[字段、限制与完整示例](references/knowledge.md)

#### `create_knowledgebase`

在指定空间创建知识库配置并返回 ID。

#### `get_knowledge_stats`

读取指定空间内当前调用身份可访问的知识库与知识文档统计汇总。

#### `list_knowledgebases`

按空间和 knowledgebase_code 筛选知识库并取得 ID。

#### `delete_knowledgebase`

```bash
bk-cli aidev delete_knowledgebase --id 1 --body '{"space_id":"demo-space"}'
```

#### `update_knowledgebase`

更新已有知识库的配置。

#### `query_knowledgebase`

在指定空间对知识库内容发起检索并返回命中结果。

#### `create_knowledge`

```bash
bk-cli aidev create_knowledge \
  --body '{"space_id":"demo-space","knowledge_base_id":1,"knowledge_name":"Demo Knowledge","file_name":"demo.md","file_path":"demo.md","url":"bkrepo://demo.md"}'
```

#### `batch_create_knowledges`

```bash
bk-cli aidev batch_create_knowledges --body '{"space_id":"demo-space","items":[{"knowledge_base_id":1,"knowledge_name":"Demo Knowledge","file_name":"demo.md","file_path":"demo.md","url":"bkrepo://demo.md"}]}'
```

#### `batch_update_knowledges`

```bash
bk-cli aidev batch_update_knowledges --body '{"space_id":"demo-space","items":[{"id":1,"knowledge_name":"Updated Knowledge"}]}'
```

#### `batch_delete_knowledges`

```bash
bk-cli aidev batch_delete_knowledges --body '{"space_id":"demo-space","ids":[1]}'
```

#### `list_knowledges`

列出指定知识库或目录内的知识文档。

#### `preview_knowledge_link`

预览待导入远程链接的内容。

#### `get_knowledge_structure_header`

读取远程文件的结构头信息，供结构化知识导入前确认字段。

#### `verify_knowledge_link`

校验待使用的知识链接是否有效。

#### `preview_knowledge`

读取指定知识文档的预览内容。

#### `get_knowledge_status`

按空间和 anchor_path 查询知识处理状态统计及可见的 ZIP 导入任务。

#### `trigger_knowledge_update`

```bash
bk-cli aidev trigger_knowledge_update --body '{"space_id":"demo-space","id":1}'
```

#### `list_knowledge_update_frequencies`

列出知识文档支持的更新频率选项，供创建或更新配置时选择。

#### `get_knowledge_index_info`

读取指定知识文档的索引配置。

#### `reclean_knowledge`

```bash
bk-cli aidev reclean_knowledge --body '{"space_id":"demo-space","id":1}'
```

#### `delete_knowledge`

```bash
bk-cli aidev delete_knowledge --id 1 --body '{"space_id":"demo-space"}'
```

#### `update_knowledge`

更新指定知识文档的内容或配置。

#### `import_knowledge_archive`

```bash
bk-cli aidev import_knowledge_archive \
  --body '{"space_id":"demo-space","url":"bkrepo://demo.zip","file_name":"demo","file_type":"zip","anchor_path":"/1"}'
```

### 凭证

[字段、限制与完整示例](references/credentials.md)

#### `list_credential_types`

列出可创建的凭证类型和配置字段。

#### `list_credentials`

按空间和筛选条件查找凭证配置，结果可能分页。

#### `create_credential`

```bash
bk-cli aidev create_credential \
  --body '{"credential_name":"demo-credential","credential_type":"custom","credential_detail":{"key":"demo-key","value":"demo-value"},"space_id":"demo-space"}'
```

#### `update_credential`

```bash
bk-cli aidev update_credential \
  --credential_id 1 \
  --body '{"credential_name":"demo-credential","credential_type":"custom","credential_detail":{"key":"demo-key","value":"demo-value"},"space_id":"demo-space","credential_id":1}'
```

#### `batch_delete_credentials`

```bash
bk-cli aidev batch_delete_credentials --body '{"space_id":"demo-space","credential_ids":[1]}'
```

#### `delete_credential`

```bash
bk-cli aidev delete_credential --credential_id 1 --body '{"space_id":"demo-space"}'
```

#### `bind_credential`

将已有凭证绑定到目标资源。

#### `unbind_credential`

解除凭证与目标资源的绑定。

#### `list_credential_references`

查询指定凭证被哪些资源引用。

### 资源引用与集合

[字段、限制与完整示例](references/collections.md)

#### `list_resource_references`

查询哪些 Agent 引用了指定类型和 ID 的资源。

#### `list_collections`

按空间和 collection_code 查找角色 Prompt Collection，取得 collection_id。

#### `upsert_collection`

```bash
bk-cli aidev upsert_collection \
  --body '{"space_id":"demo-space","collection_code":"demo-collection","collection_name":"Demo Collection","content":[{"role":"system","content":"你是示例角色"}]}'
```

#### `get_collection`

读取指定角色 Prompt Collection 的消息内容及配置。

#### `apply_cross_space_resources`

```bash
bk-cli aidev apply_cross_space_resources \
  --body '{"space_id":"demo-space","resource_type":"skill","resource_ids":[1]}'
```

### 上传和导入

[字段、限制与完整示例](references/uploads.md)

#### `upload_file`

直接上传本地文件，返回路径、元数据和过期时间。

#### `get_upload_url`

```bash
bk-cli aidev get_upload_url --body '{"space_id":"demo-space","file_name":"demo.zip","module":"skill"}'
```

#### `check_upload_status`

查询并校验直传文件是否存在、大小范围和 SHA256 格式，返回实际文件大小与摘要。

## 排障建议

- 先用 `--dry-run` 确认请求 URL、stage、query 和 body 是否符合预期。
- 如果报权限错误，同时检查当前登录身份和应用是否已经申请该 AIDev API 权限。
- 如果缺少请求体，先运行 `bk-cli aidev <action> -h --body-schema` 查看字段，再补 `--body`。
