# AIDev Skill、MCP 与 Prompt

## Skill

### `list_skills`

```bash
bk-cli aidev list_skills --space_id demo-space --page 1 --page_size 20
bk-cli aidev list_skills --space_id all --fuzzy demo
```

- 按空间和 fuzzy 关键词筛选 Skill 并取得 ID；结果可能分页，调用方需逐项精确比对 skill_code。适用于同步前查重或 Agent Skill 引用解析。
- 常用筛选：`fuzzy`、`generate_type`、`group_type`、`tag_id`、`tag_name`、`page`、`page_size`。

### `upsert_skill`

```bash
bk-cli aidev upsert_skill \
  --body '{"space_id":"demo-space","skill_code":"demo-skill","skill_name":"Demo Skill","description":"demo description","url":"bkrepo://demo.zip"}'
```

- 使用已上传的 Skill 制品按 skill_code 创建或更新 Skill。已有编码会更新；同版本是否可覆盖受 allow_version_overwrite 控制。适用于完成 ZIP 上传和版本核对后。
- 请求体必填：`space_id`、`skill_code`、`skill_name`、`description`、`url`。
- `url` 通常来自 `upload_file` 或 `get_upload_url` 的上传结果。
- 默认允许覆盖已存在的同版本；需要禁止时在 body 中传 `"allow_version_overwrite":false`。

### `get_skill`

```bash
bk-cli aidev get_skill --skill_id 1 --space_id demo-space
bk-cli aidev get_skill --skill_id 1 --space_id demo-space --version v1.0.0
```

- 读取指定 Skill 的配置；传 version 时读取该版本。适用于同步前比对、确认版本或解析 Agent 引用。
- 必填：`skill_id`、`space_id`；`version` 不传时返回最新版本。

### `archive_skill`

```bash
bk-cli aidev archive_skill --skill_id 1 --body '{"space_id":"demo-space"}'
```

- 归档指定 Skill。先核对目标 ID、版本和 Agent 引用，再执行。
- 必填：`skill_id` 和包含真实 `space_id` 的 DELETE 请求体；通过 `--body` 显式传入空间 ID，不支持 `all`。

### `get_skill_download_url`

```bash
bk-cli aidev get_skill_download_url --skill_id 1 --space_id demo-space
```

- 获取指定 Skill 文件的临时下载链接。适用于核对或下载已有制品；链接有时效，不用于上传新版本。
- 必填：`skill_id`、`space_id`。

### `list_skill_versions`

```bash
bk-cli aidev list_skill_versions --skill_id 1 --space_id demo-space
```

- 列出指定 Skill 的历史版本。适用于选择待查看或下载的版本；不改变当前版本。
- 必填：`skill_id`、`space_id`。

## MCP

### `list_mcps`

```bash
bk-cli aidev list_mcps --space_id demo-space --mcp_type apigw
bk-cli aidev list_mcps --space_id all --fuzzy demo --page 1 --page_size 20
```

- 按空间、mcp_code 和类型列出 MCP 候选，结果可能分页。适用于发现资源；建立 Agent 引用时应改用 by-code 精确确认。
- `mcp_type` 可用于过滤 `apigw` 或 `resource`；未传时同时返回资源型和 APIGW MCP。
- 常用筛选：`agent_code`、`mcp_code`、`mcp_name`、`created_by`、`updated_by`、`tag_names`。

### `create_mcp`

```bash
bk-cli aidev create_mcp \
  --body '{"space_id":"demo-space","mcp_name":"Demo MCP","mcp_code":"demo-mcp","url":"https://mcp.example.com/mcp","protocol":"streamable_http","credential_type":"custom","description":"demo description","credential_id":1}'
```

- 在指定空间创建 MCP 配置。适用于确需新建 MCP 时；Agent 引用已有 MCP 应先使用 by-code 精确查询。
- `url` 必须是 HTTP(S) MCP 服务地址，不能使用上传制品地址。`credential_type` 为 `custom` 时必须同时传 `credential_id`；`null` 不需要凭证 ID，`blueapps` 还要求蓝鲸网关 URL。
- 请求体结构以 `bk-cli aidev create_mcp -h --body-schema` 为准。

### `get_mcp`

```bash
bk-cli aidev get_mcp --mcp_id 1 --mcp_type apigw --space_id demo-space
bk-cli aidev get_mcp --mcp_id 1 --mcp_type resource --space_id demo-space
```

- 按类型和 ID 读取 MCP 详情。适用于已取得准确 ID 后核对资源型或 APIGW MCP 配置。
- 必填：`mcp_id`、`mcp_type`、`space_id`；`mcp_type` 常见值为 `apigw` 或 `resource`。
- 查询 APIGW 授权相关 MCP 时可补 `--agent_code`。

### `get_mcp_register_json`

```bash
bk-cli aidev get_mcp_register_json --mcp_id 1 --mcp_type apigw --space_id demo-space
```

- 获取指定类型和 ID 的 MCP 注册 JSON，供外部客户端注册工具；不创建 MCP，也不授权 Agent。
- 必填：`mcp_id`、`mcp_type`、`space_id`；查询 APIGW 授权相关 MCP 时可补 `--agent_code`。

### `get_mcp_by_code`

```bash
bk-cli aidev get_mcp_by_code --mcp_code demo-mcp
bk-cli aidev get_mcp_by_code --mcp_code demo-mcp --space_id demo-space --mcp_type apigw --agent_code demo-agent
```

- 按 mcp_type 和 mcp_code 精确解析 MCP 的 ID、类型及可用范围。适用于 Agent 配置引用 MCP 时；传 agent_code 可按目标 Agent 的关联场景检查 APIGW MCP。
- 必填：`mcp_code`；`space_id` 可省略或传 `all`。

### `get_resource_mcp`

```bash
bk-cli aidev get_resource_mcp --mcp_id 1 --space_id demo-space
```

- 读取指定资源型 MCP 的详情。适用于已知资源型 MCP ID 时核对配置。
- 必填：`mcp_id`、`space_id`。

## Prompt

### `list_prompts`

```bash
bk-cli aidev list_prompts --space_id demo-space --page 1 --page_size 20
bk-cli aidev list_prompts --space_id all --prompt_code demo --prompt_name Demo
```

- 按空间和筛选条件列出 Prompt，结果可能分页。适用于定位已有 Prompt code 或 ID；Agent 的 inline Prompt 不需先创建独立 Prompt。
- 常用筛选：`fuzzy`、`prompt_code`、`prompt_name`、`generate_type`、`group_type`、`created_by`、`tag_id`、`tag_name`。

### `upsert_prompt`

```bash
bk-cli aidev upsert_prompt \
  --body '{"space_id":"demo-space","prompt_code":"demo-prompt","prompt_name":"Demo Prompt","content":"demo content"}'
```

- 按当前空间的 prompt_code 创建或更新独立 Prompt。适用于确需维护可复用 Prompt 时；已有编码会更新线上内容。
- 请求体结构以 `bk-cli aidev upsert_prompt -h --body-schema` 为准。

### `get_prompt`

```bash
bk-cli aidev get_prompt --prompt_id 1 --space_id demo-space
```

- 读取指定 Prompt 的详细配置。适用于复用或变更已有 Prompt 前核对内容。
- 必填：`prompt_id`、`space_id`。
