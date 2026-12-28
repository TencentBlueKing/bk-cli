# 任务状态与节点排障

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
