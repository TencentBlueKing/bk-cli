# bk-cli 用户指南

> 这是一份写给 `bk-cli` 使用者的指南。

## 1. bk-cli 是做什么的

`bk-cli` 是一个和 BlueKing 平台 API 交互的命令行工具。

你可以把它理解成三种用法：

1. 直接调用任意网关接口：`bk-cli api ...`
2. 使用已经封装好的高层命令：`bk-cli apigateway ...`、`bk-cli cmdb ...`、`bk-cli job ...`
3. 发现并调用远程 MCP 工具。用 `bk-cli mcp search` 浏览公开目录，配置好服务后用 `bk-cli mcp call <name> <tool>` 调用工具。

首次使用时，先了解以下命令：

- `context` 选择要连接的环境或账号
- `auth` 管理当前 context 的登录凭据
- `doctor` 用来排查当前 context、凭据、URL 渲染和网关连通性
- `api` 是最通用的兜底方式
- system 子命令更省心，适合常见操作

## 2. 安装

### 推荐：从 npm 安装

从 [npm](https://www.npmjs.com/package/@blueking/bk-cli) 安装：

```bash
npm i -g @blueking/bk-cli
```

### 其他方式

- 从 [GitHub Releases](https://github.com/TencentBlueKing/bk-cli/releases) 下载适用于你平台的二进制包（由 GoReleaser 发布）
- 从源码构建安装 (需要 golang 环境)

```bash
git clone https://github.com/TencentBlueKing/bk-cli.git
cd bk-cli
make install
```

安装完成后，先确认命令可用：

```bash
bk-cli version
bk-cli doctor --offline
bk-cli --help
```

### 查阅内置指引与按需安装 Skill

`bk-cli` 已内置与当前版本匹配的使用指引。查看命令用法无需安装额外的 Skill，也无需登录。

```bash
bk-cli skills list
bk-cli skills read bk-cli-shared
bk-cli skills read bk-cli-shared/references/api-debug.md --raw
```

`list` 和 `read` 默认输出 JSON，`read --raw` 可直接读取 Markdown。需要把某个 Skill 安装到 Agent 的工作目录时，再按任务选择来源和目标。参见 [Skill 搜索、下载和安装指引](../skills/bk-cli-skills/SKILL.md)。

## 3. 上手前先理解三个概念

### context：连接哪个环境

一个 context 代表一个 BlueKing 部署环境，比如 `default`、`dev`、`clouds`。

它通常保存这些信息：

- 网关 URL 模板
- 默认租户（可选）
- 默认超时

也可以作为账号隔离，例如一个账号 (应用身份/用户身份) 一个 context.

### auth：用什么凭据访问

认证信息是按 context 存的。也就是说：

- 你切到不同 context，可以使用不同凭据
- 先有 context，再做 `auth login`

### 调用网关 API 的两种方式

- 已有封装时使用 `bk-cli <system> [<subsystem>] <action>`。
- 已知网关、方法和路径时可直接使用 `bk-cli api`。

用 `bk-cli --help` 查看当前版本的命令，逐层加 `--help` 查看支持的操作和参数。

```bash
bk-cli apigateway --help
bk-cli apigateway list_gateways --help
```

## 4. 五分钟快速开始

### 第一步：初始化默认 context

Bash 示例使用单引号包裹 URL 模板、凭据和其他字面值，复制后替换引号内的示例值。
`{gateway_name}` 本身不是 Bash 变量，由 CLI 在请求时渲染；`$name`、`${name}` 和命令替换会在双引号内展开。
如果值包含单引号，需要先结束单引号、用反斜杠转义该字符，再重新开始单引号，例如 `'it'\''s'` 会传入 `it's`。

```bash
# 注意，直接复制执行，不需要替换 `gateway_name`，这是个模板用于实际访问某个网关时渲染

bk-cli context init \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'
```

如果你希望这个环境默认带租户或自定义超时：

```bash
# 注意，不需要替换 `gateway_name`，这是个模板用于实际访问某个网关时渲染

bk-cli context init \
  --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}' \
  --tenant_id='tenant-a' \
  --timeout 90s
```

### 第二步：登录

最常见的是“应用 + 用户令牌”方式：

- bk_app_code/bk_app_secret: 在 蓝鲸开发者中心 应用设置 - 基本信息
- bk_ticket(内部上云)/bk_token(其他环境): 使用 Chrome 浏览器，登录任意一个蓝鲸站点，F12-Application-Cookies，搜索 `bk_ticket` / `bk_token`  [auth login 如何获取 bk_ticket/bk_token?](faq.md#auth-login-如何获取-bk_ticketbk_token)

```bash
# 凭据使用单引号包裹，避免 $、命令替换、双引号和反斜杠被 shell 解释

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

如果你拿到的是 access token，也可以直接登录：

- access_token: [auth login 需要的 access_token 如何获得？](faq.md#auth-login-需要的-access_token-如何获得)

```bash
bk-cli auth login --access_token='your_access_token'
```

如果你的部署支持个人 token，可在个人中心生成 token、配置可调用的 API/MCP 权限，再单独登录：

```bash
bk-cli auth login --personal_token='<personal-token>'
# 或保存到指定 context
bk-cli auth login --context prod --personal_token='<personal-token>'
bk-cli api httpbin GET /anything
```

`--personal_token` 与其他登录凭据 flags 互斥，不能传入 `Bearer ` 前缀、空值、空白或控制字符。同一 context 再次登录会替换原凭据，凭据仍加密保存。原始 `api` 和要求认证的系统 action 使用 Bearer 鉴权，不需要同时提供应用凭据；明确无需认证的 action 不自动携带 token。token 有效期、权限和部署支持情况由服务端判断，CLI 不管理 MCP 权限列表。

`auth status/check` 显示 `credential_type=personal_token`，不显示 token；登录和 `check` 只检查本地保存状态，不验证远端权限。`logout` 删除该 context 的凭据。`--dry-run` 与 `--verbose` 的认证头均脱敏；远端响应正文仍按原样返回，服务端若回显敏感信息需自行处理。

单次覆盖 Bearer 认证值可用 `--header 'Authorization:Bearer <personal-token>'`，头名忽略大小写；个人模式不能同时显式提供 `X-Bkapi-Authorization`。租户来自 context 或显式 `X-Bk-Tenant-Id`。

#### 通过环境变量登录

为了避免票据出现在 `ps` 等进程命令行信息中，可以让 secrets 管理工具或 CI 注入环境变量，由 CLI 直接读取，不要再将变量展开到凭据 flags。

| 凭据字段 | 环境变量 |
| --- | --- |
| `bk_app_code` | `BK_CLI_BK_APP_CODE` |
| `bk_app_secret` | `BK_CLI_BK_APP_SECRET` |
| `bk_token` | `BK_CLI_BK_TOKEN` |
| `bk_ticket` | `BK_CLI_BK_TICKET` |
| `access_token` | `BK_CLI_ACCESS_TOKEN` |
| `personal_token` | `BK_CLI_PERSONAL_TOKEN` |

只注入完整的一种模式：应用 code + secret + token、应用 code + secret + ticket，独立 access token，或独立个人 token。注入后执行：

```bash
bk-cli auth login
bk-cli auth login --context dev
```

登录完成后，应在注入变量的 shell 或 CI 步骤中执行 `unset BK_CLI_BK_APP_CODE BK_CLI_BK_APP_SECRET BK_CLI_BK_TOKEN BK_CLI_BK_TICKET BK_CLI_ACCESS_TOKEN BK_CLI_PERSONAL_TOKEN`，或只在 `auth login` 这一步的作用域内注入这些变量，避免后续命令及其子进程（包括第三方插件）继承明文凭据。后续 API 请求可使用已加密保存到 context 的凭据。

显式凭据 flags 先确定模式，并优先于同名环境字段。环境只补齐选中模式内未显式传入的字段。例如 `--bk_token` 选择应用 + token，即使环境中还有 ticket 或 access token，也不会切换身份；只传应用 code 或 secret 时，从环境选择唯一的 token 或 ticket，不能改用 access token。旧模式的多个非空凭据 flags 仍沿用原顺序：access token 优先，其次 ticket，再其次 token。`--personal_token` 与其他凭据 flags 互斥，即使其他 flag 显式传空值也会报错；单独传 `--personal_token` 会忽略所有环境凭据。显式选择旧模式时忽略 `BK_CLI_PERSONAL_TOKEN`，不能用它补齐旧模式。

显式空值（如 `--bk_token=''`）报 `invalid_credentials`，不会回退到环境。无凭据 flags 时，个人 token 与任一其他凭据环境值共存、access token 与任一应用模式字段共存、或 token 与 ticket 同时非空，都会报 `invalid_credentials`；只传应用 code / secret 时，环境 token 与 ticket 同时非空也会报错。缺少模式必填字段同样失败，需补齐或清理环境后重试。

实际采用的环境值若含首尾空格、制表符或换行，会返回 `invalid_credentials` 并提示变量名；CLI 不自动裁剪原值。请修正 secrets 管理工具或 CI 注入的值后重试。被显式 flags 覆盖或属于未选模式的环境值不参与此检查。仅注入应用 code + secret 而缺少用户票据时，可以补充 `BK_CLI_BK_TOKEN` 或 `BK_CLI_BK_TICKET`，然后再次执行 `bk-cli auth login`。

个人 token 的环境值同样不能含 `Bearer ` 前缀、内部空白或非法 token 字符；使用与 flag 输入相同的格式校验。

没有凭据参数、环境也没有值时，仍返回 `not_implemented`（退出码 1）：设备码登录尚未实现，不等待 stdin、不使用或覆盖已有凭据。成功后仍加密保存到选中的 context；失败不覆盖旧凭据。

环境输入避免的是 argv 暴露；有权限的进程仍可能读取环境，shell 调试输出和 CI 日志也可能暴露值。单引号只防止 shell 展开，不隐藏已经传入 flags 的票据。本次登录仅支持 flags 和环境变量；`--body -` 的 stdin 输入用于 API 请求体，不能导入登录凭据。

登录后可以检查状态：

```bash
bk-cli auth status
bk-cli auth check
bk-cli doctor
```

`auth status` 用来看当前 context 是否已有凭据，`auth check` 更适合脚本里做 fail-fast。
`doctor` 适合排查当前机器上的 context 列表、选中的 context、凭据类型、脱敏票据、URL 模板渲染结果和网关连通性。
个人 token 登录后，`doctor` 会显示 `personal_token` 类型和脱敏值；凭据格式无效时，本地凭据检查失败。使用 `doctor --offline` 可跳过连通性探测；本地检查通过不代表 token 的远端有效期或权限已验证。

### 第三步：用原始 API 查询公开网关

下面的请求按名称模糊搜索 `bk-iam`。

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/ \
  --query '{"name":"bk-iam","fuzzy":true}'
```

### 第四步：用系统命令完成同一查询

系统命令封装了上一步的接口路径和查询参数，可以直接用命名参数指定相同的筛选条件。

```bash
bk-cli apigateway list_gateways --name bk-iam --fuzzy
```

## 5. 常见操作

### 管理多个环境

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

### 管理认证信息

```bash
# 查看当前环境认证状态
bk-cli auth status

# 脚本里检查是否已登录
bk-cli auth check

# 排查 context、凭据、URL 渲染和网关连通性
bk-cli doctor
bk-cli doctor --offline

# 删除当前环境凭据
bk-cli auth logout
```

### 使用 `api` 命令

`api` 适合这些场景：

- 你已经知道接口路径和方法
- 暂时还没有对应的 system 子命令
- 你想快速验证一个接口

最常见的几个参数：

- `--query`：传查询参数，值是 JSON
- `--path`：替换路径模板里的占位符，值是 JSON
- `--body`：传 JSON 请求体，或用 `--body @file` 从本地文件读取 JSON 请求体，也可以用 `--body -` 从 stdin 读取
- `--stage`：指定网关 stage，默认是 `prod`
- `--timeout`：覆盖本次请求超时

例如：

```bash
# 路径占位符替换
bk-cli api bk-apigateway GET /api/v2/open/gateways/{gateway_name}/resources/ \
  --path '{"gateway_name":"bk-iam"}'

# 预览 JSON 请求体，不发送请求
bk-cli api bk-demo POST /api/v2/resources/ --body '{"name":"test"}' --dry-run

# 指定 stage
bk-cli api bk-demo GET /api/v2/foo/ --stage testing

# 覆盖本次超时
bk-cli api bk-demo GET /api/v2/foo/ --timeout 180s
```

### 先用 `apigateway` 查接口，再用 `api` 调用

这是一个很常见的流程，特别适合下面两种情况：

- `bk-cli` 里还没有你要的 system 子命令
- 你只知道业务大概在哪个平台，但还不确定具体网关名、接口名或协议细节

推荐流程是：

1. 先用 `bk-cli apigateway list_gateways` 查有哪些公开网关
2. 再用 `bk-cli apigateway list_gateway_apis` 查某个网关下有哪些接口
3. 需要时，用 `bk-cli apigateway retrieve_gateway_api_details` 看接口协议和细节
4. 最后回到 `bk-cli api` 发起实际调用

示例：

```bash
# 先找网关
bk-cli apigateway list_gateways --keyword iam

# 再看这个网关下有哪些接口
bk-cli apigateway list_gateway_apis --gateway_name bk-iam --keyword system

# 查看某个接口的详细协议
bk-cli apigateway retrieve_gateway_api_details \
  --gateway_name bk-iam \
  --api_name create_system

# 确认好网关、方法、路径和参数后，再用 api 发调用
bk-cli api bk-iam GET /api/v2/systems/
```

如果你暂时没有现成的 system 子命令，这通常是最稳妥、最高效的探索方式。

### 申请网关或接口权限

遇到权限错误时，先区分网关 API 权限与业务系统权限。网关权限不足时，可按[网关权限申请指引](../skills/bk-cli-apigateway/SKILL.md#apply_gateway_permission)核对申请范围并准备请求体。业务权限按对应系统的流程处理。

`apigateway apply_gateway_permission` 只接受含应用 code 和 secret 的应用凭据。只有 access token 或个人 token 时，应停止申请并联系应用开发者，不能改用原始 API 或覆盖请求头绕过限制。

申请会创建单据并触发通知和审批。先用 `--dry-run` 预览。**Agent 每次提交前必须向用户确认网关、申请应用、资源范围、有效期和原因**，得到明确同意后才可加 `--confirmed` 提交。内容变更后需重新预览和确认。不要自动重试。提交成功后展示申请单号和实际返回的审批信息，等待审批结果。

### 查看系统命令的请求参数

通过 `--help` 查看参数和示例。对于声明了请求体结构的命令，使用 `-h --body-schema` 查看完整结构。以下命令只显示帮助，不会创建应用。

```bash
bk-cli apigateway list_gateway_apis --help
bk-cli paas create_cloud_native_app -h --body-schema
```

查阅[各系统的使用指引](../skills/)了解具体业务字段。准备执行写操作时，先核对 context、目标资源和请求内容。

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

## 6. 这些参数很常用

### `--context`

让当前命令临时使用指定 context，不影响全局切换结果。

```bash
bk-cli auth status --context dev
```

### `--dry-run`

支持预览的命令可在执行前检查参数。对于已配置的 MCP 服务，只有 `mcp call` 支持离线预览，且须使用完整的 `--body`。

```bash
bk-cli api bk-demo GET /api/v2/foo/ --dry-run
bk-cli update --dry-run
```

### `--verbose`

把更详细的请求和响应信息打到 `stderr`，适合排查问题。

```bash
bk-cli api bk-demo GET /api/v2/foo/ --verbose
```

### `--insecure`

跳过 HTTPS 证书校验，行为类似 `curl --insecure`。只建议在临时调试自签名证书或测试环境时使用；`--dry-run` 不会发起网络请求，因此不会触发 TLS 连接。

```bash
bk-cli api bk-demo GET /api/v2/foo/ --insecure
```

### `--header`

给单次网关请求补充或覆盖 header。连接已配置的 MCP 服务时，使用服务配置中保存的 headers。

```bash
bk-cli api bk-demo GET /api/v2/foo/ \
  --header "X-Request-Id:req-001"
```

也可以单次覆盖认证或租户 header：

```bash
bk-cli api bk-demo GET /api/v2/foo/ \
  --header 'X-Bkapi-Authorization:{"access_token":"custom-token"}' \
  --header 'X-Bk-Tenant-Id:tenant-b'
```

## 7. 高级用法

### 1. 在脚本里使用

`bk-cli` 默认输出结构化 JSON，这对脚本很友好。

API 响应中的 JSON 数字会按原始字面量输出，例如 `9007199254740993` 不会在 CLI 内被舍入为 `9007199254740992`，也不会被转成字符串。`--dry-run` 不发请求，只预览输入的 query/body，并使用同样保留数字字面量的解析方式。下游工具的解析或算术操作仍受该工具自身的数字精度限制。

```bash
# 先检查凭据，失败就退出
bk-cli auth check >/dev/null

# 请求结果交给 jq 继续处理
bk-cli api bk-apigateway GET /api/v2/open/gateways/ | jq .
```

### 内置 jq 筛选

raw API、MCP 子命令、`skills search/download/install` 和系统 action 可以直接用 `--jq` 查询完整最终 envelope：

```bash
# 提取网关名称，每个名称是一行带引号的 JSON 字符串
bk-cli apigateway list_gateways --jq '.data.items[] | .name'

# 在 CMDB 完成所有分页后汇总主机 ID
bk-cli cmdb list_biz_hosts_all --bk_biz_id 2 --jq '.data.info | map(.bk_host_id)'

# 对已脱敏预览查询 URL
bk-cli api bk-demo GET /api/v2/foo/ --dry-run --jq '.request.url'

# stdin 仍用于请求体，jq 不额外读取 stdin
bk-cli api bk-demo POST /api/v2/foo/ --body - --dry-run --jq '.request.body' < body.json
```

每个结果是一行合法 JSON：对象和数组紧凑编码，字符串带引号并转义换行；多结果输出 JSON Lines，`empty` 无输出。`null` / `false` / `empty` 不采用外部 jq 的 `-e` 退出规则。根输入是 envelope，因此上游内容通常从 `.data` 开始查询。`context`、`auth`、`doctor`、`version`、`update`、`skills list/read` 等命令不支持此 flag，使用时会明确报错。

空表达式、语法错误和未知函数在请求前失败，退出 1。运行错误或预算耗尽退出 2，并在 stdout 保留完整原结果、stderr 给出 `jq_execution_error` 或 `jq_limit_exceeded`。真实请求已经完成时会明确提示；先检查原结果中的任务/资源 ID，避免直接重跑写命令。已确认失败的结果不会被投影隐藏，原命令的 HTTP/业务判定及退出语义不变。stdout 写入失败返回非 0，部分写出后停止输出。

内置解释器为 gojq v0.12.19，无需外部 jq。正常 `halt` 结束展示，`halt_error` 作为展示错误处理。固定预算为 2 秒、10,000 个结果、16 MiB 编码输出（含换行）。不开放系统环境变量、文件模块或额外 stdin；不提供 `-r` / `-e`，部分正则特性与外部 jq 有差异。整数 ID 与整数运算保持精度，小数及指数按 gojq 浮点语义处理，不保证任意精度小数。投影只减少展示量，不减少上游请求或下载量；进程内计算不提供严格内存隔离。

### 2. 优先查看是否有对应的  system 子命令，没有的话再切换使用 `api`

使用 `-h` 方法，查看是否有对应的 system 子命令。优先使用 system 子命令。

如果没有对应的 system 或 system 子命令，再切换使用 `api`。

这是最省时间、也最不容易卡住的用法。

### 3. 多环境并行使用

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

### 4. 开启 shell 自动补全

如果你经常使用 `bk-cli`，可以生成自动补全脚本：

```bash
bk-cli completion bash --help
bk-cli completion zsh --help
bk-cli completion fish --help
```

## 8. 常见注意事项

### 先 `context init`，再 `auth login`

没有 context 时，`bk-cli` 不知道应该连哪个 BlueKing 环境。

### tenant 属于 context，不属于凭据

如果某个环境总是用同一个 tenant，建议在 `context init` 或 `context create` 时设置。
如果只是偶尔覆盖一次，用 `--header 'X-Bk-Tenant-Id:...'` 更方便。

### `--path` 适合模板路径，固定路径直接写出来更直观

这两种都可以：

```bash
bk-cli api bk-apigateway GET /api/v2/open/gateways/bk-iam/resources/

bk-cli api bk-apigateway GET /api/v2/open/gateways/{gateway_name}/resources/ \
  --path '{"gateway_name":"bk-iam"}'
```

如果路径已经是固定值，直接写完整路径通常更好读。

### 403 不一定都是同一种权限问题

可以先按这个思路判断：

- 如果网关返回类似“App has no permission”或错误码 `1640301`，通常是 API 权限
  - [应用如何申请调用对应网关的权限？](faq.md#应用如何申请调用对应网关的权限)
- 如果上游业务系统返回类似 `bk_error_code 9900403`，通常是业务权限

### 命令名和 context 名尽量使用小写字母、数字和中划线

这样最稳妥，也最不容易碰到本地校验错误。

## 9. 遇到问题时先看哪里

推荐按这个顺序排查：

1. 先运行 `bk-cli <命令> --help`
2. 对支持预览的命令加 `--dry-run` 检查请求
3. 需要更多细节时，再加 `--verbose`
4. 检查当前环境是否正确：`bk-cli context status`
5. 网关请求用 `bk-cli auth status` 检查本地凭据。已配置的 MCP 服务用 `bk-cli mcp show <name>` 核对地址和脱敏配置。

## 10. 相关文档

- 项目简介与快速入口：[README.md](https://github.com/TencentBlueKing/bk-cli/blob/master/README.md)
- 常见问题：[docs/faq.md](faq.md)
- 开发者视角的扩展指南：[docs/develop-extension-guide.md](https://github.com/TencentBlueKing/bk-cli/blob/master/docs/develop-extension-guide.md)
