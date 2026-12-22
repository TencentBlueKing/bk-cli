---
name: bk-cli-monitor
description: 当需要通过 `bk-cli monitor` 以用户权限查询蓝鲸观测数据或配置仪表盘、告警策略、采集、拨测和预计算规则时使用。覆盖业务空间、指标、日志、告警、事件、APM/Trace/Profiling、仪表盘、关联关系、告警配置、日志采集或日志提取状态。用户给出 bk_biz_id、告警 ID、索引集 ID、APM 应用、trace_id、指标表等标识，或要求判断某个观测工具能否执行时，优先使用本 skill。
---

# bk-cli monitor — 使用与排障

开始前读取 [共享使用规则](../bk-cli-shared/SKILL.md)。本 Skill 面向执行观测任务的 Agent；人工准备配置见 [Profile 初始化](../../docs/monitor.md)。资源标识必须来自用户已确认的 Profile 或当前账号可见目录，不猜测业务、表、索引集、应用或 Trace ID。


`bk-cli monitor` 面向研发、SRE 和自动化脚本，提供日志、指标、告警、调用链等观测数据的查询和配置入口。用户可以在终端完成排查，也可以把同样的命令交给脚本或 Agent 使用，无需为每种数据分别编写接口调用。

日常工作包括以下几类。

- **查问题**：检索错误日志、查看指标变化，从告警或单次调用继续查相关数据。
- **复用查询**：通过团队维护的 Profile 保存常用数据来源和查询参数，减少反复查找业务、索引集与应用名称。
- **变更配置**。按业务预检管理权限，预览目标和参数，得到明确确认后提交并回查。
- **接入自动化**：取得结构化 JSON 结果和明确的失败状态，供巡检脚本、排障工具或 Agent 处理。

> 使用前须具备包含 `monitor` 的构建、已登录的数据来源和对应资源权限。配置和预检均不替代执行时的服务端鉴权。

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

配置格式、模板及覆盖规则见 [Profile 使用与交付](references/profiles.md)。

## 2. 没有 Profile：先找资源，再查询

命令统一采用以下结构，日志位于 `monitor log`，不是独立的 `bk-cli log`：

```text
bk-cli monitor <模块> <工具> [参数]
```

下文用引号包住的 `<业务ID>`、`<索引集ID>` 等都是占位符，执行前替换为当前账号可见的真实值。不要直接照抄示例标识，也不要让 Agent 猜测资源 ID。

```bash
# 按名称查找业务空间
bk-cli monitor space search_spaces --space_name '<业务名称关键词>'

# 查看该业务的日志索引集
bk-cli monitor log list_index_sets --bk_biz_id '<业务ID>'

# 确认所选索引集有哪些可查询字段
bk-cli monitor log get_index_set_fields \
  --bk_biz_id '<业务ID>' --index_set_id '<索引集ID>'

# 开始检索
bk-cli monitor log search_logs \
  --bk_biz_id '<业务ID>' --index_set_id '<索引集ID>' \
  --query_string 'ERROR OR WARN' --since 15m --limit 20
```

只知道关键词时，可以用 `find` 一次查业务空间、指标、索引集、APM 应用和日志采集项。每类资源分别调用自己的接口和权限，某类无权或失败只写在该类结果的 `error` 里，不影响其他类；全部失败时命令按错误退出。空间结果已带好 `bk_biz_id`。不传关键词时，默认列出业务内的指标、索引集和 APM 应用。

```bash
# 不知道业务 ID：按名称找空间
bk-cli monitor find --type space --keyword '<业务名称关键词>'

# 在业务内按关键词找全部资源类型
bk-cli monitor find --bk_biz_id '<业务ID>' --keyword kafka

# 只找日志索引集和日志采集项，也可重复使用 --type
bk-cli monitor find --type index_set,log_collector --bk_biz_id '<业务ID>' --keyword kafka

# 如果日志采集项的 has_more 为 true，使用 continuation 给出的页码和每页条数
bk-cli monitor find --type log_collector --bk_biz_id '<业务ID>' --keyword kafka --page 2 --page_size 20
```

