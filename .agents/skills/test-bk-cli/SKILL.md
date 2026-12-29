---
name: test-bk-cli
description: 交互式测试和探索蓝鲸 CLI（bk-cli）命令。当用户希望测试 bk-cli、探索蓝鲸平台 API、验证 bk-cli 功能，或对蓝鲸各系统（cmdb、gse、job、sops、nodeman、devops 等）执行只读命令时，使用此 skill。触发短语包括"测试 bk-cli"、"test bk-cli"、"探索 bk-cli 命令"、"查看 bk-cli 接口"，或任何涉及 bk-cli 子命令测试的场景。
---

# 验证 bk-cli 命令

用于与用户交互的 CLI 检查。自动化集成测试走[仓库验证流程](../../../tests/integration/AGENTS.md#verification-workflow)。

## 确认目标和边界

开始前确认 `bk-cli version` 或 `bk-cli -h` 可执行，并与用户确认要检查的 context、系统和允许访问的资源。真实环境只运行已确认无写入副作用的接口。按以下顺序执行，先用帮助核对版本、命令和参数。

| 阶段 | 验证对象 |
|---|---|
| 基础 | `help`、`version`、`update -h`、`completion -h`。更新与补全安装不执行。 |
| 本地配置 | 在临时配置目录内验证 context 增删切换和登录生命周期。 |
| 网关 | 使用确认过的现有 context，先查询网关与接口信息，再选 2–3 个只读 API 验证。 |
| 系统 | 通过实际 system action 验证参数、权限和输出。 |

只有用户要求预览时使用 `--dry-run`。保护用户已有 context、凭据和激活状态。命令及输出中的凭据必须脱敏。

## 离线检查命令指引

只检查系统命令帮助时无需配置 context、登录或发起请求。用待测二进制依次查看系统、子系统和 action 的 `-h`。已接入指引的命令应能从 `Guidance` 找到输入来源或操作注意事项，按 `Skills` 中的命令打开内置文档。检查同名 action 是否与父路径匹配。声明了请求体结构时另查 `-h --body-schema`，此时只显示结构。

例如用 `bk-cli devops pipeline get_build_status -h` 确认构建 ID 的来源，再用 `bk-cli devops pipeline get_build_list -h` 检查上一步的输入。只看帮助和内置文档即可完成此检查。

## 本地配置和登录

先看 `bk-cli context -h` 与 `bk-cli auth -h`。以下命令在子 shell 设置新的 `BK_CLI_CONFIG_DIR`，用占位地址和固定测试凭据验证写入、读取和清理。这里的 `default` 与 `test-ctx` 都属于临时目录。`auth status` 检查本地状态，无需验证网络或凭据的服务端有效性。

```bash
(
  set -e
  test_config_dir=$(mktemp -d)
  trap 'rm -rf -- "$test_config_dir"' EXIT
  export BK_CLI_CONFIG_DIR="$test_config_dir"

  bk-cli context init --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}/'
  bk-cli context create test-ctx --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}/'
  bk-cli context use test-ctx

  bk-cli auth login --bk_app_code='test_bk_app_code' --bk_app_secret='test_bk_app_secret' --bk_token='test_bk_token'
  bk-cli auth status  # data.has_credentials 为 true
  bk-cli auth logout
  bk-cli auth status  # data.has_credentials 为 false
  bk-cli auth login --bk_app_code='test_bk_app_code' --bk_app_secret='test_bk_app_secret' --bk_token='test_bk_token'

  bk-cli context list  # data.active 为 test-ctx
  bk-cli context use default
  bk-cli context delete test-ctx
  bk-cli context list  # data.active 为 default，且列表无 test-ctx
)
```

## 网关发现与原始 API

为远端查询显式传入用户确认的 `--context`，避免通过 `context use` 改动当前环境。先用 `bk-cli apigateway -h` 查看子命令，再按顺序定位网关和接口。替换示例中的 context、网关及 API 名。

```bash
bk-cli --context '<context>' apigateway list_gateways
bk-cli --context '<context>' apigateway list_gateway_apis --gateway_name '<gateway_name>'
bk-cli --context '<context>' apigateway retrieve_gateway_api_details --gateway_name bk-apigateway --api_name v2_open_list_gateways
bk-cli --context '<context>' api bk-apigateway GET /api/v2/open/gateways/ --query '{"name":"bk-iam"}'
```

最后一行使用上一步确认的 method/path。仅在这一阶段使用 `bk-cli api`。只读接口可以采用 GET 或 POST，执行前确认实际业务行为。路径与参数来自当前帮助或接口声明。

## 只读系统命令

1. 用 `bk-cli <system> -h` 查看可用动作和一层 subsystem，逐级查看目标 action 的 `-h`。
2. 从 `get_*`、`list_*`、`search_*`、`find_*`、`query_*`、`retrieve_*` 等候选中确认实际只读语义。跳过 `create`、`delete`、`update`、`transfer`、`install`、`start`、`operate`、`push`、`fast_execute`、`revoke`、`retry` 等写操作。
3. 优先用已获取的响应推导必要参数。只能由用户确认的 `job_instance_id`、`project_id` 等再询问。
4. 执行对应系统的真实子命令。失败时报告并等待用户指示。始终通过被测 action，避免用原始 API 绕过。

| 已执行 | 后续可用参数 |
|---|---|
| `search_business` | `bk_biz_id` |
| `list_biz_hosts` | 主机 IP、`bk_agent_id` |
| `search_set` | 查询 `search_module` 所需的 `bk_set_id` |
| `get_job_instance_status` | 日志查询所需的 `step_instance_id` |

## 处理拒绝

遇到 403 即停止本次调用，不重试或改走其他端点。用响应头、错误码和消息确认权限层级。

| 证据 | 给用户的下一步 |
|---|---|
| 网关 `1640301` / `App has no permission` | 核对消息中的应用、网关或接口。请应用开发者通过蓝鲸开发者中心申请所需网关 API 权限，或由有权限的网关管理员在「应用权限」授权。 |
| 业务系统 IAM 错误，例如 `9900403` | 核对系统、操作和资源，请实际调用身份按该系统的规则向权限中心申请业务权限。 |

例如，响应含 `App has no permission [bk_app_code=bk_apigw_test, gateway=bk-sops]` 时，告知用户需要确认 `bk_apigw_test` 对 `bk-sops` 目标接口的授权。收到授权结果且用户要求时才重新验证。

## 报告结果

每次调用提供实际执行的命令、脱敏后的原始输出和一行结果。若 `info` 或 `data` 数组超过 10 项，只展示前 3 项并注明总数。阶段或系统完成时汇总。

| 命令 | 状态 | 备注 |
|---|---|---|
| `search_business` | 成功 | 返回 1 条业务 |
| `list_biz_hosts` | 成功 | 共 52 台主机 |
| `list_hosts_without_biz` | IAM 403 | 需要 `view_resource_pool_host` 权限 |
