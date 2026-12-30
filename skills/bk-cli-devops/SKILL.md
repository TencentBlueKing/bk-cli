---
name: bk-cli-devops
description: 用 bk-cli devops 操作蓝盾流水线构建和制品，查 CodeCC 告警与统计，查找或触发工蜂 Stream 流水线。按 pipelineId、buildId、taskId、gongfengId、gitProjectId 或 yamlPath 定位命令。
---

# bk-cli devops — 蓝盾子系统

开始前必须先用 Read 读取[共享使用指引](../bk-cli-shared/SKILL.md)。使用内置指引时执行 `bk-cli skills read bk-cli-shared --raw`。

`bk-cli devops` 只做分组，使用 `bk-cli devops <subsystem> <action>`。保留上游参数大小写，例如 `projectId`、`buildNo` 和 `pageSize`。启动、停止或触发前先核对目标及参数。

| 子系统 | 任务 | 标识 |
| --- | --- | --- |
| `pipeline` | 构建、制品下载、按 view 查看流水线 | `projectId` 是蓝盾项目英文名，`pipelineId` 通常以 `p-` 开头，`buildId` 以 `b-` 开头 |
| `codecc` | 任务详情、告警明细及统计 | 按任务用 `taskId`，按流水线用 `pipelineId`，按工蜂治理项目用 `gongfengId` |
| `stream` | 工蜂项目的 YAML 流水线和手动触发 | `get_pipelines_list_info` 用数字 `gitProjectId`，其余命令用 `projectId=git_<工蜂项目ID>` |

## Pipeline

```bash
bk-cli devops pipeline get_build_list --projectId myproject --pipelineId p-abc123def456
bk-cli devops pipeline get_build_status --projectId myproject --buildId b-abc123def456
bk-cli devops pipeline get_build_start_info --projectId myproject --pipelineId p-abc123def456
bk-cli devops pipeline get_artifactory_list --projectId myproject --pipelineId p-abc123def456 --buildId b-abc123def456 --page 1 --pageSize 20
bk-cli devops pipeline get_artifactory_user_download_url --projectId myproject --artifactoryType PIPELINE --path /demo/pkg.tgz
bk-cli devops pipeline get_artifactory_third_party_download_url --projectId myproject --artifactoryType PIPELINE --path /demo/pkg.tgz --ttl 600
bk-cli devops pipeline get_view_pipelines --projectId myproject --viewId allPipeline --page 1 --pageSize 20
bk-cli devops pipeline start_build --dry-run --projectId myproject --pipelineId p-abc123def456
bk-cli devops pipeline stop_build --dry-run --projectId myproject --pipelineId p-abc123def456 --buildId b-abc123def456
```

- `get_build_list` 常和 `status`、`trigger`、`page`、`pageSize` 一起用。
- `get_view_pipelines` 用于按 view 查询流水线列表；如果用户提到 view、筛选流水线名、按创建人过滤，优先考虑它。
- `start_build` 支持 `--buildNo`，也支持通过 `--body` 传完整启动参数。未传 `--body` 时发送 `{}`。

## CodeCC

```bash
bk-cli devops codecc get_task_detail --taskId 123456789
bk-cli devops codecc get_defect_detail_by_task_id --taskId 123456789 --pageNum 1 --pageSize 20
bk-cli devops codecc get_gf_defect_detail_by_task_id --taskId 123456789 --dimension SECURITY
bk-cli devops codecc get_pipeline_defect_detail --pipelineId p-abc123def456 --dimension STANDARD
bk-cli devops codecc get_gf_defect_detail --gongfengId 12345 --toolName COVERITY
bk-cli devops codecc get_pipeline_defect_statistic --pipelineId p-abc123def456 --dimension SECURITY
bk-cli devops codecc get_gf_defect_statistic --gongfengId 12345
bk-cli devops codecc get_gf_defect_statistic_by_task_id --taskId 123456789
bk-cli devops codecc get_defect_statistic_by_task_id --taskId 123456789
```

- `toolName` 和 `dimension` 常一起出现；如果用户明确给了工具名，直接透传。
- 多数明细接口支持 `buildId`，未传时默认按最新构建取数。
- `pageNum` / `pageSize` 是 CodeCC 这组接口常见分页参数，不要误写成 `page`。

## Stream

```bash
bk-cli devops stream get_pipelines_list_info --gitProjectId 12345
bk-cli devops stream get_name2pipeline_info --projectId git_12345 --yamlPath .ci/demo.yml
bk-cli devops stream get_pipelines_manual_trigger_info --projectId git_12345 --pipelineId p-abc123def456 --branchName main
bk-cli devops stream trigger --dry-run --projectId git_12345 --pipelineId p-abc123def456 --body '{"path":".ci/demo.yml","branch":"main","projectId":"git_12345","customCommitMsg":"manual trigger"}'
```

- `gitProjectId` 和 `projectId=git_<id>` 很容易混淆，先按 action 分清参数名再生成命令。
- `yamlPath` 通常是 `.ci/*.yml` 或 `.ci/*.yaml`。
- `trigger` 的 `--body` 必填，须提供符合上游触发契约的完整 JSON；如果用户只给了零散字段，不要擅自脑补缺失字段。