日志采集项只返回当前用户可查看的结果。需要详情时，将条目的 `next_tool.arguments` 交给 `bk-cli monitor collect get_log_collector`。出现多个候选时，应结合业务名称、数据来源和采集范围选择。已知正确标识时可以直接查询。

## 3. 典型排查场景

### 3.1 日志：从关键词定位到上下文

日志支持按索引集检索，也支持按已配置的场景检索。查询词、时间范围、返回条数和字段过滤都可以显式指定。

对于容器日志，要区分“选择哪些日志来源”和“筛选来源中的哪些记录”：

| 参数 | 用途 | 示例 |
| --- | --- | --- |
| `--scene` | 选择日志场景 | `--scene k8s`；场景须由目标服务支持 |
| `--where` | 按场景标签选择数据来源 | `--where 'cluster_id=<集群ID>'` |
| `--filter` | 对日志行做字段短语过滤 | `--filter '__ext.io_kubernetes_pod_namespace=checkout-prod'` |
| `--query_string` | 输入关键词或复杂查询表达式 | `--query_string 'ERROR OR WARN'` |

表中的集群、命名空间及字段名仅说明写法。实际场景和字段应从 `list_log_scenes`、`get_scene_log_fields` 或 `get_index_set_fields` 获取。多个 `--filter` 按 AND 组合，再与查询词组合；它们不是权限隔离规则。

用 `analyze_field --field_name '<字段名>' --since 15m` 查看字段分布。可以用 `--index_set_id` 指定索引集，或用 `--scene` 和可选的 `--where` 指定场景。场景模式用 `--query_string` 过滤日志行。

需要查看一条命中日志前后的内容时，先保存该记录，再查询上下文：

```bash
bk-cli monitor log search_logs \
  --bk_biz_id '<业务ID>' --index_set_id '<索引集ID>' \
  --query_string ERROR --since 15m --limit 1 > hit.json

bk-cli monitor log search_index_set_context \
  --bk_biz_id '<业务ID>' --from hit.json --size 5
```

`hit.json` 必须来自成功且有命中的检索结果，并保留原始定位字段；不能用模拟记录、猜测的时间戳或其他业务的记录替代。`--size 5` 是每个方向的条数限制，不是总返回条数。

**日志结果可能包含业务内容。** 保存文件时使用授权的位置，不把它提交到代码仓库或公开文档。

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

完整格式和边界见 [查询时间](references/time-inputs.md)。

## 5. 能力范围与命令发现

当前提供 **14 个业务模块、96 个查询和 42 个配置操作**。下表是命令覆盖范围，不表示每个工具在所有部署中都可用；实际可用性还取决于服务版本、数据接入和当前用户权限。

| 模块 | 命令数 | 能力范围 |
| --- | ---: | --- |
| `log` | 10 | 日志场景、索引集（含关键词查找）、字段、日志、上下文及聚类结果 |
| `metric` | 5 | 指标查找与 PromQL 模板、指标组、字段、PromQL 和 SQL 查询 |
| `alert` | 12 | 告警、详情、事件和关联观测数据 |
| `apm` | 26 | 应用、服务、Span、Trace、LLM 观测、性能剖析查询及主动采集计划管理 |
| `event` | 3 | 自定义事件和日志关键字事件 |
| `relation` | 2 | 资源关系的即时和时间段查询 |
| `space` | 2 | 业务空间和集群目录 |
| `dashboard` | 5 | 目录、详情、变量值，创建和更新仪表盘 |
| `alarm` | 18 | 告警策略、屏蔽、通知组、处理套餐和分派组的查询与配置 |
| `collect` | 20 | 日志采集、清洗、存储、自定义上报和索引集 |
| `collector` | 12 | 指标采集插件、配置、启停、重试及下发状态 |
| `uptime` | 12 | 拨测节点、任务配置、启停、下发和状态 |
| `recording` | 7 | 预计算规则查询、预览、保存、删除和下发 |
| `extract` | 4 | 日志提取范围及任务状态，不发起提取或下载 |

