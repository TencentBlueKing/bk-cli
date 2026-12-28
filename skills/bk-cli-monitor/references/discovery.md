# 监控资源与工具发现

先确认业务范围、数据来源及可见资源。Profile 模板与多来源选择见 [Profile 使用与交付](profiles.md)。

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
