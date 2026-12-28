# PaaS 应用、模块、部署与运行态

创建和部署前先核对应用类型、模块、环境和版本。预览接口请求后再决定是否提交。

#### `get_minimal_app_list`

```bash
bk-cli paas get_minimal_app_list
bk-cli paas get_minimal_app_list --app_status normal --source_origin 1
```

- 获取当前用户有权限的 App 简明信息列表。
- 调用路径：`GET /bkapps/applications/lists/minimal`
- 常看字段：`results[].application.code`、`results[].application.name`。

#### `get_app_info`

```bash
bk-cli paas get_app_info --app_code bk-demo
```

- 查看应用信息。写操作前先调用一次确认 `app_code`，创建模块前确认 `application.type` 为 `cloud_native`。
- 调用路径：`GET /bkapps/applications/{app_code}/`
- 常看字段：`application.type`、`application.language`、`application.modules`、`application.last_deployed_date`。

#### `list_app_modules`

```bash
bk-cli paas list_app_modules --app_code bk-demo
bk-cli paas list_app_modules --app_code bk-demo --source_origin 1
```

- 查看应用下所有模块。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/`
- 多模块应用先确认用 `default` 还是其他模块；`is_default=true` 表示默认模块。

#### `get_repo_branches`

```bash
bk-cli paas get_repo_branches --app_code bk-demo
bk-cli paas get_repo_branches --app_code bk-demo --module default
```

- 获取应用模块的代码仓库分支信息。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/repo/branches/`
- 返回中 `results[].name` 对应部署 body 的 `version_name`，`results[].type` 对应 `version_type`，`results[].revision` 可填入 `revision`。
- 纯镜像应用没有仓库；遇到仓库相关错误时改走镜像部署路径，不要反复重试该接口。

#### `get_deployments_list`

```bash
bk-cli paas get_deployments_list --app_code bk-demo
bk-cli paas get_deployments_list --app_code bk-demo --environment prod --limit 12 --offset 0
```

- 获取应用模块部署历史，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/deployments/lists/`
- 可选 query：`environment`、`operator`、`limit`、`offset`。
- 返回中 `results[].id` 或 `results[].deployment_id` 可作为 `streams_history_events` 的 `channel_id`。

#### `streams_history_events`

```bash
bk-cli paas streams_history_events --channel_id 22d0e9c8-9cfc-45a5-b5a8-718137c515db
bk-cli paas streams_history_events --channel_id 22d0e9c8-9cfc-45a5-b5a8-718137c515db --last_event_id 10
```

- 获取部署日志流，`channel_id` 通常就是部署任务 ID。
- 调用路径：`GET /streams/{channel_id}/history_events`
- 有频控，约每用户 60 秒 10 次；不要 tight loop。

#### `list_processes`

```bash
bk-cli paas list_processes --app_code bk-demo --env stag
bk-cli paas list_processes --app_code bk-demo --module default --env prod --release_id 123
```

- 获取应用环境所有进程与实例信息。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/envs/{env}/processes/list/`
- 常看字段：replica、实例 `Running` / `ready`、重启次数。

#### `module_env_released_info`

```bash
bk-cli paas module_env_released_info \
  --code bk-demo \
  --environment prod
```

- 查询应用模块环境部署信息，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{code}/modules/{module_name}/envs/{environment}/released_info/`

#### `module_env_released_state`

```bash
bk-cli paas module_env_released_state \
  --code bk-demo \
  --environment prod
```

- 查询应用模块环境部署状态，比 `module_env_released_info` 多 `is_offlined`、默认访问入口等信息。
- 调用路径：`GET /bkapps/applications/{code}/modules/{module_name}/envs/{environment}/released_state/`
- 常看字段：`is_offlined`、`exposed_link.url`、`default_access_entrance.url`。从未发布过时上游可能返回 `APP_NOT_RELEASED`。

#### `search_standard_log_with_post`

```bash
bk-cli paas search_standard_log_with_post \
  --app_code bk-demo \
  --body '{"query":{"query_string":"","terms":{"environment":["stag"]}}}'

bk-cli paas search_standard_log_with_post \
  --app_code bk-demo \
  --module default \
  --time_range customized \
  --start_time '2026-08-24 10:00:00' \
  --end_time '2026-08-24 11:00:00' \
  --body '{"query":{"query_string":"error","terms":{"environment":["prod"],"process_id":["web"]}}}'
```

- 查询应用标准输出日志，默认模块为 `default`，默认查询最近 `1h`。
- 调用路径：`POST /bkapps/applications/{app_code}/modules/{module}/log/standard_output/list/`
- 可选 query：`time_range`、`start_time`、`end_time`、`limit`、`scroll_id`。
- 过滤环境和进程时放在 body 的 `query.terms` 中，例如 `environment` 或 `process_id`。

#### `create_module`

```bash
bk-cli paas create_module \
  --app_code bk-demo \
  --body '{"name":"api","source_config":{"source_init_template":"dj2_with_auth","source_origin":2},"bkapp_spec":{"build_config":{"build_method":"buildpack"}}}'
```

- 为云原生应用创建模块。调用前先用 `get_app_info` 确认应用类型为 `cloud_native`。
- 调用路径：`POST /bkapps/applications/{app_code}/modules/`
- 请求体必填字段：`name`、`source_config`、`bkapp_spec`；常见 buildpack 场景还需在 `bkapp_spec.build_config.build_method` 填 `buildpack`。完整结构见 `bk-cli paas create_module -h --body-schema`。

#### `get_deployment_result`

```bash
bk-cli paas get_deployment_result \
  --app_code bk-demo \
  --deployment_id 12345
```

- 查询部署任务结果，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/deployments/{deployment_id}/result/`

#### `deploy_with_module`

```bash
bk-cli paas deploy_with_module \
  --app_code bk-demo \
  --env prod \
  --body '{"revision":"{commit_id}","version_type":"branch","version_name":"master"}'
```

- 触发支持多模块的 App 部署，默认模块为 `default`。
- 调用路径：`POST /bkapps/applications/{app_code}/modules/{module}/envs/{env}/deployments/`
- 请求体字段：`revision` 为源码仓库版本号，可选；`version_name` 为 branch 或 tag 名称，必填；`version_type` 为版本类型，必填，svn 支持 `trunk`/`tag`，git 支持 `branch`。

#### `create_cloud_native_app`

```bash
bk-cli paas create_cloud_native_app \
  --body '{"code":"bk-demo","name":"bk-demo","source_config":{"source_origin":1,"source_repo_url":"https://github.com/octocat/helloWorld.git","source_repo_auth_info":{},"source_dir":"","source_init_template":"docker"},"bkapp_spec":{"build_config":{"build_method":"dockerfile","dockerfile_path":"Dockerfile"}}}'
```

- 创建云原生应用。
- 调用路径：`POST /bkapps/cloud-native/`
- 请求体根字段：`code`、`name`、`source_config`、`bkapp_spec` 必填；`app_tenant_mode`、`auth_code`、`is_plugin_app`、`advanced_options` 按需传入。
- `source_config.source_origin` 表示源码来源，常见值：`1` 为已授权代码仓库；`6` 对应上游 `SourceOrigin.CNATIVE_IMAGE`，表示仅托管镜像的云原生应用。
- `bkapp_spec.build_config.build_method` 支持 `buildpack`、`dockerfile`、`custom_image`；`dockerfile` 场景通常需要 `dockerfile_path`，`custom_image` 场景需要 `image_repository` 且通常需要 `processes`。
