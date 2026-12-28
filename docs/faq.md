# bk-cli FAQ

[用户指南](user-guide.md) · [扩展开发指南](develop-extension-guide.md)

[安装与 Skill](#安装与-skill) · [环境配置](#context) · [登录与权限](#auth) · [网关查询](#apigateway) · [请求报错](#请求报错)

## 基本问题

### bk-cli 是通用的吗？能用在其他环境吗？

可以。所有蓝鲸环境都可以使用，按规则配置 `context` 并使用对应环境的票据 `login` 即可。

另外，需要确保 `bk-cli` 安装所在机器能访问对应环境的网关地址。

如果不确定当前机器是否配置正确，可以先运行：

```bash
bk-cli doctor
```

它会检查本地 context、当前选中的 context、登录凭据摘要、`bk_api_url_tmpl` 渲染结果和网关连通性。只想看本地状态、不做网络探测时，使用 `bk-cli doctor --offline`。

## 安装与 Skill

### 查阅使用指引需要另装 Skill 吗？

无需单独安装。`bk-cli skills list` 列出随当前版本发布的指引，`bk-cli skills read bk-cli-shared` 可离线查看共享用法。安装 CLI 的方法见[用户指南](user-guide.md#安装)。

### 安装时报错 `Permission denied` 或 `Could not read from remote repository`

用 [npx skills](https://www.npmjs.com/package/skills) 从 GitHub 安装时，工具会通过 Git 获取仓库。请确保本机已安装 `git`，网络能访问 GitHub，当前 Git 身份有权读取目标仓库。`bk-cli auth login` 管理的是蓝鲸凭据，不能代替 Git 认证。

```bash
npx skills add https://github.com/TencentBlueKing/bk-cli.git
```

如果 Git 能读取仓库，但写入时提示 `Permission denied`，请检查安装目录的写权限。如果机器无法访问 GitHub，可以按下一条说明从本地目录安装。

### 机器所在的区域无法访问 GitHub 怎么办？

如果只需要查阅 bk-cli 内置指引，直接使用 `bk-cli skills list` 和 `bk-cli skills read` 即可。需要把 Skill 安装到 Agent 的工作目录时，可以通过文件分发。

先在能访问 GitHub 的机器上下载仓库。

```bash
git clone --depth 1 https://github.com/TencentBlueKing/bk-cli.git
```

将 [bk-cli/skills](https://github.com/TencentBlueKing/bk-cli/tree/master/skills) 目录打包并传到目标机器，解压到 `./bk-cli/skills/`。保留每个 Skill 的完整目录，包括 `SKILL.md` 和随附的 `references/` 等文件。

在目标机器上可以用 `bk-cli` 从本地目录安装，每次安装一个 Skill。以下命令安装共享指引。

```bash
bk-cli skills install ./bk-cli/skills/bk-cli-shared
```

如果目标机器已能运行 `npx skills`，也可以指定本地路径。完全离线时需提前准备好该工具及其依赖。

```bash
npx skills add ./bk-cli/skills
```

若目标 Skill 已发布到当前环境可访问的网关市场，还可以从 SkillHub 安装。参见 [Skill 来源和安装指引](../skills/bk-cli-skills/SKILL.md)。

## context

### context 可以怎么用？

这里的 context 设计参考了 k8s 的 context。

可以使用：

- `bk-cli context list` 查看所有 context
- `bk-cli context status` 查看当前生效的 context
- `bk-cli context use {context_name}` 切换 context
- `bk-cli xxxxxxxx --context {context_name}` 使用对应 context 发起调用

context 本身是逻辑上的设计，可以用于隔离：

- 作为环境隔离，例如测试环境和生产环境各使用一个 context，在同一台机器上用 `bk-cli` 操作多个环境
- 作为账号隔离，可以登录不同的账号（应用身份/用户身份），调用时按需切换

### `"context \"default\" already exists"`

现象：

```bash
bk-cli context init --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'
```

```json
{
  "ok": false,
  "error": {
    "code": "create_context_failed",
    "message": "context \"default\" already exists"
  }
}
```

原因：这台机器上之前已经初始化并创建了名为 `default` 的 context。

可以查看 `~/.bk-cli/contexts` 目录，`cat ~/.bk-cli/contexts/default/config.yaml`：

- 如果只是想改 `bk_api_url_tmpl` 或超时时间，直接改文件即可
- 如果是想变更登录票据，直接执行 `bk-cli auth login ...`，无需重新初始化
- 或者确认可以删除后，删掉 `contexts/default` 目录，然后重新执行初始化

## auth

### 可以重复 auth login 吗？

可以。重复 `auth login` 会更新本地的 `~/.bk-cli/contexts/<context>/credentials.enc`。

### login 时会校验票据的合法性吗？

登录会校验本地输入，例如所选登录方式的必填字段和个人 token 格式。通过本地检查后，CLI 将凭据加密保存。票据的真实性、有效期和接口权限由服务端在请求时校验。

### auth login 如何获取 bk_app_code 和 bk_app_secret?

访问 蓝鲸开发者中心-应用开发，搜索应用并进入应用管理页。

在应用管理页，展开左侧菜单**应用配置**，点击**基本信息**。tab 页面**密钥信息**中的 `bk_app_code` 和 `bk_app_secret`，即为访问云 API 所需的蓝鲸应用账号。

### auth login 如何获取 bk_ticket/bk_token?

用户登录蓝鲸后，浏览器 Cookies 中会存储用户登录凭证，此凭证即可代表用户身份。

使用 Chrome 浏览器，登录任意一个蓝鲸站点，F12 → Application → Cookies，搜索 `bk_ticket`（内部上云版）或 `bk_token`（其他环境）。

### auth login 需要的 access_token 如何获得？

https://bk.tencent.com/docs/markdown/ZH/APIGateway/1.17/UserGuide/Explanation/access-token.md

### 我可以使用非自己 app 签发的 access_token 吗？例如 aidev 或蓝鲸监控 MCP 签发的？

只有在签发应用允许的用途和授权范围内才能使用。`access_token` 同时关联应用和用户。用其他应用签发的 `access_token` 调用接口时，网关识别到的是这个 token 关联的应用身份。

例如，使用 AIDev 或蓝鲸监控 MCP 对应应用签发的 `access_token` 时，请求使用的是 AIDev 或监控应用的 `app_code`。如果它只申请了自己系统的接口权限，调用其他要求应用授权的接口就可能被拒绝。给你自己的应用申请权限，也不会改变这个 token 对应应用的权限。

如果需要为自己的应用申请接口权限，请联系应用开发者。`bk-cli apigateway apply_gateway_permission` 要求提供 `bk_app_code` 和 `bk_app_secret`，不能用 `access_token` 或 `personal_token` 代替。

### 有没有可能就以个人 access_token 通用？有个人 access_token 其实就知道是谁了，就能知道这个人对某个系统有哪些权限

不能仅凭用户身份判断所有接口都可以调用。产品页面使用的接口和接入网关的接口可能不同，认证和授权要求也可能不同。

例如，Agent 通过 Playwright 打开浏览器，使用你的登录态在产品页面上操作成功，说明你有权完成这次页面操作。使用 `bk-cli api` 或系统命令时，请求走的是目标系统接入蓝鲸 API 网关的接口。**是否需要应用身份、是否需要申请接口权限，取决于该网关接口的配置。**

1. 接口要求应用认证，但不要求申请接口权限时，仍需提供应用身份，可以省去接口权限申请和审批。例如 `bk-cli apigateway list_gateways`。
2. 接口只要求用户认证时，例如蓝盾 DevOps 的 `get_build_list`，网关不要求应用身份。需要提供该环境认可的有效用户凭据，业务系统仍可能检查用户对项目或流水线的权限。
3. 接口同时要求应用认证和接口授权时，即使用户在产品页面有权限，调用应用也需要获得相应的接口授权。

支持个人 token 的部署可以用 `bk-cli auth login --personal_token='<personal-token>'` 登录。`personal_token` 和 `access_token` 是两种不同的凭据。前者通过 Bearer 认证调用获准访问的接口，可用范围由服务端决定。

### 当前的权限是怎么控制的？

**请求携带的身份**

- `bk_app_code` + `bk_app_secret` 代表应用。
- `bk_ticket` 或 `bk_token` 代表用户。
- `access_token` 关联应用和用户。
- `personal_token` 是独立的个人凭据，适用于支持 Bearer 认证的接口。

**接口调用权限与业务权限**

- **接口调用权限**。应用在蓝鲸开发者中心注册。如果网关接口启用了应用权限校验，调用应用需要获得目标网关或对应接口的授权。
- **业务权限**。业务系统根据当前用户和操作对象做授权判断，例如通过权限中心检查用户能否查看某个项目或执行某条流水线。

如果两类权限都要校验，应用获得接口授权、用户拥有相应业务权限，调用才能通过这两项检查。给应用开通接口权限不会同时授予用户业务权限，反之亦然。

`bk-cli auth check` 只检查本地凭据。遇到 403 时，按[权限排查说明](user-guide.md#403-不一定都是同一种权限问题)确认是哪一层拒绝了请求。

### 应用如何申请调用对应网关的权限？

访问 蓝鲸开发者中心-应用开发，搜索应用并进入应用管理页。

点击左侧菜单**云 API 权限**，进入云 API 权限管理页，切换到**网关 API** 页。

在网关列表中，筛选出待申请权限的网关，点击网关名，然后在右侧页面选中需访问的网关 API，点击**批量申请**。在申请记录中，可查看申请单详情。待权限审批通过后，即可访问网关 API。

**申请后**，在 网关 API 文档 查找对应网关的负责人，**联系负责人审批**。

### 支持设备码方式进行 login 吗？

当前版本尚未实现设备码登录。请使用[登录参数或环境变量](user-guide.md#第二步登录)。

## api

### bk-cli api 能调用自己的非公开网关或接口吗？

可以。非公开只是不能通过 `bk-cli apigateway` 查询到，但是 `bk-cli api` 本质上是拼接一个 HTTP 请求发送，并不限制公开/非公开。

已知方法和路径后可以直接发起请求，能否成功取决于接口发布状态、认证和授权。

## apigateway

### bk-cli apigateway 为什么查不到我的网关或接口

`bk-cli apigateway` 只能查询到：公开的网关、公开的接口。

私有网关或不公开的接口，无法查询到。

### 通过 bk-cli apigateway 查询回来接口之后的调用为什么接口拼接参数不对？

`bk-cli apigateway` 查询回来的接口协议，是对应系统网关注册到蓝鲸 apigateway 的接口定义。

如果这份定义信息使用标准 OpenAPI 声明，有完整的请求参数声明，并且有完整的文档/example，那么 agent 拼接 `bk-cli api` 的参数非常准确，不会出错。

但是如果对应的接口没有提供 OpenAPI 声明，甚至连文档都没有，那么 agent 无法构造出合法的请求体，导致接口请求报错。

**完全取决于被调用系统的注册信息是否完善。**

如果发现不完善的，可以给对应网关管理员提需求，补齐接口声明。

### 作为网关管理员，如何提升 bk-cli 调用接口的准确性和成功率？

1. 修改网关的【描述】信息，包含网关的定位/能力/领域范围等，确保用户在使用 cli 探索的时候能找到这个网关
2. 确认网关的接口 OpenAPI 声明是否完整
   - 如果不完整，需要从页面或自动化导入 yaml 中，补齐接口的请求参数声明
3. 确认接口的文档是否完整
   - 需要包含接口的完整说明，特别是一些参数定义、枚举、特殊情况等

## 请求报错

### Parameters error [reason=\"\"]

```json
{
  "ok": false,
  "status": 400,
  "headers": {
    "Content-Type": "application/json; charset=utf-8",
    "X-Bkapi-Error-Code": "1640001",
    "X-Bkapi-Error-Message": "Parameters error [reason=\"\"]",
    "X-Bkapi-Request-Id": "5211965e-1133-479d-a360-2821c91cabba",
    "X-Request-Id": "a7994e08d2f63d32198231678663a790"
  },
  "data": {
    "code": 1640001,
    "code_name": "INVALID_ARGS",
    "data": null,
    "message": "Parameters error [reason=\"\"]",
    "result": false
  }
}
```

可能原因：

- `bk-cli auth login` 的参数，特别是 `--bk_token=""`，使用的双引号，当 `bk_token` 值中有 `$` 符号时，bash 会当成变量渲染，导致 `bk_token` 值错误。此时需要将**双引号**改成**单引号**规避渲染。
