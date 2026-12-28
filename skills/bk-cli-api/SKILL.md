---
name: bk-cli-api
description: 用 bk-cli api 直接调用蓝鲸 API 网关，复现或调试 URL、路径参数、query、body、header 和响应。适用于系统命令未覆盖的接口或明确要求的原始 HTTP 请求。
---

# bk-cli api — 原始 API 调用

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

接口未知时先用 `bk-cli-apigateway` 查公开资源与 Schema。已有系统命令且无需控制 HTTP 细节时优先用对应系统 Skill。

## 命令形态

```text
bk-cli api <gateway_name> <method> <api_path> [flags]
```

| 位置参数 | 说明 |
|----------|------|
| `gateway_name` | 网关名，例如 `bk-apigateway`、`bk-iam`；必须匹配 `^[a-z][a-z0-9-]{2,29}$` |
| `method` | HTTP 方法：GET、POST、PUT、PATCH、DELETE |
| `api_path` | API 路径，推荐直接写入值；也支持使用 `{placeholder}` 模板 |

## 构造请求

1. 按接口定义选择方法和路径。CLI 在 context 的网关 URL 后追加 `/{stage}` 和解析后的路径。优先直接写入路径值。
2. 模板用 `--path` 传 JSON 对象，键须与占位符一一对应。缺失、多余、JSON 非法或 `{gateway_name}` 的值不符合上表规则都会在本地失败。
3. 查询参数用 `--query` 传 JSON 对象。请求体用 `--body` 传 JSON、`@file` 或 `-`。单次超时用 `--timeout 180s`，其余通用参数见共享指引。
4. 首次调用或排障先预览，核对目标、请求头和请求体后再发送。

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/{gateway_name}/resources/ \
  --path '{"gateway_name":"bk-iam"}' --dry-run
```

脚本默认解析 stdout 的 `.ok`、`.status` 和 `.data`，预览时查看 `.request`。可用内置 `--jq '.data'` 提取结果。需要请求与响应细节时检查 `--verbose` 的 stderr。见[常用请求、URL 构造、四种输出示例和外部 jq](references/examples.md)。

## 常见错误

| 错误码 | 原因 | 修复方式 |
|--------|------|----------|
| `config_error` | 尚未配置 context | `bk-cli context init --bk_api_url_tmpl=...` |
| `auth_required` | 当前 context 没有凭据 | `bk-cli auth login` |
| `invalid_gateway_name` | `gateway_name` 输入不合法 | 使用匹配 `^[a-z][a-z0-9-]{2,29}$` 的网关名 |
| `path_error` | 占位符未解析，或 `--path` JSON 非法 | 检查 `api_path` 占位符和 `--path` 的值 |
| `request_error` | `--query`、`--body` 或 `--header` 输入非法 | 检查 JSON 或 header 格式 |
| `network_error` | 请求发送失败 | 检查网络连通性和 VPN |
