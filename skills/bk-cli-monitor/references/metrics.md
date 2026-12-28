# 指标查询与告警指标诊断

选定业务和指标，先核对指标和标签的口径，再执行时间范围查询。

### 3.2 指标：查看一段时间内的变化

指标支持 PromQL 范围查询，也提供指标组、字段目录与 SQL 查询入口。可以用于查看错误率、耗时、吞吐等变化，具体取决于业务已接入的指标。

```bash
# 查看可用的指标组；这不是所有监控数据的总目录
bk-cli monitor metric list_time_series_groups --bk_biz_id '<业务ID>'

# 查看选定指标表的字段
bk-cli monitor metric list_time_series_metrics \
  --bk_biz_id '<业务ID>' --table_id '<指标表ID>'

# 按已确认的表达式查询最近一小时，每分钟一个查询步长
bk-cli monitor metric execute_range_query \
  --bk_biz_id '<业务ID>' --promql '<PromQL表达式>' --since 1h --step 1m
```

不知道指标在哪张表时，用 `find --type metric` 按关键词、结果表或告警查找。结果里的 `promql_metric` 是 PromQL 指标名，`promql_templates` 是服务端按指标类型给出的常用写法（瞬时值取均值、最大值和 Top 10；计数器取速率和增量；直方图取 P99/P95），可直接交给 `execute_range_query`。指标类型由指标名后缀推断，口径仍以业务定义为准。

```bash
# 从告警出发：返回告警自身指标、related_tables、按告警维度生成的标签过滤和建议时间窗
bk-cli monitor find --type metric --bk_biz_id '<业务ID>' --alert_id '<告警ID>'

# 看告警相关表里的其他指标；模板会带上告警维度过滤
bk-cli monitor find --type metric --bk_biz_id '<业务ID>' --alert_id '<告警ID>' --table_id '<related_tables 中的表>'
```

`--alert_id` 还需要告警查看权限。建议时间窗是告警开始前 30 分钟到告警结束；查询跨度仍不能超过 24 小时。

排查告警时，可显式加 `--mode diagnostic`。只传告警 ID 会返回触发指标、策略 PromQL、候选实体和同实体的其他候选指标；传关键词时看 `keyword_matches`；传结果表 ID 后，即使同时传关键词，也只在该表内查，结果见 `table_metrics`。

```bash
bk-cli monitor find --type metric --mode diagnostic --bk_biz_id '<业务ID>' --alert_id '<告警ID>'
bk-cli monitor find --type metric --mode diagnostic --bk_biz_id '<业务ID>' --alert_id '<告警ID>' --keyword 'kafka lag'
bk-cli monitor find --type metric --mode diagnostic --bk_biz_id '<业务ID>' --alert_id '<告警ID>' --table_id '<表ID>'
```

告警包含多个实体时，从 `entities[].entity_ref` 选定实体再传 `--entity_ref`。时间窗见 `alert.analysis_window.segments`，需要继续翻页时，将 `next_window_page` 传给 `--window_page`。每组默认返回最多 5 个候选，可用 `--candidate_limit` 调到 20。候选的 `templates` 默认只返回最相关的一条，需要更多时加 `--include_all_templates`。

诊断结果来自指标目录。用 `execute_range_query` 按分段时间窗执行选定模板，核对是否有数据点及序列是否属于选定实体。

除 `find` 给出的模板外，CLI 不会根据表名自动生成或改写 PromQL。需要固定查询口径时，可由 SRE 在 V2 Profile 中维护具名查询；指标含义和计算方式仍需由业务确认。