另外提供 `find`、`tools`、`permission`、`profile` 和 `status` 辅助命令，不计入上述业务命令。

不知道用哪个工具，或不确定参数时：

```bash
# 按业务和类别查看服务端工具目录
bk-cli monitor tools search --bk_biz_id '<业务ID>' --category log

# 从服务端读取某个工具的当前参数契约
bk-cli monitor tools schema --tool search_logs

# 查看本地命令参数、示例和所需权限
bk-cli monitor log search_logs --help
```

目录只展示当前 CLI 已支持且与服务端风险级别匹配的命令。每页最多 100 条，后续页用 `--page 2` 等参数获取。使用 `--capability mutation` 查看可配置项。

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

## 6. 权限与问题定位

### 有权限才可查询；缺权限时给出下一步

```bash
# 查看当前用户在业务下的日志权限状态
bk-cli monitor permission list --bk_biz_id '<业务ID>' --module log --missing_only

# 检查具体工具与索引集的权限，不读取日志正文
bk-cli monitor permission check --bk_biz_id '<业务ID>' \
  --tool get_index_set_fields --body '{"index_set_id":<索引集ID>}'

# 获取申请入口，不会自动提交申请
bk-cli monitor permission apply --bk_biz_id '<业务ID>' --tool search_logs \
  --body '{"target_type":"index_set","index_set_id":<索引集ID>}'
```

这里 JSON 中的索引集 ID 应替换为整数，不带引号。上述单工具 `permission check/apply` 需要服务端判定，不支持 `--dry-run`。

CLI 会根据服务端结果说明缺少哪类权限，并返回可用的申请链接。用户自行打开链接申请。`all_of` 下的权限需要全部满足，`any_of` 下满足任一项即可。具体工具的权限路径见帮助和服务端契约。

旧版业务权限 API 通过 `authorized` 和 `missing_permissions` 返回判定。CLI 核对 Schema、工具、Action 与业务后展示缺失项。SQL 使用 BkBase 结果表。`collect list_result_tables --scenario_id bkdata` 可以查带 ES 存储的表，结果可能包含关联空间的表。SQL 执行时会重新检查表归属。

### 根据错误类型处理，而不是盲目重试

| 提示 | 应当怎么做 |
| --- | --- |
| `needs_resource` | 补齐索引集、应用等具体资源；这不等于无权 |
| `permission_missing` / `permission_denied` | 查看权限诊断和服务端申请指引 |
| `resource_not_visible` / `resource_not_found` | 从当前账号可见目录重新核对资源，必要时联系维护者 |
| `resource_blocked` | 联系维护者核查资源元数据，不应反复申请更多权限 |
| `profile_context_mismatch` / `profile_business_mismatch` | Profile 与显式范围冲突，确认配置后再查 |
| `needs_component` / `needs_binding` | 用 `profile show` 查看配置，再明确选择 |
| `response_scope_mismatch` | 列表业务归属与请求不一致或无法确认，核对 Profile、业务选择和服务端接口 |
| `invalid_response` | 接口响应缺少约定结构，联系维护者核对接口契约 |
| `api_not_found` | 核对 stage、网关前台路径、后端映射和服务路由/版本 |
| `response_too_large` | 缩小查询范围或减少字段；仅发现事件来源时传 `--return_dimensions=false` |
| `invalid_arguments` | 请求参数或查询语句（如 PromQL / SQL）不符合服务端要求；按错误提示修正后重试 |
| `upstream_timeout` | 上游查询或服务处理超时；尝试缩小时间范围、增大步长或稍后重试，并保留请求 ID 排查 |
| `rate_limited` | 请求触发限流；降低查询频率或稍后重试，并保留请求 ID 排查 |
| `relation_route_unavailable` | 业务缺可用关联存储路由，联系平台管理员检查数据接入和路由 |
| `retry_later` | 服务端没有成功返回；不能据此断言权限拒绝，保留请求 ID 排查 |
| `permission_response_invalid` | 权限响应仍不一致或无法确定目标，保持停止状态，不绕过预检 |
| `auth_failed` | 在对应数据来源更新登录状态；不通过换账号或换来源掩盖错误 |

