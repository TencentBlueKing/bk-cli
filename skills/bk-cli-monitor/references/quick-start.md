# 监控 Profile 查询示例

先确认运行版本包含 `monitor`，并为选定数据来源登录。样例名称须换成团队实际交付的值。

## 1. 快速开始：优先使用团队 Profile

Profile 是一份有名字的观测配置。SRE 提前确认业务、日志来源、指标表和 APM 应用，使用者选择名称即可，不必每次手工填写这些标识。

假设团队提供了 `team-profiles.yaml`，其中有名为 `checkout-prod` 的 Profile：

```bash
# 指定本次终端使用的观测配置文件
export BK_CLI_MONITOR_PROFILE_FILE=./team-profiles.yaml

# 看有哪些配置，再确认目标业务和数据来源
bk-cli monitor profile list
bk-cli monitor profile show --profile checkout-prod

# 查询最近 15 分钟的错误日志，最多返回 20 条
bk-cli monitor log search_logs --profile checkout-prod \
  --query_string 'ERROR OR WARN' --since 15m --limit 20
```

文件名和 Profile 名称都是示例，以团队实际交付为准。也可以在单次命令中使用 `--profile_file ./team-profiles.yaml`，不设置环境变量。

首次使用或配置更新后，可运行以下检查：

```bash
bk-cli monitor profile check --profile checkout-prod
```

它检查工具契约、权限和资源元数据，不读取日志正文，也不证明每条查询表达式都有效。普通查询不需要每次先检查；真正执行时，服务端仍会重新鉴权。

### 一个业务有多个组件或数据来源怎么办？

V2 Profile 可以分别配置后端、Worker 等组件，并把日志、指标和 Trace 指向各自的数据来源。同类指标还可以命名为 `traffic`、`latency` 等查询绑定。

```bash
# 示例 V2 文件由团队另行提供；先查看 backend 组件的配置
bk-cli monitor profile show --profile_file ./multi-source-profiles.yaml \
  --profile game-production --component backend

# 执行该组件预设的 traffic 指标查询
bk-cli monitor metric execute_range_query \
  --profile_file ./multi-source-profiles.yaml \
  --profile game-production --component backend --binding traffic --since 1h
```

- 有多个组件时，明确指定 `--component`；同一模块有多个绑定时，明确指定 `--binding`。
- 缺少配置或选择有歧义时会停止，不自动切换业务或数据来源。
- Profile **不是凭据，也不是授权**。共享配置文件不代表共享访问权限，更不能共享凭据目录。

配置格式、模板及覆盖规则见 [Profile 使用与交付](profiles.md)。

## 4. 时间范围：优先使用相对时间或可读日期

常用写法：

| 输入 | 含义 |
| --- | --- |
| `--since 15m` | 从本次执行时刻向前查询 15 分钟 |
| `--since 1h30m` | 最近 90 分钟 |
| `--start_time 'yesterday 10:00' --end_time 'yesterday 11:00'` | 昨天 10 点到 11 点 |
| `--start_time today --end_time now` | 今天零点到本次执行时刻 |
| 带 `Z` 或 `+08:00` 的 RFC3339 时间 | 明确时区偏移的绝对时刻 |

例如，按昨天的固定时段查询日志：

```bash
bk-cli monitor log search_logs \
  --bk_biz_id '<业务ID>' --index_set_id '<索引集ID>' \
  --start_time 'yesterday 10:00' --end_time 'yesterday 11:00' --limit 20
```

- 无时区偏移的日期默认按 **Asia/Shanghai（北京时间）** 解释，可用 `--timezone UTC` 等名称覆盖。
- `--since` 与具名起止时间二选一；提供 `--body` 时时间以 body 为准，`--since` 不改写 body。
- `--since` 最大 24 小时，日志单次窗口也不超过 24 小时；其他查询还受服务端保留期和查询限制约束。
- 裸整数按各工具声明的时间单位解释。主动采集历史查询（`search_active_profiling_executions` 和 `search_active_profiling_host_executions`）沿用服务端规则，小于 10¹² 的值按秒处理，其余按毫秒处理。也可以用 `s` 或 `ms` 后缀明确输入单位。
- 资源关联批次中的嵌套时间、日志上下文定位字段不适用上述自动转换规则。

完整格式和边界见 [查询时间](time-inputs.md)。
