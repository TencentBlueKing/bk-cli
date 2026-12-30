---
name: bk-cli-nodeman
description: 用 bk-cli nodeman 安装、管理 Agent 或 Proxy，查询节点管理任务的执行详情。
---

# bk-cli nodeman — 节点管理

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

## 提交 install_job

先核对业务、主机、操作类型和授权。以下示例使用合成主机信息预览。安装示例中的密码为占位值，实际提交用受保护的完整 JSON 文件 `--body @job.json` 或标准输入。不要在命令、预览或日志中展示真实密码。

```bash
bk-cli nodeman install_job --dry-run --body '{"job_type":"UPGRADE_AGENT","hosts":[{"bk_biz_id":2,"bk_cloud_id":0,"inner_ip":"192.0.2.10","os_type":"LINUX"}]}'
bk-cli nodeman install_job --dry-run --body '{"job_type":"INSTALL_AGENT","hosts":[{"bk_biz_id":2,"bk_cloud_id":0,"os_type":"LINUX","inner_ip":"10.0.0.1","auth_type":"PASSWORD","account":"root","password":"xxx","port":22}]}'
```

- 创建安装类任务（安装/重装/卸载/升级 Agent/Proxy）
- payload 较复杂，必须通过 `--body` 提供完整 JSON
- 支持的 `job_type`：INSTALL_AGENT、INSTALL_PROXY、REINSTALL_AGENT、REINSTALL_PROXY、REPLACE_PROXY、UNINSTALL_AGENT、UNINSTALL_PROXY、UPGRADE_AGENT、UPGRADE_PROXY、RELOAD_AGENT、RELOAD_PROXY
- 调用路径：`POST /api/job/install/`

## 查询 get_job_details

提交后从返回值取 `job_id`，再确认各主机的执行结果。

```bash
bk-cli nodeman get_job_details --job_id 123
bk-cli nodeman get_job_details --job_id 123 --page 1 --pagesize 50
```

- 查询任务执行详情
- 默认 `pagesize=-1`（返回全部）
- 调用路径：`POST /api/job/{job_id}/details/`