可用 `status` 检查当前状态，或先做离线检查：

```bash
bk-cli monitor status
bk-cli monitor status --offline
```

离线检查不会验证登录是否有效；`skipped` 表示未检查，`warn` 也不等于该项通过。带 `--profile` 的在线状态检查还会检查该配置的资源元数据。

## 7. 结果使用与产品边界

- **输出可供程序处理。** 命令返回结构化 JSON，包含成功状态和数据；错误带有错误码，适用时提供下一步命令。脚本应同时检查退出码及结果，不能只看是否输出了 JSON。
- **可先预览请求。** 在查询命令后加 `--dry-run`，检查实际业务、资源和时间范围，不发送查询；这不证明权限或查询表达式有效。带 `now` / `since` 的预览与执行会分别取时钟，精确复现时应固定两个时间边界。
- **空结果不是“没有故障”。** 它只表示本次范围与条件没有命中；CLI 不会自动扩大时间、换索引或切换数据来源。
- **明确区分查询和变更。** Profile 和自动探测只调用只读工具。配置变更需要单独确认。当前没有文件导出下载、即时 Profiling 采集或即时拨测入口。
- **不替代分析判断。** CLI 提供数据和可复用查询，不保证自动得出根因；指标口径、过滤条件和处置动作仍需结合业务确认。
- **不强制迁移。** 它可以与观测页面及已有 MCP 入口并行使用；共同遵守服务端权限，但不代表不同入口的登录状态和配置可直接互换。

建议从一个明确业务、一个短时间窗和一种数据开始，确认来源与结果后，再加入其他观测数据或自动化流程。

## 通用请求参数与输出

业务命令逐一调用对应的 HTTP API。GET 参数位于 query，标量数组按重复 key 发送，预览中统一展示在 `request.params`。POST 参数位于 JSON body。`--body` 接受业务参数对象、`@file` 或 stdin，用来替代具名参数和 `--since`、`--scene/--where/--filter`、`--from` 等便捷参数。查询命令会转换顶层时间，Profile 会补齐缺失字段、检查范围冲突，并将 `log.filters` 叠加到 `search_logs` 的日志行过滤。结构化参数按当前命令帮助传 JSON。

- `--stage` 选择网关 stage，默认 `prod`；context 选择部署，两者独立。
- `--header` 可重复，支持本次请求的租户和其他 header 覆盖；相同选项也用于权限与 Profile 预检的中间请求。认证规则和脱敏约定见共享 Skill。
- `--jq` 投影最终完整 envelope，包含显式 Profile 的来源信息，不在中间请求上执行。表达式语法错误在请求前失败；投影执行失败会保留完整原结果并返回非零，不重发查询。

```bash
bk-cli monitor log search_logs --profile checkout-prod --since 15m \
  --stage testing --header 'X-Example:probe' --jq '.data'

bk-cli monitor log search_logs --profile checkout-prod --since 15m \
  --dry-run --jq '{source:.profile.name,args:.request.body}'
```

Profile `check` 验证当前工具最终解析出的资源。只有元数据工具本身（如 `list_time_series_metrics`、`get_index_set_fields`）会做元数据检查，工具预设覆盖的表或索引按覆盖后的值检查；`execute_sql_query` 使用 BkBase 结果表，不能用时序分组接口验证，结果保持 `permission_only`。`permission_only` 表示没有完成该资源的元数据验证，不能写成资源已验证或 SQL 已执行。
