---
name: bk-cli-paas
description: 当需要通过 `bk-cli paas` 查询蓝鲸 PaaS 应用、模块、部署、日志、进程、环境变量、增强服务方案与模块构建配置，创建云原生应用或模块，或触发支持多模块的部署动作时使用。
---

# bk-cli paas — 应用部署与配置

开始前先读 [共享使用指引](../bk-cli-shared/SKILL.md)。只通过 CLI 读取内置指引时，执行 `bk-cli skills read bk-cli-shared --raw`。

已有部署任务时，查看 `bk-cli paas get_deployment_result -h` 获取部署 ID 来源，按 `Skills` 中的命令读取部署参考。

## 选择命令

| 任务 | 推荐顺序 | 按需读取 |
| --- | --- | --- |
| 定位应用和模块 | `get_minimal_app_list` → `get_app_info` → `list_app_modules` | [应用和部署](references/applications-and-deployments.md) |
| 创建应用或模块 | `create_cloud_native_app` 或 `create_module`，创建模块前核对应用类型 `cloud_native` | [创建示例](references/applications-and-deployments.md#create_module) |
| 部署并核对结果 | `get_repo_branches` 取得 `name` / `type` / `revision` → `deploy_with_module` → `get_deployment_result`。用 `get_deployments_list` 查历史任务，用 `streams_history_events` 查日志流 | [部署示例](references/applications-and-deployments.md#deploy_with_module) |
| 查运行环境、进程与日志 | `module_env_released_info`、`module_env_released_state`、`list_processes`、`search_standard_log_with_post` | [运行态查询](references/applications-and-deployments.md#list_processes) |
| 环境变量 | `list_config_vars`、`get_config_var`、`set_config_var_value` | [变量作用域与输入](references/config-vars.md) |
| 增强服务 | `list_module_services` → `list_service_possible_plans` → `bind_service`。用 `get_service_instance_by_module` 查绑定，用 `unbind_service` 解绑 | [服务方案及绑定](references/services.md) |
| 构建配置 | `get_module_build_config` 取原配置 → `list_module_bp_runtimes` 选择同一基础镜像下的工具 → `update_module_build_config` 整体提交 | [构建配置与覆盖规则](references/build-config.md) |

通过 CLI 读取参考时，在 `bk-cli skills read bk-cli-paas/references/applications-and-deployments.md --raw` 中换用表内对应的文件名。

## 输入与写入约定

- 这些接口要求应用认证、用户认证及接口资源权限。确认 context 的凭据和授权都覆盖目标应用与接口。
- 应用 ID 为 PaaS `app_code`，部分接口按上游命名为 `code`。模块名使用 `module` 或 `module_name`，默认值通常为 `default`。多模块应用应先确认选择。
- 环境参数按接口使用 `env` 或 `environment`。写操作默认先用 `stag`，除非用户明确要求 `prod`。注意更新环境变量等命令可能作用于多个环境。
- 复杂输入用 `--body '<json>'`，通过 `bk-cli paas <action> -h --body-schema` 查看完整结构。写入前用 `--dry-run` 核对应用、模块、环境和提交字段。
- 构建配置整体覆盖。保留未修改的字段，尤其是 `use_bk_ci_pipeline`，并确认是否需要重新部署。增强服务绑定前先区分 `static_plans` 与 `env_specific_plans`，从对应列表选择方案。
