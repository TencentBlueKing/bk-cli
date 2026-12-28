# 初始化部署与登录

## 基础准备

```bash
# 初始化 context
bk-cli context init \
  --bk_api_url_tmpl='https://bkapi.your-domain.com/api/{gateway_name}/'
```

登录前确认目标 context。再次登录会替换该 context 的凭据。以下四种方式只选一种，真实凭据优先通过下文的环境变量注入。

```bash
# 登录：app + user
bk-cli auth login --bk_app_code='your_app' --bk_app_secret='your_secret' --bk_token='your_token'
bk-cli auth login --bk_app_code='your_app' --bk_app_secret='your_secret' --bk_ticket='your_ticket'

# 登录：access_token
bk-cli auth login --access_token='your_token'

# 登录：个人 token（独立使用，不需要应用凭据）
bk-cli auth login --personal_token='<personal-token>'
```

```bash
# 环境自检
bk-cli doctor
bk-cli doctor --offline
```

## 多 Context 管理

context 表示一个独立的 BlueKing 部署目标，不是 API Gateway stage；`prod`、`testing` 这类环境阶段应通过 `--stage` 控制。

```bash
# 创建不同部署的 context，并设置该 context 的默认 timeout / tenant
bk-cli context create clouds \
  --bk_api_url_tmpl='https://bkapi.clouds.example.com/api/{gateway_name}/' \
  --tenant_id="tenant-a" \
  --timeout 120s

bk-cli context create devops \
  --bk_api_url_tmpl='https://bkapi.devops.example.com/api/{gateway_name}/'

# 查看、切换、单次覆盖 context
bk-cli context list
bk-cli context use clouds
bk-cli api bk-iam GET /api/v2/systems/ --context devops
```

- 每个 context 都维护自己的一套凭据和默认项。
- `bk-cli auth login` 会把凭据写入当前 active context，或写入 `--context <name>` 指定的 context。
- 网关请求通常优先使用显式 `--context`，其次使用当前 active context，最后回退到本地已有 context。操作已配置的 MCP 服务时只使用指定或当前激活的 context，也可用 `--config` 指定独立文件。
- 显式指定不存在的 `--context` 会直接报错，不会静默回退。
- context 名称必须匹配 `^[a-z][a-z0-9-]*$`，例如 `default`、`clouds`、`prod-1`。
- tenant 是 context 的默认值；单次覆盖网关请求的租户时使用 `--header 'X-Bk-Tenant-Id:<value>'`。

## 认证与登录

个人 token 来自个人中心。`--personal_token` 与 `--bk_app_code`、`--bk_app_secret`、`--bk_token`、`--bk_ticket`、`--access_token` 互斥，其他凭据 flag 即使显式传空值也不能混用。token 不应带 `Bearer ` 前缀，不能是空值或包含空白、控制字符；非法输入不会替换已有凭据，也不会在错误中回显原值。同一 context 再次成功登录会替换原凭据，凭据仍加密保存。

使用个人 token 登录后，原始 `api` 和要求认证的系统命令使用 `Authorization: Bearer <personal-token>`，无需额外提供应用或用户凭据；明确无需认证的系统命令不会自动携带 token。部署是否支持个人 token、token 有效期和接口权限由服务端判定。

也可以由 secrets 管理工具或 CI 注入 `BK_CLI_BK_APP_CODE`、`BK_CLI_BK_APP_SECRET`、`BK_CLI_BK_TOKEN`、`BK_CLI_BK_TICKET`、`BK_CLI_ACCESS_TOKEN` 或 `BK_CLI_PERSONAL_TOKEN`，再执行 `bk-cli auth login`（可加 `--context <name>`）。CLI 直接读取环境值，避免把凭据展开到 flags 后暴露在进程命令行参数中。只注入完整的一种登录形态；显式凭据 flags 先选择模式并优先于同名环境值，环境只补齐该模式的缺失字段。`--personal_token` 与其他凭据 flags 互斥；单独显式选择个人模式会忽略旧环境凭据，显式选择旧模式会忽略 `BK_CLI_PERSONAL_TOKEN`。仅使用环境时，个人 token 不能与其他非空凭据变量共存。显式空值、冲突的环境模式，以及实际采用的环境值含首尾空白时，都会报 `invalid_credentials`。

仅使用环境登录时，access token 不能与应用凭据变量共存，`BK_CLI_BK_TOKEN` 与 `BK_CLI_BK_TICKET` 也不能同时非空。只显式传应用 code 或 secret 时，环境必须提供唯一的 token 或 ticket，不能改用 access token 或个人 token；缺少所选模式的必填字段会报 `invalid_credentials`。

下面是仅在登录命令作用域内注入独立 token 的占位示例；实际值应由 secrets 管理工具或 CI 提供：

```bash
BK_CLI_ACCESS_TOKEN='your_token' bk-cli auth login
# 或只注入个人 token，不带 Bearer 前缀
BK_CLI_PERSONAL_TOKEN='your_personal_token' bk-cli auth login
```

若变量已注入当前 shell，登录后应清理，避免后续命令及其子进程继承明文凭据；后续请求使用 context 中已加密保存的凭据：

```bash
unset BK_CLI_BK_APP_CODE BK_CLI_BK_APP_SECRET BK_CLI_BK_TOKEN BK_CLI_BK_TICKET BK_CLI_ACCESS_TOKEN BK_CLI_PERSONAL_TOKEN
```

环境输入仍可能被有权限的进程、shell 调试输出或 CI 日志读取。登录凭据只支持 flags 和环境变量；`--body -` 用于 API 请求体，不能导入登录凭据。

排查认证问题时，优先记住下面几点：

- `bk-cli auth status` 适合做“当前 context 有没有凭据”的检查。
- `bk-cli auth status` 在“没有凭据”时仍返回 `ok: true`，要看 `data.has_credentials` 是否为 `true`。
- `bk-cli auth check` 更适合脚本和 CI；目标 context 没有凭据时，会返回 `ok: false`、`error.code: no_credentials`，并以 exit code 1 结束。
- 个人 token 登录后，`auth status/check` 显示 `credential_type: personal_token`，不显示 token；`doctor --offline` 会检查凭据格式并显示脱敏摘要。这些本地检查不验证远端有效期或权限。
- 如果你需要临时覆盖 CLI 自动生成的认证头，旧凭据模式使用 `--header 'X-Bkapi-Authorization:<json>'`，个人 token 模式使用 `--header 'Authorization:Bearer <personal-token>'`；dry-run / verbose 仍会做脱敏显示。
