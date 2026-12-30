---
name: bk-cli-monitor
description: 当需要通过 `bk-cli monitor` 以用户权限查询蓝鲸观测数据或配置仪表盘、告警策略、采集、拨测和预计算规则时使用。覆盖业务空间、指标、日志、告警、事件、APM/Trace/Profiling、仪表盘、关联关系、告警配置、日志采集或日志提取状态。用户给出 bk_biz_id、告警 ID、索引集 ID、APM 应用、trace_id、指标表等标识，或要求判断某个观测工具能否执行时，优先使用本 skill。
---

# bk-cli monitor — 使用与排障

开始前先读 [共享使用指引](../bk-cli-shared/SKILL.md)。只通过 CLI 读取内置指引时，执行 `bk-cli skills read bk-cli-shared --raw`。使用包含 `monitor` 的构建，并登录用户选定的数据来源。人工准备配置见 [Profile 初始化](../../docs/monitor.md)。

## 先选业务和数据来源

- 有团队 Profile 时，先用 `profile list` 与 `profile show` 核对业务和资源。多组件或多绑定时明确传 `--component`、`--binding`，范围冲突时停下来确认。Profile 只保存观测配置，查询权限仍由服务端校验。
- 没有 Profile 时，用 `find --type space` 查业务，再从当前账号可见目录确认索引集、指标表或 APM 应用。已知且确认过的资源 ID 可直接使用。多个候选时根据业务、数据来源与采集范围做选择。避免猜测业务、表、索引集、应用与 Trace ID。
- 优先选择短时间窗，例如 `--since 15m`。无偏移的日期按 `Asia/Shanghai` 解释，可设 `--timezone`。`--since` 最大 24 小时且与具名起止时间互斥，传完整 `--body` 时以 body 为准。时间格式、单位与查询边界见 [查询时间](references/time-inputs.md)。

```bash
bk-cli monitor profile show --profile checkout-prod
bk-cli monitor log search_logs --profile checkout-prod \
  --query_string 'ERROR OR WARN' --since 15m --limit 20
```

将 `checkout-prod` 换成团队记录。可用 `--profile_file` 或 `BK_CLI_MONITOR_PROFILE_FILE` 指定配置文件。[V1、V2 查询示例](references/quick-start.md)与[配置格式、优先级及检查](references/profiles.md)。

## 按任务读取参考

| 任务 | 首选命令 | 参考 |
| --- | --- | --- |
| 查业务、资源及工具能力 | `find`、`tools search/schema`、目标命令的 `--help` | [资源目录、翻页与模块覆盖范围](references/discovery.md) |
| 查日志、字段或单条上下文 | `log search_logs`、`log get_index_set_fields`、`log search_index_set_context` | [日志场景、过滤与上下文示例](references/logs.md) |
| 查指标或诊断告警指标 | `find --type metric`、`metric execute_range_query` | [指标模板、告警维度与范围查询](references/metrics.md) |
| 查告警、关联日志与调用链 | `alert get_alert_info`、`alert get_alert_log_relations`、`apm search_spans` | [告警范围及 Trace 查询示例](references/alerts-and-traces.md) |
| 配置仪表盘、告警、采集等 | 先用 `tools search --capability mutation` 查已支持操作 | [配置预检、提交与回查](references/configuration.md) |
| 处理权限、错误或超时 | `permission check/list`、`status --offline`，按错误码判断 | [权限申请入口、错误与结果语义](references/troubleshooting.md) |

通过 CLI 读取参考时，在 `bk-cli skills read bk-cli-monitor/references/quick-start.md --raw` 中换用对应文件名。只读当前任务所需文件。

## 执行与结果边界

- 帮助中的业务 `2`、索引集 `101` 和告警 `demo-alert-1` 为示例。先用 `find` 或列表命令核对自己的资源 ID。配置示例中的 `change.json` 需按 `tools schema` 准备，见[配置变更](references/configuration.md)。
- 查询可加 `--dry-run` 核对目标、资源、时间和请求参数。预览不证明权限、表达式有效或实际下发成功。复现相对时间查询时固定起止时间。
- 配置操作不使用 Profile。核对 context、租户、业务与 stage，检查网关资源授权和业务配置权限，先预览同一份输入，再取得用户对具体改动的确认并传 `--confirm`。用户只要求查询或预览时停在预览。提交后按资源 ID 回查，超时、冲突或结果未知时先确认状态。
- 空结果只表示本次条件未命中。避免自动扩大查询范围、切换来源或将查询结果当作根因。检查退出码和结构化错误，显示错误时保留请求 ID；业务日志和配置内容应存放在授权位置。
- `permission_only` 表示没有验证资源元数据。预检不会读取日志正文或执行 SQL。`permission apply` 提供申请链接，用户自行打开链接处理。
