# 模板、调度及其他查询

| 模块 | 命令 | 使用提示 |
| --- | --- | --- |
| template | `create_template`、`create_template_scheme` | 用 `--body @template.json` 提交完整流程树。创建方案时 `data` 填模板中的可选节点 ID 列表，至少包含一个节点。 |
| periodic | `get_periodic_task_list`、`get_periodic_task_info` | 使用周期任务 ID，与单次执行的任务 ID 区分。 |
| periodic | `create_periodic_task`、`modify_cron_for_periodic_task`、`modify_constants_for_periodic_task`、`set_periodic_task_enabled` | 创建时可在请求体中传 `"include_edit_info":true` 返回编辑信息。确认执行频率和生效范围，启停必须显式传布尔值，例如 `--body '{"enabled":false}'`。操作后回查调度状态。 |
| plugin | `get_plugin_list`、`get_plugin_base_info`、`get_plugin_detail` | 先查编码，再按 `--code` 和 `--version` 查看插件。 |
| analytics | `get_mini_app_list`、`get_task_effective_time` | 查询轻应用或任务有效执行时间。 |
