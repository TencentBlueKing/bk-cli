# bk-cli 用户指南

首次使用依次[安装](#安装)、[配置环境并登录](#五分钟快速开始)。已有环境可直接看[常见操作](#常见操作)或[排查问题](#遇到问题时先看哪里)。

<a id="2-安装"></a>

## 安装

有 npm 时，安装后检查版本。

```bash
npm i -g @blueking/bk-cli
bk-cli version
```

也可从 [GitHub Releases](https://github.com/TencentBlueKing/bk-cli/releases) 下载 GoReleaser 构建的对应平台版本。解压后，单个二进制文件即可运行。

<details>
<summary>从源码安装</summary>

先准备 Go 环境。[开发环境搭建](develop-environment-guide.md)

```bash
git clone https://github.com/TencentBlueKing/bk-cli.git
cd bk-cli
make install
```

</details>

<a id="4-五分钟快速开始"></a>

## 五分钟快速开始

### 第一步：初始化默认 context

一个 context 对应一套网关地址、登录凭据和默认请求设置。不同环境或账号可各用一个 context。首次使用时，把示例地址换成所在部署的网关 URL 模板，保留 `{gateway_name}` 和单引号。已有 context 时直接登录。

```bash
bk-cli context init \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'
```

需要默认租户或超时时，在初始化命令中加 `--tenant_id='tenant-a' --timeout 90s`。偶尔更换租户可覆盖本次请求的 `X-Bk-Tenant-Id`。

<details>
<summary>替换 Bash 示例中的值</summary>

Bash 示例使用单引号包裹 URL 模板、凭据和其他字面值，复制后替换引号内的示例值。
`{gateway_name}` 本身不是 Bash 变量，由 CLI 在请求时渲染；`$name`、`${name}` 和命令替换会在双引号内展开。
如果值包含单引号，需要先结束单引号、用反斜杠转义该字符，再重新开始单引号，例如 `'it'\''s'` 会传入 `it's`。

</details>

### 第二步：登录

选用该部署支持的凭据。凭据按 context 使用 AES-256-GCM 加密保存，同一 context 再次登录会替换旧凭据。

<details>
<summary>用登录参数指定应用凭据、用户令牌或个人 token</summary>

四种登录方式中，选当前部署支持的一组凭据。

- 应用 code 和 secret 可在蓝鲸开发者中心的应用设置中获取。[获取应用凭据](faq.md#auth-login-如何获取-bk_app_code-和-bk_app_secret)
- 用户令牌用该部署支持的 `bk_ticket` 或 `bk_token`。[获取用户令牌](faq.md#auth-login-如何获取-bk_ticketbk_token)

```bash
# 内部上云版网关
bk-cli auth login \
  --bk_app_code='your_app' \
  --bk_app_secret='your_secret' \
  --bk_ticket='your_bk_ticket'

# 使用 bk_token 的网关部署
bk-cli auth login \
  --bk_app_code='your_app' \
  --bk_app_secret='your_secret' \
  --bk_token='your_bk_token'
```

用 access token 可独立登录。[获取 access token](faq.md#auth-login-需要的-access_token-如何获得)

```bash
bk-cli auth login --access_token='your_access_token'
```

如果你的部署支持个人 token，可在个人中心生成 token、配置可调用的 API 或 MCP 权限，再单独登录。

```bash
bk-cli auth login --personal_token='<personal-token>'
# 或保存到指定 context
bk-cli auth login --context prod --personal_token='<personal-token>'
bk-cli api httpbin GET /anything
```

`--personal_token` 与其他登录凭据 flags 互斥，不能传入 `Bearer ` 前缀、空值、空白或控制字符。原始 `api` 和要求认证的系统 action 使用 Bearer 鉴权，不需要同时提供应用凭据；明确无需认证的 action 不自动携带 token。token 有效期、权限和部署支持情况由服务端判断，CLI 不管理 MCP 权限列表。

`auth status` 和 `auth check` 显示 `credential_type=personal_token` 和本地状态。`doctor --offline` 可在本地验证凭据格式并脱敏显示。

</details>

#### 通过环境变量登录

让密钥管理工具或 CI 为 `auth login` 注入一组环境变量，可减少凭据在进程参数中暴露的机会。在以下四种组合中选一种。

| 登录方式 | 环境变量 |
| --- | --- |
| 应用 + token | `BK_CLI_BK_APP_CODE`、`BK_CLI_BK_APP_SECRET`、`BK_CLI_BK_TOKEN` |
| 应用 + ticket | `BK_CLI_BK_APP_CODE`、`BK_CLI_BK_APP_SECRET`、`BK_CLI_BK_TICKET` |
| access token | `BK_CLI_ACCESS_TOKEN` |
| 个人 token | `BK_CLI_PERSONAL_TOKEN` |

注入变量后登录，并检查本地保存状态。

```bash
bk-cli auth login
bk-cli auth check
```

登录其他环境时指定已有 context，例如 `bk-cli auth login --context dev`。尽量只在登录步骤注入凭据，或按下方示例清理变量，避免后续进程和插件继承明文值。进程环境、shell 调试输出和 CI 日志仍可能暴露凭据。

<details>
<summary>清理变量与排查登录输入</summary>

```bash
unset BK_CLI_BK_APP_CODE BK_CLI_BK_APP_SECRET BK_CLI_BK_TOKEN \
  BK_CLI_BK_TICKET BK_CLI_ACCESS_TOKEN BK_CLI_PERSONAL_TOKEN
```

显式凭据 flags 先确定模式，并优先于同名环境字段。环境只补齐选中模式内未显式传入的字段。例如 `--bk_token` 选择应用 + token，即使环境中还有 ticket 或 access token，也不会切换身份。只传应用 code 或 secret 时，从环境选择唯一的 token 或 ticket，不能改用 access token。旧模式的多个非空凭据 flags 仍沿用原顺序：access token 优先，其次 ticket，再其次 token。`--personal_token` 与其他凭据 flags 互斥，即使其他 flag 显式传空值也会报错。单独传 `--personal_token` 会忽略所有环境凭据。显式选择旧模式时忽略 `BK_CLI_PERSONAL_TOKEN`，不能用它补齐旧模式。

显式空值（如 `--bk_token=''`）报 `invalid_credentials`，不会回退到环境。无凭据 flags 时，个人 token 与任一其他凭据环境值共存、access token 与任一应用模式字段共存、或 token 与 ticket 同时非空，都会报 `invalid_credentials`。只传应用 code / secret 时，环境 token 与 ticket 同时非空也会报错。缺少模式必填字段同样失败，需补齐或清理环境后重试。

实际采用的环境值若含首尾空格、制表符或换行，会返回 `invalid_credentials` 并提示变量名。CLI 不自动裁剪原值。请修正 secrets 管理工具或 CI 注入的值后重试。被显式 flags 覆盖或属于未选模式的环境值不参与此检查。仅注入应用 code + secret 而缺少用户票据时，可以补充 `BK_CLI_BK_TOKEN` 或 `BK_CLI_BK_TICKET`，然后再次执行 `bk-cli auth login`。

个人 token 的环境值同样不能含 `Bearer ` 前缀、内部空白或非法 token 字符。使用与 flag 输入相同的格式校验。

没有凭据参数、环境也没有值时，仍返回 `not_implemented`（退出码 1）：设备码登录尚未实现，不等待 stdin、不使用或覆盖已有凭据。成功后仍加密保存到选中的 context。失败不覆盖旧凭据。

单引号可防止 shell 展开，作为 flags 传入的值仍可能出现在进程参数中。登录凭据通过 flags 或环境变量提供。`--body -` 的 stdin 输入用于 API 请求体。

</details>

### 第三步：用原始 API 查询公开网关

下面的请求按名称模糊搜索 `bk-iam`。

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/ \
  --query '{"name":"bk-iam","fuzzy":true}'
```

### 第四步：用系统命令完成同一查询

已有系统命令时，可用 `bk-cli <system> [<subsystem>] <action>`。下面用命名参数指定与上一步相同的筛选条件。

```bash
bk-cli apigateway list_gateways --name bk-iam --fuzzy
```

<a id="5-常见操作"></a>

## 常见操作

### 管理多个环境

用小写字母开头的 context 名称，后续可包含小写字母、数字和连字符。

```bash
# 新建一个 context
bk-cli context create dev \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'

# create 不会自动切换当前环境，按需显式切换
bk-cli context use dev

# 查看所有 context
bk-cli context list

# 查看当前环境配置
bk-cli context status
```

如果只想让某一次命令临时使用别的环境，不需要切换全局 active context：

```bash
bk-cli api bk-iam GET /api/v2/systems/ --context dev
```

并发脚本或 Agent 可用进程变量固定部署，避免互相切换全局环境。先检查目标，再发起请求。

```bash
BK_CLI_CONTEXT=dev bk-cli context status
BK_CLI_CONTEXT=dev bk-cli api bk-iam GET /api/v2/systems/ --stage testing --dry-run
```

选择顺序为 `--context`、`BK_CLI_CONTEXT`、当前激活的 context。未激活且有多个 context 时必须明确选择。要取消进程设置请用 `unset BK_CLI_CONTEXT`，不要传空值。`context list` 的 `active` 仍表示持久化选择。

`--stage` 控制网关阶段。省略时默认使用 `prod`，显式空值会报错。脚本从变量取值时请使用 `--stage "$STAGE"`，避免漏掉值后吞掉下一个选项。

<details>
<summary>分别登录和调用两个环境</summary>

```bash
bk-cli context create prod \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'

bk-cli context create test \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'

bk-cli auth login --context prod --access_token='prod-token'
bk-cli auth login --context test --access_token='test-token'

bk-cli api bk-iam GET /api/v2/systems/ --context prod
bk-cli api bk-iam GET /api/v2/systems/ --context test
```

</details>

### 查看系统命令的请求参数

用 `bk-cli --help` 找到系统或工具，再用该命令的 `--help` 查看参数和示例。对于声明了请求体结构的命令，使用 `-h --body-schema` 查看完整结构。下面两个命令只读取帮助。

```bash
bk-cli apigateway list_gateway_apis --help
bk-cli paas create_cloud_native_app -h --body-schema
```

查阅[各系统的使用指引](../skills/)了解具体业务字段。准备执行写操作时，先核对 context、目标资源和请求内容。

### 先用 `apigateway` 查接口，再用 `api` 调用

当没有封装命令时，先找公开网关和接口，查看协议后再请求。以下示例在 `bk-iam` 中查找与系统相关的接口。按返回的定义核对方法、路径和参数。

```bash
# 先找网关
bk-cli apigateway list_gateways --keyword iam

# 再看这个网关下有哪些接口
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --keyword system

# 查看指定 API 的详细协议，按需替换 API 名称
bk-cli apigateway retrieve_gateway_api_details \
  --gateway_name bk-iam \
  --api_name create_system
```

上例查看创建接口的定义。若要查询系统列表，应另行确认列表接口的路径。例如目标环境提供以下 GET 接口时，可这样查询。

```bash
bk-cli api bk-iam GET /api/v2/systems/
```

### 查阅内置指引与按需安装 Skill

`bk-cli` 已内置与当前版本匹配的使用指引。查看命令用法无需安装额外的 Skill，也无需登录。

```bash
bk-cli skills list
bk-cli skills read bk-cli-shared
bk-cli skills read bk-cli-shared/references/api-debug.md --raw
```

`list/read` 默认输出 JSON，`read --raw` 输出 Markdown。用 `skills search` 和 `skills download` 从市场搜索、下载 Skill。为 Agent 安装独立 Skill 时，可选择 SkillHub、GitHub、本地目录或 zip。从 GitHub 安装需要本机提供 `git`。[Skill 使用指引](../skills/bk-cli-skills/SKILL.md)

### 调用远程 MCP 工具

可用 `bk-cli mcp search` 搜索公开目录，再用 `bk-cli mcp get --id <id>` 查看接入指引。这两个命令使用所选 context 的应用认证。已有服务地址时可以直接添加，后续操作使用本地配置名。

```bash
bk-cli mcp add demo https://mcp.example.com/demo/mcp/ --header 'Authorization: Bearer your-personal-token'
bk-cli mcp show demo
bk-cli mcp check demo
bk-cli mcp call demo search --help
```

将示例地址、凭据和工具名替换为服务实际支持的值。`show` 在本地显示地址和脱敏配置，`check` 和工具参数帮助会连接服务。服务按 context 保存，连接时只使用该服务配置的 headers。`auth login/logout` 不会更新这些凭据。切换环境后先用 `show` 核对地址。

按 [MCP 使用指引](../skills/bk-cli-mcp/SKILL.md)准备参数和调用工具。若结果包含 `execution_state: "unknown"` 或报 `mcp_output_error`，先核实业务结果，避免重复执行。

## 请求参数

以下以 `bk-cli api` 为例。系统命令和其他子命令支持的参数以各自的 `--help` 为准。

| 参数 | 用途 |
| --- | --- |
| `--context dev` | 本次使用 `dev` 的配置和凭据 |
| `--query` | 用 JSON 传查询参数 |
| `--path` | 用 JSON 替换路径占位符 |
| `--body` | 传内联 JSON、`@file` 或 `-`（stdin） |
| `--stage testing` | 指定网关 stage，默认 `prod` |
| `--timeout 180s` | 覆盖本次请求超时 |
| `--dry-run` | 预览受支持的命令。已配置的 MCP 服务仅 `mcp call` 可用完整 `--body` 离线预览 |
| `--verbose` | 将请求和响应详情写到 stderr |
| `--header` | 补充或覆盖本次网关请求头，已配置的 MCP 服务使用其保存的请求头 |
| `--insecure` | 跳过 HTTPS 证书校验，仅用于临时调试自签名证书或测试部署。离线预览不会触发 TLS 连接 |

<details>
<summary>请求参数示例</summary>

已知路径时直接写完整路径。复用路径模板时用 `--path`。

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/bk-iam/resources/

bk-cli api bk-apigateway GET /api/v2/open/gateways/{gateway_name}/resources/ \
  --path '{"gateway_name":"bk-iam"}'
```

```bash
bk-cli auth status --context dev
# 预览 JSON 请求体，不发送请求
bk-cli api bk-demo POST /api/v2/resources/ --body '{"name":"test"}' --dry-run
bk-cli update --dry-run
bk-cli api bk-demo GET /api/v2/foo/ --stage testing --timeout 180s
bk-cli api bk-demo GET /api/v2/foo/ --verbose
bk-cli api bk-demo GET /api/v2/foo/ --insecure
```

```bash
bk-cli api bk-demo GET /api/v2/foo/ \
  --header 'X-Request-Id:req-001'
```

也可以单次覆盖认证或租户 header：

```bash
bk-cli api bk-demo GET /api/v2/foo/ \
  --header 'X-Bkapi-Authorization:{"access_token":"custom-token"}' \
  --header 'X-Bk-Tenant-Id:tenant-b'
```

单次覆盖 Bearer 值时用 `--header 'Authorization:Bearer <personal-token>'`。头名忽略大小写。个人模式不能同时显式提供 `X-Bkapi-Authorization`。预览和 verbose 日志会脱敏认证头。分享输出前请检查响应正文是否包含服务端回显的敏感信息。

</details>

## 脚本与输出

CLI 默认输出 JSON，包含 `ok` 等字段和机器可读错误。内置 `--jq` 可筛选完整响应，适用于原始 API、MCP 子命令、`skills search/download/install` 和系统动作。每个结果输出一行 JSON。另见[输出和退出行为](../skills/bk-cli-shared/references/jq.md)。

```bash
bk-cli apigateway list_gateways --jq '.data.items[] | .name'
bk-cli api bk-demo GET /api/v2/foo/ --dry-run --jq '.request.url'
```

<details>
<summary>脚本示例、数字精度和筛选限制</summary>

API 响应和 dry-run 保留 JSON 数字的原始字面量。例如 `9007199254740993` 保持原值与数值类型。下游工具仍受其自身精度限制。

```bash
# 在脚本中先检查凭据
bk-cli auth check >/dev/null || exit 1

# 用外部 jq 处理结果
bk-cli api bk-apigateway GET /api/v2/open/gateways/ | jq .
```

```bash
# 在 CMDB 完成所有分页后汇总主机 ID
bk-cli cmdb list_biz_hosts_all --bk_biz_id 2 --jq '.data.info | map(.bk_host_id)'

# stdin 仍用于请求体，jq 不额外读取 stdin
bk-cli api bk-demo POST /api/v2/foo/ --body - --dry-run --jq '.request.body' < body.json
```

对象和数组紧凑编码，字符串保留引号并转义换行，多结果以 JSON Lines 输出。`empty` 不输出，`null` 和 `false` 是普通值。上游响应正文通常在 `.data`。`context`、`auth`、`doctor`、`version`、`update` 和 `skills list/read` 会拒绝 `--jq`。

空表达式、语法错误和未知函数在请求前退出 1。运行错误或预算耗尽退出 2，stdout 保留完整原结果，stderr 报 `jq_execution_error` 或 `jq_limit_exceeded`。请求已完成时，先检查原结果中的任务或资源 ID，避免重跑写命令。筛选不会覆盖失败响应或改变原请求的退出语义。stdout 写入失败时，停止输出并非零退出。

内置解释器为 gojq v0.12.19，无需外部 jq。正常 `halt` 结束展示，`halt_error` 作为展示错误处理。固定预算为 2 秒、10,000 个结果、16 MiB 编码输出（含换行）。不开放系统环境变量、文件模块或额外 stdin；不提供 `-r` / `-e`，部分正则特性与外部 jq 有差异。整数 ID 与整数运算保持精度，小数及指数按 gojq 浮点语义处理，不保证任意精度小数。投影只减少展示量，不减少上游请求或下载量；进程内计算不提供严格内存隔离。

</details>

### 开启 shell 自动补全

如果你经常使用 `bk-cli`，可以生成自动补全脚本：

```bash
bk-cli completion bash --help
bk-cli completion zsh --help
bk-cli completion fish --help
```

<a id="9-遇到问题时先看哪里"></a>

## 遇到问题时先看哪里

先用 `--help` 核对参数。支持预览的命令可用 `--dry-run` 检查请求，需要日志时加 `--verbose`。

<details>
<summary>检查 context、凭据和网关连通性</summary>

```bash
# 查看当前环境认证状态
bk-cli auth status

# 脚本里检查是否已登录
bk-cli auth check

# 排查 context、凭据、URL 渲染和网关连通性
bk-cli doctor
bk-cli doctor --offline
```

需要删除当前环境的凭据时，单独运行 `bk-cli auth logout`。

`auth check` 只检查本地凭据，适合脚本。`doctor` 可检查 context、脱敏凭据、URL 渲染和网关连通性。连已配置的 MCP 服务时，用 `bk-cli mcp show <name>` 核对地址与脱敏配置。

</details>

### 403 不一定都是同一种权限问题

- 网关返回 `App has no permission` 或 `1640301` 时，检查 API 授权。[应用如何申请调用对应网关的权限？](faq.md#应用如何申请调用对应网关的权限)
- 上游业务系统返回 `bk_error_code 9900403` 等权限错误时，按对应系统流程检查业务权限。

### 申请网关或接口权限

确认缺少网关授权后，按[查询与申请示例](../skills/bk-cli-apigateway/references/permissions.md)核对范围并准备请求体。

`apigateway apply_gateway_permission` 只接受含应用 code 和 secret 的应用凭据。只有 access token 或个人 token 时，应停止申请并联系应用开发者，不能改用原始 API 或覆盖请求头绕过限制。

申请会创建单据并触发通知和审批。先用 `--dry-run` 预览。**Agent 每次提交前必须向用户确认网关、申请应用、资源范围、有效期和原因**，得到明确同意后才可加 `--confirmed` 提交。内容变更后需重新预览和确认。提交失败先核实状态，禁止自动重试。提交成功后展示申请单号和实际返回的审批信息，等待审批结果。

## 相关文档

- [项目首页](../README.md) · [常见问题](faq.md) · [监控 Profile 配置](monitor.md)
- [扩展开发指南](develop-extension-guide.md)
