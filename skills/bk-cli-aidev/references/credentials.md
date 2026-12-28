# AIDev 凭证

## 凭证

### `list_credential_types`

```bash
bk-cli aidev list_credential_types
```

- 列出可创建的凭证类型和配置字段。适用于尚不清楚凭证类型或表单结构时；该接口不创建凭证。

### `list_credentials`

```bash
bk-cli aidev list_credentials --space_id demo-space --page 1 --page_size 20
bk-cli aidev list_credentials --space_id all --credential_name demo --credential_types custom
```

- 按空间和筛选条件查找凭证配置，结果可能分页。适用于定位待绑定或待维护的凭证；不要将列表结果当作密钥明文。
- 常用筛选：`credential_name`、`credential_types`、`page`、`page_size`。

### `create_credential`

```bash
bk-cli aidev create_credential \
  --body '{"credential_name":"demo-credential","credential_type":"custom","credential_detail":{"key":"demo-key","value":"demo-value"},"space_id":"demo-space"}'
```

- 在指定空间创建凭证配置，返回凭证 ID。仅在明确需要新凭证且字段已确认时调用；凭证生命周期与绑定关系分开管理。
- 先用 `list_credential_types` 确认类型字段；`custom` 的 `credential_detail` 需要 `key` 和 `value`。
- 请求体结构以 `bk-cli aidev create_credential -h --body-schema` 为准。

### `update_credential`

```bash
bk-cli aidev update_credential \
  --credential_id 1 \
  --body '{"credential_name":"demo-credential","credential_type":"custom","credential_detail":{"key":"demo-key","value":"demo-value"},"space_id":"demo-space","credential_id":1}'
```

- 更新指定凭证的配置。适用于已核对凭证 ID、需要变更字段时；可能影响已绑定该凭证的资源。
- 必填：`credential_id` 和请求体。

### `batch_delete_credentials`

```bash
bk-cli aidev batch_delete_credentials --body '{"space_id":"demo-space","credential_ids":[1]}'
```

- 批量删除指定凭证；先逐项确认 ID 与引用关系。适用于一次清理多个已确认不再使用的凭证。
- 要求 `--body`，结构以 `bk-cli aidev batch_delete_credentials -h --body-schema` 为准。

### `delete_credential`

```bash
bk-cli aidev delete_credential --credential_id 1 --body '{"space_id":"demo-space"}'
```

- 删除指定凭证。先查询引用并确认解绑或影响范围，再执行删除。
- 必填：`credential_id` 和包含真实 `space_id` 的 DELETE 请求体；通过 `--body` 显式传入空间 ID，不支持 `all`。

### `bind_credential`

```bash
bk-cli aidev bind_credential --body '{"space_id":"demo-space","credential_id":1,"resource_type":"mcp","resource_id":1}'
```

- 将已有凭证绑定到目标资源。适用于凭证和资源均已确定时；会改变目标资源的凭证关联。
- 要求 `--body`，结构以 `bk-cli aidev bind_credential -h --body-schema` 为准。

### `unbind_credential`

```bash
bk-cli aidev unbind_credential --body '{"space_id":"demo-space","credential_id":1,"resource_type":"mcp","resource_id":1}'
```

- 解除凭证与目标资源的绑定。适用于明确撤销该关联时；可能影响目标资源调用外部服务。
- 要求 `--body`，结构以 `bk-cli aidev unbind_credential -h --body-schema` 为准。

### `list_credential_references`

```bash
bk-cli aidev list_credential_references --credential_id 1 --space_id demo-space
```

- 查询指定凭证被哪些资源引用。适用于更新、解绑或删除前评估影响。
- 必填：`credential_id`、`space_id`。
