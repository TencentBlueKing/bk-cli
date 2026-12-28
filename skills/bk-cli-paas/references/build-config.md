# PaaS 模块构建配置

构建配置按整体替换。先读原配置，再预览完整变更。

#### `get_module_build_config`

```bash
bk-cli paas get_module_build_config --app_code bk-demo --module default
bk-cli paas get_module_build_config --app_code bk-demo --module default --jq '.data' > build_config.json
```

- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/build_config/`。
- 修改前先保存当前配置。输出默认包含 envelope，写入提交文件时通过 `--jq '.data'` 提取配置对象。
- 返回随构建方式不同：buildpack 包含 `bp_stack_name`、有序 `buildpacks`，dockerfile 包含路径和构建参数，custom_image 包含镜像仓库；同时保留 `tag_options`、`use_bk_ci_pipeline` 等当前配置。

#### `list_module_bp_runtimes`

```bash
bk-cli paas list_module_bp_runtimes --app_code bk-demo --module default
```

- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/bp_runtimes/`。
- 每项的 `image` 即 `bp_stack_name`，`slugbuilder.display_name` 是基础镜像展示名，例如 `Ubuntu24`。
- 每项 `buildpacks` 含 `id`、`name`、`language`、`display_name`。同名 buildpack 在不同基础镜像下 `id` 不同；切换镜像后按语言重新选择对应工具，不能沿用旧镜像的 ID。

#### `update_module_build_config`

```bash
# 先运行 get_module_build_config，编辑保存的 build_config.json 后预览并提交
bk-cli paas update_module_build_config --app_code bk-demo --module default --body @build_config.json --dry-run
bk-cli paas update_module_build_config --app_code bk-demo --module default --body @build_config.json
bk-cli paas update_module_build_config -h --body-schema
```

- 调用路径：`POST /bkapps/applications/{app_code}/modules/{module}/build_config/`。成功返回 204，无响应体。
- 接口整体覆盖配置。先查询当前配置，修改后完整提交；遗漏 `use_bk_ci_pipeline` 会重置为 `false`，需要保留流水线时显式传当前值。CLI 直接提交提供的 body。
- `build_method` 必填，支持 `buildpack`、`dockerfile`、`custom_image`。
- buildpack 必填 `tag_options`、`bp_stack_name`、有序的 `buildpacks`（元素为 `{"id": <int>}`）。从 `list_module_bp_runtimes` 的同一个基础镜像项选择工具；列表顺序即构建顺序。
- dockerfile 必填 `tag_options`、`docker_build_args`（可为空对象），并提供 `dockerfile_path`。
- custom_image 必填 `image_repository`，可提供 `image_credential_name`；不能与其他构建方式互相切换。
- 修改后需要重新部署才生效。
