# AIDev 知识库与文档

## 知识库

### `create_knowledgebase`

```bash
bk-cli aidev create_knowledgebase --body '{"space_id":"demo-space","name":"demo"}'
```

- 在指定空间创建知识库配置并返回 ID。适用于 knowledgebase_code 不存在时；文档内容需另行上传和导入。
- 请求体结构以 `bk-cli aidev create_knowledgebase -h --body-schema` 为准。

### `get_knowledge_stats`

```bash
bk-cli aidev get_knowledge_stats --space_id demo-space
```

- 读取指定空间内当前调用身份可访问的知识库与知识文档统计汇总。适用于了解数量和文件大小；不按单个知识库 ID 查询，也不返回完整配置。
- 必填：`space_id`。

### `list_knowledgebases`

```bash
bk-cli aidev list_knowledgebases
```

- 按空间和 knowledgebase_code 筛选知识库并取得 ID；编码筛选为模糊匹配，调用方需逐项精确比对。这是只读查询，虽然使用 POST，结果可能分页。适用于同步前查重或 Agent 引用解析。
- 请求参数以 `bk-cli aidev list_knowledgebases --help` 为准。

### `delete_knowledgebase`

```bash
bk-cli aidev delete_knowledgebase --id 1 --body '{"space_id":"demo-space"}'
```

- 删除指定知识库。先确认其中知识、Agent 引用及删除影响，再执行。
- 必填：`id` 和包含真实 `space_id` 的 DELETE 请求体；通过 `--body` 显式传入空间 ID，不支持 `all`。

### `update_knowledgebase`

```bash
bk-cli aidev update_knowledgebase \
  --id 1 \
  --body '{"space_id":"demo-space","id":1}'
```

- 更新已有知识库的配置。适用于查到 ID 且完成配置差异核对后；不会单独完成知识文档 ZIP 导入。
- 必填：`id` 和请求体。

### `query_knowledgebase`

```bash
bk-cli aidev query_knowledgebase --body '{"space_id":"demo-space","query":"hello"}'
```

- 在指定空间对知识库内容发起检索并返回命中结果。适用于回答知识问题；不用于查找知识库配置或同步文档。
- 请求体结构以 `bk-cli aidev query_knowledgebase -h --body-schema` 为准。

## 知识文档

### `create_knowledge`

```bash
bk-cli aidev create_knowledge \
  --body '{"space_id":"demo-space","knowledge_base_id":1,"knowledge_name":"Demo Knowledge","file_name":"demo.md","file_path":"demo.md","url":"bkrepo://demo.md"}'
```

- 在指定知识库中创建一条知识文档。适用于单篇新增；批量或整目录 ZIP 同步应选择相应接口。
- 上传结果放在 `url`；`file_path` 是知识库内相对路径，文件名必须和 `file_name` 一致，例如 `demo.md`。
- 请求体结构以 `bk-cli aidev create_knowledge -h --body-schema` 为准。

### `batch_create_knowledges`

```bash
bk-cli aidev batch_create_knowledges --body '{"space_id":"demo-space","items":[{"knowledge_base_id":1,"knowledge_name":"Demo Knowledge","file_name":"demo.md","file_path":"demo.md","url":"bkrepo://demo.md"}]}'
```

- 一次创建多条知识文档。适用于已确认同一批输入的多篇新增；整目录 ZIP 同步使用 archive/import。
- 要求 `--body`，结构以 `bk-cli aidev batch_create_knowledges -h --body-schema` 为准。

### `batch_update_knowledges`

```bash
bk-cli aidev batch_update_knowledges --body '{"space_id":"demo-space","items":[{"id":1,"knowledge_name":"Updated Knowledge"}]}'
```

- 一次更新多条已有知识文档。适用于每条目标 ID 和修改内容均已确认的批量操作。
- 要求 `--body`，结构以 `bk-cli aidev batch_update_knowledges -h --body-schema` 为准。

### `batch_delete_knowledges`

```bash
bk-cli aidev batch_delete_knowledges --body '{"space_id":"demo-space","ids":[1]}'
```

- 一次删除多条知识文档。适用于已逐项核对目标 ID 和删除影响的批量清理。
- 要求 `--body`，结构以 `bk-cli aidev batch_delete_knowledges -h --body-schema` 为准。

### `list_knowledges`

```bash
bk-cli aidev list_knowledges --body '{"space_id":"demo-space"}'
```

- 列出指定知识库或目录内的知识文档；这是只读查询，虽然使用 POST。适用于确认导入后的文档范围或定位文档 ID。
- 该列表接口通过 body 传查询条件，`space_id` 必须是真实空间 ID，不能省略或传 `all`。

### `preview_knowledge_link`

