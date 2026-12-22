---
name: bk-cli-sops
description: 使用 bk-cli sops 查找项目与流程模板、选择执行方案、运行任务、排查节点、管理周期任务或查询插件和执行时间。
---

# 标准运维

先阅读[共享使用规则](../bk-cli-shared/SKILL.md)，确认 context、租户、用户身份和网关环境。命令格式为 `bk-cli sops <模块> <操作>`。用 `-h` 查看示例和参数，有请求体说明的命令可用 `-h --body-schema`。

## 执行前确认

- 先查项目和模板，核对名称、ID 和目标环境。重名时请用户选择。以下 ID 均为示例，执行时换成实际查询结果。
- `--bk_biz_id` 默认填 CMDB 业务 ID。使用标准运维项目 ID 时，查询命令同时指定 `--scope project`，POST 则在完整请求体中传 `"scope":"project"`。公共模板列表和详情不需要业务 ID。
- 写操作先用 `--dry-run` 展示目标和影响，确认后才移除该参数。预览只构造请求，不验证远端权限或流程有效性。注意遮盖业务参数中的敏感值。
- `--body` 支持 JSON、`@文件` 和 `-`（标准输入）。完整请求体会覆盖用于合成请求体的命名参数。传入 `--body ""` 等同于未传，必填请求体仍需提供，空文件和空标准输入会报错。路径上的 ID 仍需传入。变量键如 `${version}` 应保留原样，在 shell 中用单引号。
- 查看输出中的 HTTP 状态及服务端返回的 `result`、`code` 和 `message`。仅凭 CLI 正常退出不能判断任务成功。

## 从模板创建任务

```bash
bk-cli sops project get_user_project_list
bk-cli sops project get_user_project_detail --bk_biz_id 2
bk-cli sops template get_template_list --bk_biz_id 2 --name_keyword deploy
bk-cli sops template get_template_info --bk_biz_id 2 --template_id 100 --include_constants
bk-cli sops template get_template_schemes --bk_biz_id 2 --template_id 100 --with_constants
bk-cli sops template preview_task_tree --bk_biz_id 2 --template_id 100 \
  --body '{"exclude_task_nodes_id":[]}'
```

从模板列表取得 `template_id`。查看模板详情时可用 `--template_format yaml` 获取 YAML 流程树，默认格式为 JSON。用模板详情和执行方案核对需要填写的变量，无法确认动态选项时请用户提供实际值。预览接口按排除的可选节点计算流程树。空列表保留所有节点，不能代表任意执行方案的结果。

```bash
bk-cli sops task create_task --bk_biz_id 2 --template_id 100 --name smoke \
  --template_source business --template_schemes_id '[12]' \
  --constants '{"${version}":"v2"}' --dry-run
bk-cli sops task start_task --bk_biz_id 2 --task_id 101 --dry-run
```

- 通过 `--body` 创建任务时，请传入包含任务名称 `name` 的 JSON 对象。
- 执行方案 ID 来自 `get_template_schemes`。可用单个 ID 或 JSON 数组。不要重复选择同一方案，例如 `12`、`"012"` 和 `"１２"` 代表同一个 ID。有执行方案时，不要同时传 `pipeline_tree` 或非空的 `execute_task_nodes_id`、`exclude_task_nodes_id`。
- 项目模板支持 `--template_source project` 和 `business`。查询任务时，CLI 会将 `business` 转为 `project` 发送。
- **版本限制**：`sops task get_task_list` 的 `--template_source` 和 `--create_info` 已确认在内部版 V3.6.X API Server 支持，可用 `--template_source onetime` 查询一次性任务。公开版 bk-sops（`dev_multi_tenant_iamv4`，`cb0182a`）会忽略这两个参数，即使请求成功也可能返回其他来源的任务。执行操作前请核对任务 ID 和来源。
- 公共模板使用 `get_common_template_list`、`get_common_template_info` 查询，创建任务时指定 `--template_source common` 和目标业务。
- 从实际创建结果取 `task_id`，需要改参时可在启动前使用 `modify_constants_for_task`。启动返回成功只表示请求已受理，随后查询执行状态。

## 查询与排障

