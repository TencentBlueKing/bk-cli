# 日志查询与上下文

从业务和索引集或场景入手。用 [资源发现](discovery.md) 查标识，用 [查询时间](time-inputs.md) 选择窗口。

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
