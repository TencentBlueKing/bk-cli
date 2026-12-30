# 监控权限诊断、状态和请求结果

预检与服务端实际执行的授权各自判定。先确认失败阶段，再处理资源、权限或查询参数。

## 6. 权限与问题定位

### 有权限才可查询；缺权限时给出下一步

```bash
# 查看当前用户在业务下的日志权限状态
bk-cli monitor permission list --bk_biz_id '<业务ID>' --module log --missing_only

# 检查具体工具与索引集的权限，不读取日志正文
bk-cli monitor permission check --bk_biz_id '<业务ID>' \
  --tool get_index_set_fields --body '{"index_set_id":<索引集ID>}'

# 获取申请入口，不会自动提交申请
bk-cli monitor permission apply --bk_biz_id '<业务ID>' --tool search_logs \
  --body '{"target_type":"index_set","index_set_id":<索引集ID>}'
```

这里 JSON 中的索引集 ID 应替换为整数，不带引号。上述单工具 `permission check/apply` 需要服务端判定，不支持 `--dry-run`。

`permission list` 和 `permission apply --module` 会先读取所选模块的完整目录。每个模块最多读取 20 页，每页 100 条。目录缺页、重复或分页信息不一致时会返回错误。检查单个工具可以用 `--tool`。

CLI 会根据服务端结果说明缺少哪类权限，并返回可用的申请链接。用户自行打开链接申请。`all_of` 下的权限需要全部满足，`any_of` 下满足任一项即可。具体工具的权限路径见帮助和服务端契约。

旧版业务权限 API 通过 `authorized` 和 `missing_permissions` 返回判定。CLI 核对 Schema、工具、Action 与业务后展示缺失项。SQL 使用 BkBase 结果表。`collect list_result_tables --scenario_id bkdata` 可以查带 ES 存储的表，结果可能包含关联空间的表。SQL 执行时会重新检查表归属。

### 根据错误类型处理，而不是盲目重试

| 提示 | 应当怎么做 |
| --- | --- |
| `needs_resource` | 补齐索引集、应用等具体资源；这不等于无权 |
| `permission_missing` / `permission_denied` | 查看权限诊断和服务端申请指引 |
| `resource_not_visible` / `resource_not_found` | 从当前账号可见目录重新核对资源，必要时联系维护者 |
| `resource_blocked` | 联系维护者核查资源元数据，不应反复申请更多权限 |
| `profile_context_mismatch` / `profile_business_mismatch` | Profile 与显式范围冲突，确认配置后再查 |
| `needs_component` / `needs_binding` | 用 `profile show` 查看配置，再明确选择 |
| `response_scope_mismatch` | 列表业务归属与请求不一致或无法确认，核对 Profile、业务选择和服务端接口 |
| `invalid_response` | 接口响应缺少约定结构，联系维护者核对接口契约 |
| `api_not_found` | 核对 stage、网关前台路径、后端映射和服务路由/版本 |
| `response_too_large` | 缩小查询范围或减少字段；仅发现事件来源时传 `--return_dimensions=false` |
| `invalid_arguments` | 请求参数或查询语句（如 PromQL / SQL）不符合服务端要求；按错误提示修正后重试 |
| `upstream_timeout` | 上游查询或服务处理超时；尝试缩小时间范围、增大步长或稍后重试，并保留请求 ID 排查 |
| `rate_limited` | 请求触发限流；降低查询频率或稍后重试，并保留请求 ID 排查 |
| `relation_route_unavailable` | 业务缺可用关联存储路由，联系平台管理员检查数据接入和路由 |
| `retry_later` | 服务端没有成功返回；不能据此断言权限拒绝，保留请求 ID 排查 |
| `permission_catalog_incomplete` | 当前目录无法确认完整；稍后重试或按单个工具检查权限 |
| `permission_response_invalid` | 权限响应仍不一致或无法确定目标，保持停止状态，不绕过预检 |
| `auth_failed` | 在对应数据来源更新登录状态；不通过换账号或换来源掩盖错误 |

可用 `status` 检查当前状态，或先做离线检查：

```bash
bk-cli monitor status
bk-cli monitor status --offline
```

离线检查不会验证登录是否有效；`skipped` 表示未检查，`warn` 也不等于该项通过。带 `--profile` 的在线状态检查还会检查该配置的资源元数据。

## 7. 结果使用与产品边界

- **输出可供程序处理。** 命令返回结构化 JSON，包含成功状态和数据；错误带有错误码，适用时提供下一步命令。脚本应同时检查退出码及结果，不能只看是否输出了 JSON。
- **可先预览请求。** 在查询命令后加 `--dry-run`，检查实际业务、资源和时间范围，不发送查询；这不证明权限或查询表达式有效。带 `now` / `since` 的预览与执行会分别取时钟，精确复现时应固定两个时间边界。
- **空结果不是“没有故障”。** 它只表示本次范围与条件没有命中；CLI 不会自动扩大时间、换索引或切换数据来源。
- **明确区分查询和变更。** Profile 和自动探测只调用只读工具。配置变更需要单独确认。当前没有文件导出下载、即时 Profiling 采集或即时拨测入口。
- **不替代分析判断。** CLI 提供数据和可复用查询，不保证自动得出根因；指标口径、过滤条件和处置动作仍需结合业务确认。
- **不强制迁移。** 它可以与观测页面及已有 MCP 入口并行使用；共同遵守服务端权限，但不代表不同入口的登录状态和配置可直接互换。

建议从一个明确业务、一个短时间窗和一种数据开始，确认来源与结果后，再加入其他观测数据或自动化流程。

## 通用请求参数与输出

业务命令逐一调用对应的 HTTP API。GET 参数位于 query，标量数组按重复 key 发送，预览中统一展示在 `request.params`。POST 参数位于 JSON body。`--body` 接受业务参数对象、`@file` 或 stdin，用来替代具名参数和 `--since`、`--scene/--where/--filter`、`--from` 等便捷参数。查询命令会转换顶层时间，Profile 会补齐缺失字段、检查范围冲突，并将 `log.filters` 叠加到 `search_logs` 的日志行过滤。结构化参数按当前命令帮助传 JSON。

- `--stage` 选择网关 stage，默认 `prod`；context 选择部署，两者独立。
- `--header` 可重复，支持本次请求的租户和其他 header 覆盖；相同选项也用于权限与 Profile 预检的中间请求。认证规则和脱敏约定见共享 Skill。
- `--jq` 投影最终完整 envelope，包含显式 Profile 的来源信息，不在中间请求上执行。表达式语法错误在请求前失败；投影执行失败会保留完整原结果并返回非零，不重发查询。

```bash
bk-cli monitor log search_logs --profile checkout-prod --since 15m \
  --stage testing --header 'X-Example:probe' --jq '.data'

bk-cli monitor log search_logs --profile checkout-prod --since 15m \
  --dry-run --jq '{source:.profile.name,args:.request.body}'
```

Profile `check` 验证当前工具最终解析出的资源。只有元数据工具本身（如 `list_time_series_metrics`、`get_index_set_fields`）会做元数据检查，工具预设覆盖的表或索引按覆盖后的值检查；`execute_sql_query` 使用 BkBase 结果表，不能用时序分组接口验证，结果保持 `permission_only`。`permission_only` 表示没有完成该资源的元数据验证，不能写成资源已验证或 SQL 已执行。
