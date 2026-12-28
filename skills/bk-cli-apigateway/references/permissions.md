# 查询与申请网关权限

## list_current_app_permissions

查询服务端识别的当前认证应用的网关或资源授权情况，属于只读操作，无需用户确认。通过 `--context` 选择对应应用凭据，无需且不支持 `target_app_code`。认证遵循共享凭据规则：可使用应用凭据、满足应用认证要求的 `access_token`，或部署支持的个人 token；查询对象由服务端确定。下文权限申请命令的专属凭据限制不适用于查询。

```text
bk-cli apigateway list_current_app_permissions --grant_dimension <gateway|resource> \
  [--gateway_name <name>] [--resource_name <name>] [--limit <n>] [--offset <n>]
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--grant_dimension` | string | **是** | `gateway` 按网关查询；`resource` 按资源查询 |
| `--gateway_name` | string | 否 | 网关名称，精确匹配 |
| `--resource_name` | string | 否 | 资源名称，精确匹配，仅在 `resource` 维度生效 |
| `--limit` | int | 否 | 单页大小，接口默认 `10` |
| `--offset` | int | 否 | 相对于完整列表的起始偏移，接口默认 `0` |

```bash
# 分别查询网关和资源授权
bk-cli apigateway list_current_app_permissions --grant_dimension gateway
bk-cli apigateway list_current_app_permissions --grant_dimension resource

# 查询指定网关、指定资源
bk-cli apigateway list_current_app_permissions --grant_dimension resource \
  --gateway_name bk-demo --resource_name user_query

# 查询下一页
bk-cli apigateway list_current_app_permissions --grant_dimension resource --limit 10 --offset 10

# 选择应用 context 并提取单页结果
bk-cli apigateway list_current_app_permissions --context my-app \
  --grant_dimension gateway --jq '.data.data'
```

响应保持完整 JSON envelope：`data.data.count` 是筛选后的总数，`data.data.results` 是当前页记录，包含 `bk_app_code`、`gateway_name`、`resource_name`、`expires`、`grant_type` 等字段。**命令只返回一页，不自动遍历分页；不能把单页结果当作完整列表。** 逐页增加 `offset` 并结合总数读取后续记录。

**查询结果可能包含已过期授权。** `expires` 为 `null` 表示永久有效；其他值需要结合其中的时区和当前时间判断是否过期，不能仅因记录存在就认定仍有权限。网关和资源维度分别查询，网关维度的 `resource_name` 为空；有效的网关授权也可覆盖该网关的资源，不能因资源维度未查到记录就重复申请。

Agent 应先在两个维度查询并完成分页、有效期检查，再判断是否需要申请。若缺少有效授权，汇总同一网关需要的资源，向用户说明应用、网关、资源范围、有效期和原因，取得本次明确确认后使用 `apply_gateway_permission` 批量申请。提交成功不代表权限已获批，后续仍需关注审批并重新查询。

## apply_gateway_permission

调用 `v2_open_apply_gateway_permission` 申请网关或批量 API 权限。需要应用身份；`target_app_code` 必须与请求使用的应用一致。

**仅允许使用应用 `bk_app_code` + `bk_app_secret` 认证，禁止 `access_token` 和 `personal_token`。** token context、显式 `Authorization: Bearer`、含 `access_token` / `personal_token` 的 `X-Bkapi-Authorization` 在预览和提交时均返回 `unsupported_credential_type`，不会发送请求。覆盖 `X-Bkapi-Authorization` 时必须提供非空的 `bk_app_code` 和 `bk_app_secret`。

**Agent 若只有 access_token 或个人 token，必须停止申请，告知用户联系应用开发者处理。不得改用原始 `api`、覆盖 header 或自动重试来绕过限制。** 经授权使用应用凭据时，可通过 `--context` 选择对应 context，或使用 `bk_app_code` / `bk_app_secret` 加 `bk_token` / `bk_ticket` 登录；本命令生成的认证头仅携带应用凭据。

**Agent 每次实际提交前必须询问用户，确认目标网关、申请应用、资源范围、有效期和原因；暂不允许跳过询问。** 提交会创建申请单并触发通知和审批，成本较高。只有用户明确同意本次具体请求后才能传 `--confirmed`，该参数只是记录已获同意，不能代替询问。用户拒绝或尚未同意时停止提交；申请内容变化后需重新预览并确认。

先汇总同一网关所需的接口，用一个 `resource_names` 数组批量申请，避免逐接口创建申请单。只有用户明确同意整网关范围时才用 `grant_dimension: gateway`。不要自动重试，重试可能创建重复申请单。

```text
bk-cli apigateway apply_gateway_permission --gateway_name <name> --body @permission.json [--dry-run | --confirmed]
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--gateway_name` | string | **是** | 要申请权限的目标网关，必须匹配 `^[a-z][a-z0-9-]{2,29}$` |
| `--body` | string | **是** | JSON 请求体，支持内联 JSON、`@file` 或 `-` 从 stdin 读取 |
| `--confirmed` | bool | **实际提交时是** | 仅在用户明确同意本次具体申请后传入 |
| `--dry-run` | bool | 否 | 只预览，不创建申请单，不需要确认 |

准备 `permission.json`，将应用、申请人、网关和接口名替换为实际确认的值：

```json
{
  "target_app_code": "my-app",
  "grant_dimension": "resource",
  "resource_names": ["user_query", "user_create"],
  "applicant": "developer",
  "expire_days": 180,
  "reason": "Read and create users for the integration"
}
```

`target_app_code`、`grant_dimension`、`applicant` 必填；按资源申请时 `resource_names` 必填，必须是非空字符串数组。`grant_dimension` 只能为 `resource` 或 `gateway`；整网关申请无需 `resource_names`。`expire_days` 可选，整数 `0` 或省略表示永久，`180` 表示 6 个月，`360` 表示 12 个月；`reason` 可选。

```bash
# 先预览，向用户说明具体申请内容及通知、审批成本
bk-cli apigateway apply_gateway_permission --gateway_name bk-iam \
  --body @permission.json --dry-run
```

获得用户确认后单独执行提交命令。

```bash
# 仅在用户明确同意上述具体申请后提交
bk-cli apigateway apply_gateway_permission --gateway_name bk-iam \
  --body @permission.json --confirmed
```

不传 `--confirmed` 或传 `--confirmed=false` 时，实际提交返回 `confirmation_required`，不会发起请求。预览和提交沿用共享请求层的 JSON 语法校验和内联、文件、stdin 读取规则；非法 JSON 返回 `request_error`，不会发送请求。原始 body 保持不变；请求体结构、字段类型、必填字段、申请范围、资源列表、有效期以及是否允许申请均由服务端校验。

返回值保持 JSON envelope 和完整上游响应。提交成功后，向用户展示 `data.data.record_id` 申请单号（`message` 也会展示返回的单号），大单号应保持原值。**提交成功不表示权限已获批。** 响应中若有非空 `itsm_ticket_id`、`itsm_ticket_url`，展示对应工单和审批链接；若返回审批人或其他审批信息，也一并告知用户。没有返回链接或审批人时不要猜测，不要把申请单号当作审批完成状态。
