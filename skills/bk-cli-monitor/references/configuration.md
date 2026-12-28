# 观测配置变更与回查

此处是管理操作。确认为用户要求的变更，核对业务、资源、权限与影响，预览后再请用户确认。

### 配置仪表盘和告警策略

配置沿用 `POST /mcp/<操作名>/`。个人令牌需要获得对应操作的网关资源授权，用户还需要目标业务的配置管理权限。配置命令不读取 Profile，不允许通用工具转发。先核对 context、租户、业务 ID 和 stage，默认 stage 为 `prod`。用户只想查询、评估或预览时，不要执行写入。

```bash
bk-cli monitor tools search --bk_biz_id '<业务ID>' --capability mutation
bk-cli monitor tools schema --tool create_dashboard
bk-cli monitor permission check --bk_biz_id '<业务ID>' --tool create_dashboard
bk-cli monitor dashboard create_dashboard --body @dashboard.json --dry-run
bk-cli monitor tools schema --tool create_alarm_strategy
bk-cli monitor permission check --bk_biz_id '<业务ID>' --tool create_alarm_strategy
bk-cli monitor alarm create_alarm_strategy --body @strategy.json --dry-run
```

配置文件为单个 JSON 对象，包含 `bk_biz_id` 和业务字段。可以用 `--body -` 从标准输入读取，最大 5 MiB。使用 `--body` 时请在对象中提供完整参数。单独指定的业务 ID 必须与对象一致。也可以省略 `--body`，改用命令帮助列出的具名参数。

- **仪表盘**。用 `get_dashboard_detail_by_uid` 获取模板。`configs` 是对象，键为 `grafana/<文件>.json` 或 `grafana/<目录>/<文件>.json`，值为单张 Grafana 仪表盘的 JSON 字符串。保留 `title`、`panels`、`__inputs`、`__requires`。`create_dashboard` 禁止覆盖，更新已有仪表盘时保留原 UID 并使用 `update_dashboard`。提交前逐项核对 `--dry-run` 输出的 `dashboard_paths`，路径按字典序排列，预览省略仪表盘正文。
- **策略创建**。提供 `name`、`scenario`，以及 `metric`、`detect`、非空 `notice_group_ids` 或完整的 `items`、`detects`、`notice`。简化阈值策略需在 `detect` 中指定级别、算法、触发次数、检测窗口和阈值条件。
- **策略更新**。用 `get_alarm_strategy` 精确定位单条策略，按 `update_alarm_strategy` 的契约提交完整配置并保留 `update_time` 和 `config_version`。若版本冲突，重新读取、比较差异并确认。
- **预计算规则**。预览、创建和更新命令的 `--config` 接受 JSON 对象或 YAML 字符串，支持 `'{name: demo}'` 这样的 YAML 流式映射。
- **预览与提交**。`--dry-run` 只在本地校验参数并展示目标、字段名和部分标识。预览不检查实时权限或下发结果。逐项核对原配置与改动，向用户说明业务、资源、覆盖或下发影响。用户明确确认后，对同一份输入将 `--dry-run` 换成 `--confirm`。文件内的 `confirm` 无法代替该选项。
- **回查**。提交后按资源 ID 查询实际结果。收到 `configuration_conflict` 时，重新读取采集配置并向用户确认差异。保存和下发可能分开完成。收到 `configuration_deploy_failed` 时，使用返回的配置 ID 查询 `get_metric_collector_status`。遇到 `configuration_result_unknown`、`configuration_failed`、超时或部分失败时先查详情和下发状态，避免重复提交。禁止将完整配置、脚本或连接信息贴到日志和会话中。
