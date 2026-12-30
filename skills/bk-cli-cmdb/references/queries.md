# CMDB 查询命令

先在 [CMDB 入口](../SKILL.md) 核对业务、凭据及输入约定。

### 业务与拓扑

#### `search_business`

```text
bk-cli cmdb search_business [--bk_biz_id <id> | --bk_biz_ids <id,id,...>] [flags]
```

- 未显式传 `--body` 时，必须二选一提供 `--bk_biz_id` 或 `--bk_biz_ids`
- 默认 `--fields bk_biz_id,bk_biz_name,bk_biz_maintainer,bk_biz_productor`
- 默认 `--limit 500`
- 默认 `--supplier_account 0`
- 调用路径：`POST /api/v3/open/biz/search/{supplier_account}/`

#### `get_biz_internal_module`

```text
bk-cli cmdb get_biz_internal_module --bk_biz_id <id> [--supplier_account 0]
```

- 获取业务内置模块（空闲机 / 故障机 / 待回收）
- 调用路径：`GET /api/v3/open/topo/internal/{supplier_account}/{bk_biz_id}`

### 集群与模块

#### `search_set`

```text
bk-cli cmdb search_set --bk_biz_id <id> [flags]
```

- 默认 `--fields bk_set_id,bk_set_name`
- 默认 `--limit 500`
- 可选过滤：`--bk_set_name`、`--bk_set_id`
- 调用路径：`POST /api/v3/open/set/search/{supplier_account}/{bk_biz_id}`

#### `create_set`

```text
bk-cli cmdb create_set --bk_biz_id <id> --bk_set_name <name> [flags]
```

- 默认 `bk_parent_id = bk_biz_id`
- 默认 `set_template_id = 0`
- 固定发送 `default = 0`
- 可选字段：`--bk_set_env`、`--bk_service_status`、`--bk_set_desc`、`--bk_capacity`
- 调用路径：`POST /api/v3/open/set/{bk_biz_id}`

#### `search_module`

```text
bk-cli cmdb search_module --bk_biz_id <id> --bk_set_id <id> [flags]
```

- 默认 `--fields bk_module_id,bk_module_name`
- 默认 `--limit 500`
- 可选过滤：`--bk_module_name`、`--bk_module_id`
- 调用路径：`POST /api/v3/open/module/search/{supplier_account}/{bk_biz_id}/{bk_set_id}`

#### `create_module`

```text
bk-cli cmdb create_module --bk_biz_id <id> --bk_set_id <id> --bk_module_name <name> [flags]
```

- 默认 `bk_parent_id = bk_set_id`
- 可选字段：`--bk_module_type`、`--operator`、`--bk_bak_operator`、`--service_template_id`、`--service_category_id`
- 调用路径：`POST /api/v3/open/module/{bk_biz_id}/{bk_set_id}`

### 主机查询

#### `list_biz_hosts_all`

```text
bk-cli cmdb list_biz_hosts_all --bk_biz_id <id> [--bk_set_id <id>] [--bk_module_id <id>] [--page_limit 500]
```

- 命令会自动循环拉取所有分页结果并聚合返回。任一页 HTTP 失败立即停止，返回失败页的 `ok:false`、`status` 和原响应体。退出 0 仍需检查 `ok`。
- 不暴露 `--body`
- dry-run 只预览第一页请求，并在 `data.pagination` 里补充分页元数据
- `data.count` 和 `data.info` 给出去重后的结果。`data.pagination.returned` 等于 `data.count`，`reported_total` 是最后一页报告的总数。
- 用于要求完整结果的操作前，同时检查 `ok` 和 `data.pagination.complete`。分页期间总数变化（`count_changed`）、出现重复主机（`duplicate_hosts`）或去重数与上游总数不符（`total_mismatch`）时，`complete` 为 `false`，`reason` 记录首个适用原因。此时可保留已取结果供检查，待主机清单稳定后重新查询。
- 短页后仍有上游报告的数据时，命令按实际读到的条数翻页。某个非空页没有新增主机时返回 `pagination_inconsistent`，达到页数限制时返回 `pagination_limit`。分页结果反映查询期间观测的数据，实时变更的主机清单可能导致重复或缺失。
- 调用路径：`POST /api/v3/open/hosts/app/{bk_biz_id}/list_hosts`