```bash
bk-cli aidev preview_knowledge_link --body '{"space_id":"demo-space","url":"bkrepo://demo.zip"}'
```

- 预览待导入远程链接的内容。适用于创建链接型知识前检查可读取性；不创建知识文档。
- 要求 `--body`，结构以 `bk-cli aidev preview_knowledge_link -h --body-schema` 为准。

### `get_knowledge_structure_header`

```bash
bk-cli aidev get_knowledge_structure_header --body '{"space_id":"demo-space","url":"bkrepo://demo.zip"}'
```

- 读取远程文件的结构头信息，供结构化知识导入前确认字段；不创建或更新知识。
- 要求 `--body`，结构以 `bk-cli aidev get_knowledge_structure_header -h --body-schema` 为准。

### `verify_knowledge_link`

```bash
bk-cli aidev verify_knowledge_link --body '{"space_id":"demo-space","url":"bkrepo://demo.zip","knowledgebase_type":"document"}'
```

- 校验待使用的知识链接是否有效。适用于创建或更新链接型知识前预检；不保存文档。
- 要求 `--body`，结构以 `bk-cli aidev verify_knowledge_link -h --body-schema` 为准。

### `preview_knowledge`

```bash
bk-cli aidev preview_knowledge --id 1 --space_id demo-space
```

- 读取指定知识文档的预览内容。适用于核对正文，不用于获取完整索引配置。
- 必填：`id`、`space_id`。

### `get_knowledge_status`

```bash
bk-cli aidev get_knowledge_status --space_id demo-space
bk-cli aidev get_knowledge_status --space_id demo-space --anchor_path /1 --group_type document
```

- 按空间和 anchor_path 查询知识处理状态统计及可见的 ZIP 导入任务。适用于导入前检查是否已有任务，或提交后查询进度；不触发重试。
- 必填：`space_id`；可补 `anchor_path`、`group_type`。

### `trigger_knowledge_update`

```bash
bk-cli aidev trigger_knowledge_update --body '{"space_id":"demo-space","id":1}'
```

- 触发已有知识文档的更新任务。适用于明确需要重新抓取或更新时；可能产生后台处理。
- 不传 `anchor_path` 时必须提供文档 `id`；示例更新知识文档 1。
- 要求 `--body`，结构以 `bk-cli aidev trigger_knowledge_update -h --body-schema` 为准。

### `list_knowledge_update_frequencies`

```bash
bk-cli aidev list_knowledge_update_frequencies
```

- 列出知识文档支持的更新频率选项，供创建或更新配置时选择；不触发更新。

### `get_knowledge_index_info`

```bash
bk-cli aidev get_knowledge_index_info --id 1 --space_id demo-space
```

- 读取指定知识文档的索引配置。适用于核对切分、清洗和检索设置；不返回文档正文。
- 必填：`id`、`space_id`。

### `reclean_knowledge`

```bash
bk-cli aidev reclean_knowledge --body '{"space_id":"demo-space","id":1}'
```

- 按当前或指定导入链路重新清洗并重建知识产物。适用于确认现有产物需重建时；会触发后台处理。
- 请求体中 `id` 或非空 `ids` 至少提供一个，选定待重新清洗的文档。
- 要求 `--body`，结构以 `bk-cli aidev reclean_knowledge -h --body-schema` 为准。

### `delete_knowledge`

```bash
bk-cli aidev delete_knowledge --id 1 --body '{"space_id":"demo-space"}'
```

- 删除指定知识文档。适用于明确移除单篇文档时，先确认 ID 和影响。
- 必填：`id` 和包含真实 `space_id` 的 DELETE 请求体；通过 `--body` 显式传入空间 ID，不支持 `all`。

### `update_knowledge`

```bash
bk-cli aidev update_knowledge \
  --id 1 \
  --body '{"space_id":"demo-space","id":1}'
```

- 更新指定知识文档的内容或配置。适用于已定位文档 ID 的单篇修改。
- 必填：`id` 和请求体。

### `import_knowledge_archive`

```bash
bk-cli aidev import_knowledge_archive \
  --body '{"space_id":"demo-space","url":"bkrepo://demo.zip","file_name":"demo","file_type":"zip","anchor_path":"/1"}'
```

- 将已上传或远程 ZIP 异步导入指定 anchor_path，并覆盖目标目录内容。适用于目录化文档同步；返回任务 ID 后用相同 anchor_path 查询 status_info，不应把提交成功当作处理完成。
- `anchor_path` 必须为 `/<知识库ID>` 或 `/<知识库ID>/<目录>`，不能只传 `/`；示例 `/1` 指知识库 1。
- 导入进度可用相同 `anchor_path` 调用 `get_knowledge_status` 查询。
