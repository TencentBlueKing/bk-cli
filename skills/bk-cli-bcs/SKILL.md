---
name: bk-cli-bcs
description: 当需要通过 `bk-cli bcs` 调用 BCS API 时使用；当前主要覆盖 `bk-cli bcs cluster_manager` 下的集群、节点、节点组、节点模板、任务、模板配置和虚拟集群配额操作。
---

# bk-cli bcs

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

当前可用命令层级：

```text
bk-cli bcs cluster_manager <action>
```

如果用户要操作其他 BCS 模块，先运行 `bk-cli bcs -h` 查看是否已有对应 subsystem。

## Action 清单

`cluster_manager` 当前包含：

- 集群：`create_cluster`、`import_cluster`、`update_cluster`
- 弹性伸缩：`update_auto_scaling_option`、`update_auto_scaling_status`
- 节点：`delete_nodes_from_cluster`、`batch_delete_nodes_from_cluster`、`add_nodes_to_cluster_v2`、`add_subnet_to_cluster`、`update_node_annotations`、`check_node_in_cluster`、`cordon_node`、`drain_node`、`check_drain_node`、`update_node_labels`、`update_node_taints`、`un_cordon_node`
- 节点组：`create_node_group`、`update_node_group`、`disable_node_group_auto_scale`、`enable_node_group_auto_scale`、`update_group_min_max_size`、`update_group_desired_node`、`update_group_desired_size`、`clean_nodes_in_group`、`clean_nodes_in_group_v2`
- 节点模板：`create_node_template`、`update_node_template`、`trans_node_group_to_node_template`
- 任务与配置：`retry_task`、`skip_task`、`create_template_config`、`delete_template_config`、`update_virtual_cluster_quota`

## 调用步骤

先找 action，再读用法、示例和 flags。帮助提示有请求体 Schema 时，追加 `--body-schema` 查看完整结构。这些帮助命令不会执行请求。

```bash
bk-cli bcs cluster_manager -h
bk-cli bcs cluster_manager create_cluster -h
bk-cli bcs cluster_manager create_cluster -h --body-schema
```

- 路径和查询参数使用原名，包括 DELETE 的查询参数，例如 `--clusterID`、`--nodeGroupID`、`--nodes`、`--isForce=true`。
- 复杂请求体按示例用 `--body '<json>'` 或 `--body @file` 传入，不要猜字段。首次执行或写操作先用 `--dry-run` 核对 `request.url`、`request.params`、`request.body` 和 `request.headers`。
- 更新集群、下架节点、创建节点组、回收节点前看[操作示例](references/examples.md)。

## 排障

- `missing_param`：检查是否缺少必填 flag，例如 `--clusterID`、`--nodeGroupID`、`--projectID`、`--body`。
- `required parameter --body is missing`：先运行该 action 的 `-h`，按 `Examples` 补 `--body '<json>'`。
- body JSON 解析失败：把 JSON 压成一行，或用脚本生成合法 JSON 后再传给 `--body`。
