# CMDB 主机转移与删除

先核对业务、主机 ID、目标模块及当前 context。用 `--dry-run` 检查请求，确认目标与范围后再提交。

### 主机转移与删除

#### `transfer_host_module`

```text
bk-cli cmdb transfer_host_module --bk_biz_id <id> --bk_host_ids 1,2 --bk_module_ids 20,30 [--is_increment]
```

- 业务内主机转模块
- 调用路径：`POST /api/v3/open/hosts/modules`

#### `transfer_host_across_biz`

```text
bk-cli cmdb transfer_host_across_biz --src_bk_biz_id <id> --dst_bk_biz_id <id> --bk_host_ids 1,2 --bk_module_id 20
```

- 跨业务转主机
- 调用路径：`POST /api/v3/open/hosts/modules/across/biz`

#### `transfer_host_to_idle_module`

```text
bk-cli cmdb transfer_host_to_idle_module --bk_biz_id <id> --bk_host_ids 1,2
```

- 调用路径：`POST /api/v3/open/hosts/modules/idle`

#### `transfer_host_to_fault_module`

```text
bk-cli cmdb transfer_host_to_fault_module --bk_biz_id <id> --bk_host_ids 1,2
```

- 调用路径：`POST /api/v3/open/hosts/modules/fault`

#### `transfer_host_to_recycle_module`

```text
bk-cli cmdb transfer_host_to_recycle_module --bk_biz_id <id> --bk_host_ids 1,2
```

- 调用路径：`POST /api/v3/open/hosts/modules/recycle`

#### `transfer_host_to_resource_pool`

```text
bk-cli cmdb transfer_host_to_resource_pool --bk_biz_id <id> --bk_host_ids 1,2 [--bk_module_id 50]
```

- 上交主机到资源池
- 调用路径：`POST /api/v3/open/hosts/modules/resource`

#### `delete_host`

```bash
bk-cli cmdb delete_host --bk_host_ids 100,200
```

- 删除资源池中的主机
- 调用路径：`DELETE /api/v3/open/hosts/batch`
- 请求会按接口要求发送 `bk_host_id` 的逗号分隔字符串，例如 `100,200`

## 例子

```bash
# 先看 dry-run
bk-cli cmdb search_set --bk_biz_id 2 --bk_set_name web --dry-run

# 批量变更前，确认 ok 和 data.pagination.complete 均为 true
bk-cli cmdb list_biz_hosts_all --bk_biz_id 2 --page_limit 200

# 只查指定云区域和 IP 的主机
bk-cli cmdb list_biz_hosts --bk_biz_id 2 --host_ips 0:10.0.0.1,27:10.0.0.2

# 把主机批量转到指定模块
bk-cli cmdb transfer_host_module \
  --bk_biz_id 2 \
  --bk_host_ids 1,2 \
  --bk_module_ids 20,30
```
