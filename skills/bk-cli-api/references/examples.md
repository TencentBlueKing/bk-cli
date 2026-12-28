# 原始 API 请求与响应示例

## 快速参考

```bash
# 简单 GET
bk-cli api bk-apigateway GET /api/v2/open/gateways/

# 带查询参数的 GET
bk-cli api bk-apigateway GET /api/v2/open/gateways/ \
  --query '{"name":"bk-iam","fuzzy":true}'

# 直接在路径中渲染值的 GET（推荐给 agent）
bk-cli api bk-apigateway GET /api/v2/open/gateways/bk-iam/resources/

# 通过 --path 做路径模板替换
bk-cli api bk-apigateway GET /api/v2/open/gateways/{gateway_name}/resources/ \
  --path '{"gateway_name":"bk-iam"}'

# 带请求体的 POST
bk-cli api bk-demo POST /api/v2/foo/ --body '{"name":"bar"}'

# 自定义请求头
bk-cli api bk-demo GET /api/v2/foo/ --header "X-Custom:value"

# 使用旧凭据时显式覆盖认证和租户请求头（仅示意）
bk-cli api bk-demo GET /api/v2/foo/ \
  --header 'X-Bkapi-Authorization:{"access_token":"custom-token"}' \
  --header 'X-Bk-Tenant-Id:tenant-b'

# 仅预览，不执行
bk-cli api bk-demo GET /api/v2/foo/ --dry-run

# 使用 testing stage
bk-cli api bk-demo GET /api/v2/foo/ --stage testing

# 单次请求覆盖超时
bk-cli api bk-demo GET /api/v2/foo/ --timeout 180s
```

## URL 构造

最终 URL 按四步构造：

1. 用 `gateway_name` 渲染 `bk_api_url_tmpl`，得到基础 URL
2. 追加 `/{stage}`，默认是 `prod`
3. 如有需要，用 `--path` 替换 `api_path` 中的占位符
4. 追加解析后的 `api_path`

```text
bk_api_url_tmpl = "https://bkapi.example.com/api/{gateway_name}/"
gateway_name    = bk-iam
stage           = prod
api_path        = /api/v2/systems/
→ https://bkapi.example.com/api/bk-iam/prod/api/v2/systems/
```

## 输出格式

### 成功（HTTP 2xx）

```json
{
  "ok": true,
  "status": 200,
  "headers": {"X-Request-Id": "req-123"},
  "data": {"name": "demo"}
}
```

### API 错误（HTTP 非 2xx）

```json
{
  "ok": false,
  "status": 400,
  "headers": {"X-Request-Id": "req-456"},
  "data": {"code": 1640001, "code_name": "INVALID_ARGS"}
}
```

### CLI 错误（stderr）

```json
{"ok": false, "error": {"code": "auth_required", "message": "...", "hint": "Run: bk-cli auth login"}}
```

### Dry Run

```json
{
  "ok": true,
  "dry_run": true,
  "request": {
    "method": "GET",
    "url": "https://bkapi.example.com/api/bk-demo/prod/api/v2/foo/",
    "headers": {
      "User-Agent": "bk-cli/dev",
      "X-Bkapi-Authorization": "{...redacted...}"
    }
  }
}
```

## 用外部 jq 解析输出

```bash
# 提取 data
bk-cli api bk-apigateway GET /api/v2/open/gateways/ | jq '.data'

# 检查是否成功
bk-cli api bk-apigateway GET /api/v2/open/gateways/ | jq '.ok'

# 获取 HTTP 状态码
bk-cli api bk-apigateway GET /api/v2/open/gateways/ | jq '.status'
```

脚本默认读 stdout 中的 JSON envelope；排障时如果还要看请求细节，再结合 stderr 中的 verbose 输出一起看。