```bash
bk-cli sops task get_task_list --bk_biz_id 2 --keyword smoke --limit 20
bk-cli sops task get_task_detail --bk_biz_id 2 --task_id 101
bk-cli sops task get_task_status --bk_biz_id 2 --task_id 101 --with_ex_data --with_failed_node_info
bk-cli sops task get_tasks_status --bk_biz_id 2 --body '{"task_id_list":[101,102],"include_children_status":true}'
bk-cli sops task get_task_operate_record --bk_biz_id 2 --task_id 101
```

任务列表和轻应用列表支持 `--limit 0` 只取总数。查询单个任务状态时，关闭的详情开关会从请求中省略。支持自动重试状态的版本还可传 `--with_auto_retry_status`。

批量查询每次最多 50 个任务，ID 使用正整数。数值为整数的 `1.0` 和 `1e1` 会分别按 `1` 和 `10` 查询。创建或启动请求超时时，先按业务、模板、名称和创建时间回查任务，再查看状态和操作记录。无法确认结果时不要重复提交。

从状态树获取运行时节点 ID、执行版本和插件编码。子流程可传 `--subprocess_stack`（JSON 数组）。先看失败详情，再按需要查日志。

```bash
bk-cli sops node get_task_node_detail --bk_biz_id 2 --task_id 101 --node_id nodeA --component_code job_fast_execute_script
bk-cli sops node get_task_node_data --bk_biz_id 2 --task_id 101 --node_id nodeA --component_code job_fast_execute_script
bk-cli sops node get_task_node_log --bk_biz_id 2 --task_id 101 --node_id nodeA --version v1
bk-cli sops node get_task_plugin_log --bk_biz_id 2 --task_id 101 --node_id nodeA --plugin_code job_fast_execute_script --trace_id trace1
bk-cli sops node get_node_job_executed_log --bk_biz_id 2 --task_id 101 --node_id nodeA
```

`task operate_task` 支持 `--action pause|resume|revoke`。使用 `node operate_node` 重试、跳过或恢复节点前，确认节点状态、下游影响及已产生的外部操作。

## 模板、调度及其他查询

| 模块 | 命令 | 使用提示 |
| --- | --- | --- |
| template | `create_template`、`create_template_scheme` | 用 `--body @template.json` 提交完整流程树。创建方案时 `data` 填模板中的可选节点 ID 列表，至少包含一个节点。 |
| periodic | `get_periodic_task_list`、`get_periodic_task_info` | 使用周期任务 ID，与单次执行的任务 ID 区分。 |
| periodic | `create_periodic_task`、`modify_cron_for_periodic_task`、`modify_constants_for_periodic_task`、`set_periodic_task_enabled` | 创建时可在请求体中传 `"include_edit_info":true` 返回编辑信息。确认执行频率和生效范围，启停必须显式传布尔值，例如 `--body '{"enabled":false}'`。操作后回查调度状态。 |
| plugin | `get_plugin_list`、`get_plugin_base_info`、`get_plugin_detail` | 先查编码，再按 `--code` 和 `--version` 查看插件。 |
| analytics | `get_mini_app_list`、`get_task_effective_time` | 查询轻应用或任务有效执行时间。 |

## 版本与权限

- `create_template`、`create_template_scheme`、`modify_constants_for_task`、`get_node_job_executed_log`、`get_plugin_detail`、`get_plugin_base_info` 在部分版本缺少网关声明或实现。资源不存在时核对当前环境和网关发布版本。
- 使用个人令牌登录时，标准运维命令自动请求目标环境下的 `/tools/` 路径。例如查询任务状态会访问 `/tools/get_task_status/{task_id}/{bk_biz_id}/`。请确认该环境已发布对应的 `tools_get_task_status` 等资源，并为令牌授权。请求失败时不会自动重试原路径。
- 使用应用凭证或 Access Token 时沿用原路径。路由由当前 context 的凭证类型决定，手动设置 `--header` 不会切换路径。`bk-cli api` 直接使用传入的路径。
- CLI 包含命令并不保证当前网关允许使用个人令牌。接口未开放时联系网关负责人，令牌未授权时核对所选 API，应用缺权时申请对应资源。若标准运维返回 IAM 拒绝，按具体项目、模板或任务申请操作权限。不能从 MCP 授权推断 API 授权。
