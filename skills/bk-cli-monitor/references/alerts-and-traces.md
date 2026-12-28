# 告警关联与调用链查询

在同一业务内继续查关联数据。用告警目标和发生时间定位日志，用 Span 查询返回的 Trace ID 查调用链。

### 3.3 告警：从告警详情继续查关联日志

告警列表和 TopN 查询限定在最终选择的业务中。列表返回的告警必须属于同一业务；归属不一致或无法确认时，CLI 会拒绝输出结果。后续详情使用该业务列表返回的告警 ID，不根据返回内容自动切换业务。

```bash
# 最近一小时仍处于异常状态的告警
bk-cli monitor alert list_alerts \
  --bk_biz_id '<业务ID>' --status ABNORMAL --since 1h

# 查看一条告警的详情
bk-cli monitor alert get_alert_info \
  --bk_biz_id '<业务ID>' --id '<告警ID>'

# 获取该告警关联的日志查询目标
bk-cli monitor alert get_alert_log_relations \
  --bk_biz_id '<业务ID>' --alert_id '<告警ID>'
```

关联查询返回的是日志目标和索引信息，不是日志正文。继续使用日志命令，并结合告警发生时间缩小查询范围。

### 3.4 调用链：从一次调用查看完整 Trace

APM（应用性能监控）提供应用、服务、Span、Trace 和性能剖析查询。Span 是一次调用记录，Trace 是由多个 Span 组成的调用链。

```bash
# 查看当前业务的 APM 应用
bk-cli monitor apm list_apm_applications --bk_biz_id '<业务ID>'

# 检索某个应用最近 15 分钟的调用记录
bk-cli monitor apm search_spans \
  --bk_biz_id '<业务ID>' --app_name '<应用名称>' --since 15m --limit 20

# 使用查询返回的 trace_id 查看调用链
bk-cli monitor apm get_trace_detail \
  --bk_biz_id '<业务ID>' --app_name '<应用名称>' --trace_id '<Trace ID>'
```

应用内检索不会自动限定到某个服务。需要服务级过滤时，应使用该工具支持的过滤条件，或使用团队已验证的 V2 工具预设；不能假定所有 APM 工具都接受同一个服务参数。
