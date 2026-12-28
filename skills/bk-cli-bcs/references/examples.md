# 集群、节点与节点组操作示例

以下均为预览，执行前确认集群、节点范围及影响。特别注意 `terminate` 和强制删除参数。

更新集群：

```bash
bk-cli bcs cluster_manager update_cluster --dry-run \
  --clusterID BCS-K8S-12345 \
  --body '{"clusterID":"BCS-K8S-12345"}'
```

下架集群节点：

```bash
bk-cli bcs cluster_manager delete_nodes_from_cluster --dry-run \
  --clusterID BCS-K8S-12345 \
  --nodes 10.0.0.1,10.0.0.2 \
  --deleteMode terminate \
  --isForce=true \
  --operator admin
```

创建节点组：

```bash
bk-cli bcs cluster_manager create_node_group -h
bk-cli bcs cluster_manager create_node_group -h --body-schema

bk-cli bcs cluster_manager create_node_group --dry-run \
  --body '{"name":"node-group","clusterID":"BCS-K8S-12345","region":"ap-guangzhou","autoScaling":{"vpcID":"vpc-id","zones":["ap-guangzhou-1"],"maxSize":1},"launchTemplate":{"CPU":1,"GPU":0,"Mem":1},"creator":"admin","nodeOS":"linux"}'
```

回收节点组节点 V2：

```bash
bk-cli bcs cluster_manager clean_nodes_in_group_v2 --dry-run \
  --nodeGroupID node-group-id \
  --clusterID BCS-K8S-12345 \
  --nodes 10.0.0.1,10.0.0.2 \
  --operator admin
```
