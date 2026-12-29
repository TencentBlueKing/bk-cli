---
name: bk-cli-sops
description: 使用 bk-cli sops 查找项目与流程模板、选择执行方案、运行任务、排查节点、管理周期任务或查询插件和执行时间。
---

# 标准运维

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

定位失败节点时，先看 `bk-cli sops task get_task_status -h` 的 `Guidance` 和 `Skills`。注意区分分组命令和旧版扁平入口。

确认 context、租户、用户身份和网关环境。命令格式为 `bk-cli sops <模块> <操作>`。用 `-h` 查看示例和参数，有请求体说明的命令可用 `-h --body-schema`。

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

## 提交后与其他操作

- [任务状态与节点排障](references/diagnostics.md)包括列表筛选、批量查询（最多 50 个任务）、状态树、失败详情和日志。创建或启动超时先回查任务、状态与操作记录，结果不明时不要重复提交。重试、跳过或恢复节点前确认下游影响和已产生的外部操作。
- [模板、周期任务、插件与执行时间](references/modules.md)列出命令和输入限制。周期任务单独使用调度 ID，确认频率和范围，显式指定启停状态并回查。

## 版本与权限

- `create_template`、`create_template_scheme`、`modify_constants_for_task`、`get_node_job_executed_log`、`get_plugin_detail`、`get_plugin_base_info` 在部分版本缺少网关声明或实现。资源不存在时核对当前环境和网关发布版本。
- 所有 `bk-cli sops` 命令都使用 `/tools/` 路径。例如查询任务状态会访问 `/tools/get_task_status/{task_id}/{bk_biz_id}/`。请先确认目标环境已发布对应的 `tools_*` 资源。请求失败时不会回退到原路径。
- 切换凭证不会改变请求路径。使用应用凭证时，请核对应用对新资源的授权。原接口的授权不能证明应用已获得新资源权限。`bk-cli api` 仍使用调用者传入的路径。
- CLI 包含命令并不保证当前网关允许使用个人令牌。接口未开放时联系网关负责人，令牌未授权时核对所选 API，应用缺权时联系网关管理员授权。若标准运维返回 IAM 拒绝，按具体项目、模板或任务申请操作权限。不能从 MCP 授权推断 API 授权。