#### `list_biz_hosts`

```text
bk-cli cmdb list_biz_hosts --bk_biz_id <id> [--host_ips 10.0.0.1,27:10.0.0.2]
```

- 固定字段：`bk_host_id,bk_host_innerip,bk_cloud_id,bk_host_name`
- `--host_ips` 用于按 IP 过滤主机
- 调用路径：`POST /api/v3/open/hosts/app/{bk_biz_id}/list_hosts`

#### `list_hosts_without_biz`

```text
bk-cli cmdb list_hosts_without_biz [--host_ips 10.0.0.1,27:10.0.0.2]
```

- 查询所有业务范围内的主机
- 固定字段：`bk_host_id,bk_host_innerip,bk_cloud_id,bk_host_name,operator,bk_bak_operator`
- 调用路径：`POST /api/v3/open/hosts/list_hosts_without_app`

#### `find_host_biz_relations`

```bash
bk-cli cmdb find_host_biz_relations --bk_host_ids 1,2,3
```

- 查询主机与业务 / 集群 / 模块关系
- 调用路径：`POST /api/v3/open/hosts/modules/read`
- 如果上游 `data` 不是 list，CLI 会规范化输出为空数组 `[]`

#### `list_biz_hosts_topo`

```text
bk-cli cmdb list_biz_hosts_topo --bk_biz_id <id> [--host_ips 10.0.0.1]
```

- 查询业务主机及拓扑信息
- 固定字段：`bk_host_id,bk_host_innerip,bk_cloud_id`
- 调用路径：`POST /api/v3/open/hosts/app/{bk_biz_id}/list_hosts_topo`

#### `list_resource_pool_hosts`

```text
bk-cli cmdb list_resource_pool_hosts [flags]
```

- 可选：`--host_ips`、`--fields`、`--start`、`--limit`
- 固定分页排序：`page.sort = bk_host_id`
- 调用路径：`POST /api/v3/open/hosts/list_resource_pool_hosts`

## 什么时候退回 `bk-cli api`

下面这些情况更适合直接用原始 API：

- 目标接口还没有对应 `cmdb` 子命令
- 需要完全自定义 query/body，而不想受现成 flags 语义约束
- 需要先验证完整 method/path/body/header，再逐步收敛成高层命令

示例：

```bash
bk-cli api bk-cmdb POST /api/v3/open/hosts/modules \
  --body '{"bk_biz_id":2,"bk_host_id":[1,2],"bk_module_id":[20],"is_increment":false}' \
  --dry-run
```

## 常见错误

| 错误表现 | 常见原因 | 建议 |
|---------|---------|------|
| `one of bk_biz_id or bk_biz_ids is required when --body is not provided` | `search_business` 未传 `--body`，同时也没传 `--bk_biz_id` / `--bk_biz_ids` | 补一个业务过滤条件，或改为显式传 `--body` |
| `host_ips contains an invalid host entry` | `--host_ips` 里有非法 token | 改成 `10.0.0.1,27:10.0.0.2` 这种格式 |
| `bk_host_ids must be a comma-separated list of integers` | `--bk_host_ids` 含空值、非数字或负数 | 改成 `1,2,3` 这种格式 |
| `supplier_account cannot be empty` | `--supplier_account` 为空字符串 | 使用 `0` 或明确的 supplier account |
| 鉴权失败 / forbidden | 凭据不满足 open API 认证要求，或应用缺少权限 | 先看 shared skill 的认证规则，再核对当前 context 的凭据和权限 |
