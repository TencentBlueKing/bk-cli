# monitor Profile 初始化

Profile 为监控查询保存业务和资源默认值。开始前安装包含 `monitor` 的 bk-cli，并配置 context、用自己的身份登录。[用户指南](user-guide.md#五分钟快速开始)

## 1. 准备资源

请 SRE 或业务维护者确认 context、业务、日志索引集、指标表和 APM 应用。从账号可见的资源目录获取实际 ID。

Profile 只保存资源默认值。凭据和权限仍由各自的账号与 context 管理，当前激活的 context 保持原样。

## 2. 单来源配置

同一 context 和业务的资源可用 V1。复制模板为 `team-profiles.yaml`，把下方虚构值替换成已登录的 context 和真实资源。[V1 模板](../skills/bk-cli-monitor/references/profiles.yaml)

```yaml
version: 1
profiles:
  checkout-prod:
    context: observability
    bk_biz_id: "100100"
    log:
      index_set_id: 101001
    metric:
      table_id: example.request_metrics
    apm:
      app_name: example-app
```

```bash
export BK_CLI_MONITOR_PROFILE_FILE=./team-profiles.yaml
bk-cli monitor profile list
bk-cli monitor profile show --profile checkout-prod
bk-cli monitor profile check --profile checkout-prod
bk-cli monitor status --profile checkout-prod
```

也可用 `--profile_file ./team-profiles.yaml` 指定本次使用的文件。`list/show` 可离线核对配置。`check` 会联网检查权限和元数据，预检不读取日志正文或执行预设查询。

## 3. 多组件与多来源

日志、指标和 Trace 分布在不同 context 或业务时，使用 V2。[V2 模板](../skills/bk-cli-monitor/references/profiles-v2.yaml)

| 字段 | 用途 |
| --- | --- |
| `sources` | 引用已有 context 与业务，不填写 URL 或凭据 |
| `components` | 描述后端、Worker 等被观测组件 |
| `bindings` | 为模块配置资源及具名查询，引用一个 source |
| `args` | 该绑定的公共资源默认值 |
| `tools` | 精确工具的预设，覆盖同名公共默认值 |

```bash
bk-cli monitor profile show --profile_file ./multi-source-profiles.yaml \
  --profile game-production --component backend

bk-cli monitor profile check --profile_file ./multi-source-profiles.yaml \
  --profile game-production
```

有多个组件或绑定时，可用 `--component` 或 `--binding` 指定。显式指定的 context 或业务与 Profile 冲突时，CLI 会停止执行。核对来源后再查询。[Profile 格式、覆盖规则和交付步骤](../skills/bk-cli-monitor/references/profiles.md)

## 4. 判断检查结果

- `metadata` 表示已检查该工具使用的资源元数据。查询表达式需另行验证。
- `permission_only` 表示只完成权限预检，资源元数据仍待验证。
- `fail` 时按结果给出的错误和下一步处理，保持原有权限范围与来源。
- `warn` 表示有警告，`skipped` 表示该项未检查。

预检不会执行 SQL、PromQL 或 Span 检索。工具级预设覆盖表或索引时，检查的必须是覆盖后的同一资源。`execute_sql_query` 使用 BkBase 结果表，时序分组接口无法验证，结果为 `permission_only`。

## 5. 查询与维护

首次交付或配置变更后先检查资源。日常查询由服务端实时鉴权，可直接执行。`--stage` 和 `--header` 也作用于中间检查请求，`--jq` 可读取最终结果和 Profile 来源信息。

日期、RFC3339、相对时间和单位转换见 [查询时间](../skills/bk-cli-monitor/references/time-inputs.md)。Profile 不固定运行时查询窗口，不支持脚本、插值或远程 include。保存的查询结果可能含业务内容，不提交到源码仓库或公开文档。

[模块能力、查询示例与错误处理](../skills/bk-cli-monitor/SKILL.md)
