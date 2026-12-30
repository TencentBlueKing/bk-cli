# 查网关、读 Schema 和定位请求

## 基本用法

### list_gateways

列出所有 API Gateway，可按条件筛选。

```text
bk-cli apigateway list_gateways [--name <name>] [--fuzzy] [--keyword <keyword>]
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--name` | string | 否 | 网关名称过滤 |
| `--fuzzy` | bool | 否 | 启用网关名称模糊匹配 |
| `--keyword` | string | 否 | 描述字段中的搜索关键词 |

```bash
bk-cli apigateway list_gateways
bk-cli apigateway list_gateways --name bk-iam
bk-cli apigateway list_gateways --name iam --fuzzy
bk-cli apigateway list_gateways --keyword "identity"
```

### list_gateway_apis

列出某个网关下的 API（资源）。

```text
bk-cli apigateway list_gateway_apis --gateway_name <name> [--keyword <keyword>] \
  [--fields <field1,field2,...>] [--has_openapi_schema=<true|false>]
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--gateway_name` | string | **是** | 网关名称，必须匹配 `^[a-z][a-z0-9-]{2,29}$` |
| `--keyword` | string | 否 | 模糊匹配资源名称、描述或标签名称 |
| `--fields` | string | 否 | 逗号分隔的返回字段，例如 `id,name,method`。省略时服务端默认返回 `id` 和 `name` |
| `--has_openapi_schema` | bool | 否 | `true` 筛选已声明请求参数的资源（含明确声明无请求参数），`false` 筛选未声明的资源。省略时不按此条件过滤 |

```bash
bk-cli apigateway list_gateway_apis --gateway_name bk-iam
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --keyword "create"
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --fields id,name,method --has_openapi_schema=false
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --header 'X-Request-Id:req-001'
```

### retrieve_gateway_api_details

获取某个资源的完整 API Schema，包括 OpenAPI 规范、请求/响应格式和认证要求。

```text
bk-cli apigateway retrieve_gateway_api_details --gateway_name <name> --api_name <name>
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--gateway_name` | string | **是** | 网关名称，必须匹配 `^[a-z][a-z0-9-]{2,29}$` |
| `--api_name` | string | **是** | API 资源名 |

```bash
bk-cli apigateway retrieve_gateway_api_details --gateway_name bk-iam --api_name create_system
```

### query_log_by_request_id

根据 request_id 查询 API Gateway 日志。

```text
bk-cli apigateway query_log_by_request_id --request_id <id>
```

| Flag | 类型 | 必填 | 说明 |
|------|------|------|------|
| `--request_id` | string | **是** | 要查询的请求 ID |

```bash
bk-cli apigateway query_log_by_request_id --request_id=9f6563e4-cc2d-402d-b8d0-11ad26d7f6a9
```

### 环境与请求输入

```bash
# 使用 testing stage，而不是 prod
bk-cli apigateway list_gateways --stage testing

# 使用不同的 context（BlueKing 部署）
bk-cli apigateway list_gateways --context clouds

# 查看实际请求/响应细节
bk-cli apigateway list_gateways --verbose

# 传入请求级 header
bk-cli apigateway list_gateway_apis --gateway_name bk-iam \
  --header 'X-Request-Id:req-001'
```

说明：
- `list_gateway_apis`、`retrieve_gateway_api_details` 和 `apply_gateway_permission` 的 `--gateway_name` 会在本地校验 `^[a-z][a-z0-9-]{2,29}$`，不合法时直接返回 `invalid_gateway_name`；`list_current_app_permissions` 的同名参数是精确匹配的查询过滤条件。

### 原始 API 调用

如果某个 apigateway 接口还没有映射成子命令，直接使用 `bk-cli api`。完整说明见 `bk-cli-api` skill。

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/ --query '{"name":"bk-iam"}'
bk-cli api bk-apigateway GET /api/v2/open/gateways/ --dry-run
```

一个常见串联方式是：

```bash
# 1. 发现公开网关
bk-cli apigateway list_gateways --name iam --fuzzy

# 2. 浏览该网关下的公开接口
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --keyword "system"

# 3. 查看目标接口详情 / Schema
bk-cli apigateway retrieve_gateway_api_details --gateway_name bk-iam --api_name create_system

# 4. 根据详情改用 bk-cli api 预览请求
bk-cli api bk-iam POST /api/v2/systems/ --body '{"id":"demo","name":"Demo"}' --dry-run
```

上面第 4 步里的 `POST`、路径和 body 只是“根据第 3 步详情去落命令”的示例形态。真正执行时，应以 `retrieve_gateway_api_details` 返回的协议信息为准，不要跳过确认直接套用。

### 脚本提取结果

可直接使用内置 `--jq` 提取完整 envelope 中的字段，无需安装外部 jq：

```bash
bk-cli apigateway list_gateways --jq '.data'
bk-cli apigateway list_gateways --jq '{ok, status, data}'
```

JSON Lines 输出、失败保留原结果及重试规则见[共享 skill 的内置 `--jq` 说明](../../bk-cli-shared/SKILL.md#内置---jq-结果投影)。投影失败不表示请求未执行，尤其不能据此自动重发权限申请。

如需用外部 jq 输出无引号字符串，可加 `-r`。以下示例假设接口列表位于 `.data.items`，先核对实际响应结构。

```bash
# 提取 data
bk-cli apigateway list_gateways | jq '.data'

# 统计某个网关的 API 数量
bk-cli apigateway list_gateway_apis --gateway_name bk-iam | jq '.data.items | length'

# 列出 API 名称
bk-cli apigateway list_gateway_apis --gateway_name bk-iam | jq -r '.data.items[].name'
```

## Shortcuts 用法

### +find-api

按 API 名称、描述或标签搜索公开 API。搜索完整且只有一个候选时，读取其已发布详情。

```bash
bk-cli apigateway +find-api --gateway bk-iam --keyword system --emit-call
bk-cli apigateway +find-api --keyword system --dry-run
bk-cli apigateway +find-api --gateway bk-iam --keyword system --stage_name testing --jq '.data'
```

- `--keyword` 必填。未指定 `--gateway` 时按网关名称排序，最多查 20 个可见网关。一次返回最多 100 个候选。
- `data.complete` 为 `false` 表示达到搜索上限。用 `--gateway` 或更具体的关键词缩小范围。
- `data.candidates` 给出候选网关及 API 名称。多个候选时，确认目标后用 `retrieve_gateway_api_details` 显式查询。
- `--stage` 指定发现接口所在的 bk-apigateway 环境，`--stage_name` 指定目标 API 的已发布环境。两者默认 `prod`。
- 当前公开资源与发布快照可能不同。当 `data.detail_unavailable=not_found_in_stage` 时，保留候选，请核对 `--stage_name` 和发布状态。
- `--emit-call` 在唯一候选有可用详情时生成 `data.call`。模板以 `--dry-run` 结尾，包含选定的 context 和目标环境。运行预览前请替换路径变量，按 `data.detail.schema` 和 `data.detail.auth_config` 检查查询参数、请求体及认证要求。
- `--header` 用于查找和详情请求。模板仅携带环境、方法、路径和路径变量占位。
- 对快捷命令本身使用 `--dry-run` 时，输出首跳请求和后续步骤计划。
