---
name: bk-cli-job
description: 用 bk-cli job 执行脚本、分发文件或配置，查询作业实例状态与单机日志。
---

# bk-cli job — 作业平台

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

执行前先用 `--dry-run` 核对业务、账号、目标主机和内容。提交后用返回的 `job_instance_id` 查状态，再按步骤和主机查日志。未覆盖的接口或完全自定义请求可用 `bk-cli api`。

## 查询状态与日志

### `get_job_instance_status`

```bash
bk-cli job get_job_instance_status --bk_biz_id 2 --job_instance_id 100
bk-cli job get_job_instance_status --bk_biz_id 2 --job_instance_id 100 --return_ip_result
```

- 查询作业实例执行状态
- 调用路径：`GET /api/v3/get_job_instance_status`

### `get_job_instance_ip_log`

```bash
bk-cli job get_job_instance_ip_log --bk_biz_id 2 --job_instance_id 100 --step_instance_id 200 --bk_cloud_id 0 --ip 10.0.0.1
```

- 查询某台主机的作业执行日志
- 调用路径：`GET /api/v3/get_job_instance_ip_log`

## 执行脚本或分发文件

### `fast_execute_script`

```bash
bk-cli job fast_execute_script --bk_biz_id 2 --script_content "echo hello" --script_language shell --account_alias root --target_server '{"host_id_list":[1]}'
bk-cli job fast_execute_script --bk_biz_id 2 --script_file ./script.sh --script_language shell --account_alias root --target_server '{"host_id_list":[1]}'
bk-cli job fast_execute_script --body '{"bk_biz_id":2,"target_server":{"host_id_list":[1]},"script_language":1,"script_content":"ZWNobyBoZWxsbw=="}'
```

- 快速执行脚本，`script_content` / `script_file` 必须二选一；未显式提供 `--body` 时至少提供其中一个
- 通过参数或文件提供的脚本内容与 `script_param` 都会在发送前做 Base64 编码
- `script_language` 支持：shell、bat、perl、python、powershell
- 未显式提供 `--body` 时，`target_server` 必须通过 `--target_server` 传入 JSON 对象
- 显式提供 `--body` 时，需传完整请求体，包括已用 Base64 编码的脚本内容。不会与其他 flag 做局部合并
- 调用路径：`POST /api/v3/fast_execute_script`

### `fast_transfer_file`

两种分发命令都通过 `--body` 传完整 JSON，可直接输入或用 `@文件路径` 读取。请求体包含 `bk_biz_id`、`file_target_path` 与 `target_server`。业务范围示例为 `bk_scope_type=biz`、`bk_scope_id="2"`、`bk_biz_id=2`。文件分发另填 `file_source_list`，配置分发另填 `file_list`。

```bash
bk-cli job fast_transfer_file --dry-run --body '{"bk_biz_id":2,"file_source_list":[{"files":["/tmp/demo.txt"],"account_alias":"root","host_id":1}],"file_target_path":"/tmp","target_server":{"host_id_list":[2]}}'
```

- 快速分发文件，payload 较复杂，必须通过 `--body` 提供完整 JSON
- 调用路径：`POST /api/v3/fast_transfer_file`

### `push_config_file`

```bash
bk-cli job push_config_file --dry-run --body '{"bk_biz_id":2,"file_list":[{"file_name":"app.conf","content":"aGVsbG8="}],"file_target_path":"/tmp/demo","target_server":{"host_id_list":[2]}}'
```

- 分发本地配置文件，`file_list` 每项包含 `file_name` 和 Base64 编码的 `content`
- 调用路径：`POST /api/v3/push_config_file`
