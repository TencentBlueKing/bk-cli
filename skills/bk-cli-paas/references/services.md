# PaaS 增强服务方案与绑定

先查模块可用方案及绑定关系。确认应用、模块、服务 ID 和方案后预览写操作。

#### `list_module_services`

```bash
bk-cli paas list_module_services --app_code bk-demo
bk-cli paas list_module_services --app_code bk-demo --module default
```

- 查看应用模块的增强服务，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/services/`
- 返回通常会按已绑定、共享和未绑定服务分组；绑定前可从未绑定服务中确认 `service_id`。

#### `list_service_possible_plans`

```bash
bk-cli paas list_service_possible_plans --app_code bk-demo --module default --service_id svc-uuid
```

- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/services/{service_id}/possible_plans`。
- `service_id` 来自 `list_module_services` 的 `unbound[].uuid`。
- `has_multiple_plans=false` 表示只有一个可选方案，绑定时可不指定方案。
- 返回 `static_plans` 时，各环境共用方案，通过 `plan_id` 传入选中项的 `uuid`。
- 返回 `env_specific_plans` 时，用 `env_plan_id_map` 分别传入 `stag`、`prod` 对应列表中的 `uuid`；不能用一个 `plan_id` 代替。
- 方案元素包含 `uuid`、`name`、`description`。多个方案却不指定时，上游会返回获取可用服务方案失败。

#### `bind_service`

```bash
bk-cli paas bind_service \
  --body '{"code":"bk-demo","service_id":"svc-uuid","module_name":"default"}'
```

- 绑定应用模块与增强服务。
- 调用路径：`POST /services/service-attachments/`
- 请求体必填字段：`code`、`service_id`；`module_name` 不传时由上游按默认模块处理，建议显式传 `default`。
- 先用 `list_service_possible_plans` 查询。`plan_id` 仅用于返回 `static_plans` 的情况，只有一个可选方案时可不传；返回 `env_specific_plans` 时必须传 `env_plan_id_map`，值取各环境方案列表的 `uuid`。

```bash
# static_plans：各环境共用一个方案
bk-cli paas bind_service --body '{"code":"bk-demo","service_id":"svc-uuid","module_name":"default","plan_id":"plan-uuid"}'
# env_specific_plans：分别选择各环境可用的方案
bk-cli paas bind_service --body '{"code":"bk-demo","service_id":"svc-uuid","module_name":"default","env_plan_id_map":{"stag":"plan-stag","prod":"plan-prod"}}'
```

#### `get_service_instance_by_module`

```bash
bk-cli paas get_service_instance_by_module \
  --app_code bk-demo \
  --service_id svc-uuid
```

- 查看应用模块与增强服务的绑定关系详情，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/services/{service_id}/`

#### `unbind_service`

```bash
bk-cli paas unbind_service \
  --app_code bk-demo \
  --service_id svc-uuid
```

- 解绑应用模块与增强服务，默认模块为 `default`。
- 调用路径：`DELETE /bkapps/applications/{app_code}/modules/{module}/services/{service_id}/`
- 解绑是写操作，真实执行前建议先加 `--dry-run` 确认 app、module 和 service_id。
