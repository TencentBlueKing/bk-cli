---
name: bk-cli-cmdb
description: 当需要通过 `bk-cli cmdb` 使用 CMDB 相关系统子命令，或在 `cmdb` 子命令与 `bk-cli api bk-cmdb ...` 之间做选择时使用。尤其适合查询业务、拓扑、主机关系、主机转移，或排查 CMDB open API 请求构造是否正确的场景。
---

# bk-cli cmdb — 查询拓扑与管理主机

开始前先读 [共享使用指引](../bk-cli-shared/SKILL.md)。只通过 CLI 读取内置指引时，执行 `bk-cli skills read bk-cli-shared --raw`。

## 推荐工作流

1. 先确认 context 和业务。用 `search_business` 查业务，用 `get_biz_internal_module` 查内置模块。
2. 优先使用现有系统子命令。首次执行或排障时，用 `--dry-run` 核对最终 URL、headers 和 body。需要完全自定义 query/body，或未覆盖目标接口时，再用 `bk-cli api bk-cmdb ...`。
3. 创建、转移或删除前，确认用户要操作的业务、主机及目标模块。先预览请求，确认目标与范围后再执行。

| 任务 | 命令 | 按需读取 |
| --- | --- | --- |
| 业务、集群与模块 | `search_business`、`get_biz_internal_module`、`search_set`、`create_set`、`search_module`、`create_module` | [查询命令](references/queries.md) |
| 主机、拓扑及资源池 | `list_biz_hosts_all`、`list_biz_hosts`、`list_hosts_without_biz`、`find_host_biz_relations`、`list_biz_hosts_topo`、`list_resource_pool_hosts` | [查询命令](references/queries.md#主机查询) |
| 转移或删除主机 | `transfer_host_module`、`transfer_host_across_biz`、`transfer_host_to_idle_module`、`transfer_host_to_fault_module`、`transfer_host_to_recycle_module`、`transfer_host_to_resource_pool`、`delete_host` | [主机转移与删除](references/host-changes.md) |

通过 CLI 读取参考时，在 `bk-cli skills read bk-cli-cmdb/references/queries.md --raw` 中换用表内对应的文件名。

## 输入约定

- 多数命令支持 `--stage`、`--header`、`--body`。`list_biz_hosts_all` 聚合分页结果，且不暴露 `--body`。其他命令显式传入 `--body '<json>'` 时，直接使用该 JSON。
- 列表 flag 使用 CSV，例如 `--bk_biz_ids 1,2,3`、`--bk_host_ids 100,200`、`--bk_module_ids 20,30`、`--fields bk_host_id,bk_host_innerip`。
- `--host_ips` 接受 `10.0.0.1,27:10.0.0.2`。格式为 `ip` 或 `cloud_id:ip`，未写前缀时 `cloud_id=0`，任一非法项都会报错。
- 通常需要满足应用和用户认证。`access_token` 可用于构造认证头，服务端仍校验身份和接口授权。

新增命令时在相应参考文件补齐用法，并同步此处的入口。
