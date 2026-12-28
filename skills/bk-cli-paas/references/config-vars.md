# PaaS 环境变量

先确认作用域，再读取或更改变量。预览和展示结果时保护敏感值。

#### `list_config_vars`

```bash
bk-cli paas list_config_vars --app_code bk-demo
bk-cli paas list_config_vars --app_code bk-demo --module default
```

- 查看应用模块的环境变量列表，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/config_vars/`

#### `get_config_var`

```bash
bk-cli paas get_config_var --app_code bk-demo --config_var_key FOO
bk-cli paas get_config_var --app_code bk-demo --module default --config_var_key FOO
```

- 通过 key 查询单个环境变量，默认模块为 `default`。
- 调用路径：`GET /bkapps/applications/{app_code}/modules/{module}/config_vars/{config_var_key}/`

#### `set_config_var_value`

```bash
bk-cli paas set_config_var_value \
  --app_code bk-demo \
  --config_var_key FOO \
  --body '{"environment_name":"stag","value":"bar","description":"demo config","is_sensitive":false}'
```

- 通过 key 创建或更新环境变量，默认模块为 `default`。
- 调用路径：`POST /bkapps/applications/{app_code}/modules/{module}/config_vars/{config_var_key}/`
- 请求体必填字段：`environment_name`；取值常见为 `stag`、`prod` 或 `_global_`。新建变量时同时传 `value`。
- 敏感变量设置 `is_sensitive=true`，查询结果中的值可能由上游掩码。
