---
name: bk-cli-apigateway
description: 用 bk-cli apigateway 按业务目标或关键词发现公开网关与 API，查 OpenAPI Schema、请求日志、当前应用授权，排查权限错误或经确认申请网关和批量 API 权限。
---

# bk-cli apigateway — 发现与授权

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

## 从业务目标找到调用方式

1. 用 `+find-api` 按 API 名称、描述或标签查找。知道网关时加 `--gateway` 缩小范围。
2. 检查 `data.complete` 和 `data.candidates`。结果不完整时指定网关或缩小关键词。多个候选时列出网关名和 API 名，请用户确认后用 `retrieve_gateway_api_details` 查详情。
3. 从详情核对认证、方法、路径、请求和响应 Schema。优先用已有系统命令。需要原始调用时，可以参考 `--emit-call` 生成的预览模板，按接口契约填入参数并检查 `--dry-run` 结果。

```bash
bk-cli apigateway +find-api --gateway bk-iam --keyword system --emit-call
```

见 [查找 API 和生成调用模板](references/discovery.md#find-api)。

需要逐步定位时，可以分别使用下列命令。

```bash
# 先找可能相关的公开网关
bk-cli apigateway list_gateways --keyword "iam"
bk-cli apigateway list_gateways --name iam --fuzzy

# 再看某个网关下的公开接口
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --keyword "system"

# 确认接口后查看详情
bk-cli apigateway retrieve_gateway_api_details --gateway_name bk-iam --api_name create_system
```

按需查看[命令参数、环境切换、原始调用和 jq 示例](references/discovery.md)。已有请求 ID 时用 `query_log_by_request_id --request_id <id>` 查日志。

## 按 `auth_config` 排障

例如下面的接口需要应用身份和资源授权。

```json
{
  "auth_config": {
    "user_verified_required": false,
    "app_verified_required": true,
    "resource_perm_required": true
  }
}
```

- `app_verified_required` 对应 `bk_app_code` 和 `bk_app_secret`，`user_verified_required` 对应 `bk_token` 或 `bk_ticket`。两者均为 true 时需同时具备两种身份，也可用满足要求的 `access_token`。
- `resource_perm_required` 为 true 时，遇到 forbidden 或 permission denied 要同时检查身份与 API 授权。个人 token 另查部署的 Bearer 支持、有效期和接口权限，不能叠加旧凭据或 `X-Bkapi-Authorization`。
- 向用户说明接口要求和最可能缺失的条件。无法确定时按可能性列出原因。业务系统自身的权限不足按该系统流程处理，禁止自动申请网关权限。

## 核对与申请权限

### list_current_app_permissions

先读[分页查询、有效期和申请请求体](references/permissions.md)。这是只读查询，无需确认。用 `--context` 选应用，由服务端识别身份，不传 `target_app_code`。分别查 `--grant_dimension gateway` 和 `resource`，按 `data.data.count` 读完所有页。`expires` 为 null 表示永久，其他值按时区检查。有效网关授权可覆盖资源，避免重复申请。

### apply_gateway_permission

1. **仅限应用凭据**。使用 `app_user` context，`bk_app_code` 和 `bk_app_secret` 均须非空，`target_app_code` 须与认证应用一致。只有 access token 或个人 token 时停止申请，请用户联系应用开发者。禁止用原始 API、覆盖认证头或重试绕过限制。
2. 确认缺权后，按[申请示例](references/permissions.md#apply_gateway_permission)汇总同一网关的 `resource_names` 并先 `--dry-run`。整网关范围需用户明确同意。
3. **每次提交前必须询问用户**，说明网关、应用、资源范围、有效期、原因以及通知和审批成本。仅在明确同意这一次申请后使用 `--confirmed`。未同意则停止，内容变化须重新预览和确认。
4. 返回 `data.data.record_id` 原值，列出实际返回的工单、链接和审批人。创建申请单后仍须等待审批并复查权限。**禁止自动重发，包括投影失败时。**
