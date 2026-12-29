# bk-cli 快捷层设计

[Issue #5](https://github.com/TencentBlueKing/bk-cli/issues/5) 的第一期提供两个工作流。命令挂在用户最终要使用的系统下，系统接口和工作流可以由不同的人维护。

| 目标 | 命令 | 依赖 | 成功的含义 |
| --- | --- | --- | --- |
| 按业务和 IP 提交脚本 | `job +run-script` | CMDB、JOB 的 Go 实现 | JOB 返回有效实例 ID，脚本执行结果需另查 |
| 从关键词找到 API 和调用方式 | `apigateway +find-api` | API Gateway 的三个 YAML action | 返回候选和搜索完整性。完整且唯一时查询发布详情 |

例如，业务 2 的 `10.0.0.1` 和 `27:10.0.0.2` 分别指向云区域 0 和 27。如果 CMDB 只找到第一台，命令返回 `host_resolution_failed`，JOB 收到零次提交。下面的预览只检查本地输入和请求计划，实际匹配发生在显式确认后的执行阶段。

```bash
bk-cli job +run-script --biz 2 --hosts 10.0.0.1,27:10.0.0.2 --account_alias ops --script_content 'echo hello' --dry-run
bk-cli apigateway +find-api --gateway bk-iam --keyword system --emit-call
```

## 代码归属与依赖

```text
cmd/
├── root.go                         每棵命令树创建一个 ActionCatalog
├── system/
│   ├── register.go                 注册普通命令并收集可调用的 YAML action
│   ├── cmdb/
│   │   ├── common.go               主机选择器、查询条件、请求构造
│   │   ├── list_biz_hosts.go       单页命令、共享资源定义
│   │   └── biz_host_lookup.go      按业务和主机选择器完整查询
│   ├── job/fast_execute_script.go  脚本准备、目标绑定、普通命令
│   └── apigateway/actions.yaml     网关、资源列表和详情定义
└── shortcut/
    ├── register.go                 独立挂载快捷命令
    ├── job/run_script.go           目标校验与任务提交
    └── apigateway/find_api.go      搜索、候选判断与模板生成
internal/system/
├── catalog.go                      按完整名称查找 YAML action
├── runner.go                       普通命令的 Cobra 输入和最终输出
└── executor.go                     两种入口共用的 YAML 参数和请求处理
```

```mermaid
flowchart TD
    J["job +run-script"] --> CMDB["cmd/system/cmdb"]
    J --> JOB["cmd/system/job"]
    A["apigateway +find-api"] --> C["ActionCatalog.Call"]
    Y["普通 YAML 命令"] --> R["RunAction"]
    C --> E["executeAction"]
    R --> E
    CMDB --> X["system.ExecuteRequest"]
    JOB --> S["JOB RequestSpec"]
    S --> X
    E --> X
    X --> F["requestexec / api"]
```

- `cmd/shortcut/<system>/` 负责执行顺序、是否继续、聚合结果和命令交互。跨系统场景也按挂载位置归档。shortcut 可以直接引用多个系统包，系统之间和 shortcut 之间不互相调用。`internal/*` 不导入 `cmd/*`。
- `cmd/system/<system>/` 保留各自的 API 定义及业务逻辑。首次复用 Go action 时，工作流开发者在原包内提取可复用函数，为原命令保留兼容性测试。无需为所有系统预建 `ops` 子包。
- 直接传递 Go 值和请求结果。工作流无需拼接 CLI 参数、重建 Cobra 树、启动子进程或捕获 stdout。业务分支直接用 Go 编写。
- [根命令](../cmd/root.go)先注册 system，再调用 [shortcut.RegisterAll](../cmd/shortcut/register.go)。只在已有系统或一级子系统下挂载 `+name`，拒绝重名。Go 依赖由编译器检查。YAML 依赖由工作流声明，注册时检查；缺少发现接口时不展示 `+find-api`。

## 复用 Go 函数

[CMDB](../cmd/system/cmdb/biz_host_lookup.go) 复用 `list_biz_hosts` 的字段、路径、过滤条件及认证要求。普通命令仍返回一页。工作流按主机 ID 排序读取分页，检查总数、进度和页数上限。查询返回结构化记录，由 [JOB 工作流](../cmd/shortcut/job/run_script.go) 校验目标集合。

以下片段展示已解析 runtime 下的查询调用。

```go
hosts, err := cmdbsystem.ParseHostIPs("10.0.0.1,27:10.0.0.2")
if err != nil {
    return nil, err
}
lookup, err := cmdbsystem.LookupBizHosts(runtime, 2, hosts, "prod")
```

[JOB](../cmd/system/job/fast_execute_script.go) 使用 `PrepareFastExecuteScript(input)` 校验和编码脚本，获得目标后调用 `script.Request(targetServer)` 构造请求。两步分开让命令在查询主机前发现脚本输入问题，脚本文件只读取一次。普通 `fast_execute_script` 仍支持显式 `--body` 覆盖。快捷命令仅接受命名参数，避免绕过目标校验。

实际提交前，工作流检查每个去重后的 `(bk_cloud_id, bk_host_innerip)` 都只对应一个主机 ID。未匹配、额外主机、重复映射、分页不完整和业务失败都会停止。JOB 只接收解析出的 `host_id_list`。两步共享 context、租户和 `--stage`，自定义 header 仅发往 JOB，禁止覆盖身份和租户，也拒绝可能使 HTTP 客户端自动重发 POST 的 `Idempotency-Key` 和 `X-Idempotency-Key`。

## 复用 YAML action

[ActionCatalog](../internal/system/catalog.go) 在注册时记录通过校验的 action、输入规格和所属网关。名称为 `system.action` 或 `system.subsystem.action`，支持子系统使用独立网关。普通命令从 flags 提取显式输入，shortcut 直接传入参数，两者共用 [执行器](../internal/system/executor.go)。

```go
result, err := actions.Call(runtime, "apigateway.list_gateway_apis", syslib.ActionInput{
    Stage: "prod",
    Params: map[string]any{
        "gateway_name": "bk-iam",
        "keyword": "system",
        "has_openapi_schema": false,
    },
})
```

调用方按 YAML 类型传入 string、int 或 bool，省略 key 与显式传入 `false` 或 `0` 有不同含义。执行器沿用现有必填校验、默认值、query 映射、认证和超时规则。路径参数按单个 URL 段转义。旧 YAML 命令曾直接插入路径值，现在传入 `a/b` 会生成 `a%2Fb`。调用方应传原始值，预编码的 `%2F` 会变成 `%252F`。

[API 发现工作流](../cmd/shortcut/apigateway/find_api.go) 的分支如下。

1. 指定 `--gateway` 时直接查资源。省略时先用 `list_gateways` 枚举可见网关，按名称排序去重。API 关键词只传给 `list_gateway_apis`，避免网关描述过滤掉目标资源。
2. 最多查 20 个网关、保留 100 个候选。截断时返回 `data.complete=false` 和 `incomplete_cause`，建议缩小搜索范围。列表请求失败时终止。
3. 搜索完整且仅有一个候选时，以资源名调用 `retrieve_gateway_api_details`。`--stage` 选择发现服务的环境，`--stage_name` 选择目标 API 的发布环境。候选来自当前公开资源，可能与发布快照不同。详情返回 HTTP 404 时保留候选，设置 `data.detail_unavailable=not_found_in_stage` 并跳过模板。其他请求错误仍会终止。
4. `--emit-call` 根据详情中的方法和路径生成带 `--dry-run` 的 POSIX shell 模板，保留 context 和目标环境，省略发现请求的 header。调用方根据 Schema 填写路径变量、查询和请求体。无法确定方法或路径时保留详情并说明原因。发现过程不执行目标 API。

## 运行与失败契约

- 每次调用解析一次 runtime。中间结果保留在进程内，逐步检查 Go 错误、HTTP 状态和业务返回值。最终由 `output.WriteCommandEnvelope` 统一输出并处理 `--jq`。共享层已输出的终止错误向上传递，避免重复打印。
- `--dry-run` 不发送请求。`request` 展示首跳，`data.steps` 说明后续步骤和依赖。JOB 预览移除脚本内容和脚本参数，目标 ID 使用占位信息。预览无法验证远端权限或主机是否存在。
- 预览和提交都需要通过 `--account_alias` 指定 JOB 执行账号别名。请替换示例中的 `ops`。实际提交要求 `--yes`。不跟随 JOB 重定向，不自动重发。明确拒绝返回 `job_submit_failed`。网络中断或回包不能证明是否提交时返回 `job_submit_unknown`，先核对 JOB 记录。获得 `data.data.job_instance_id` 后用 `job get_job_instance_status` 查询状态。
- 共享 HTTP、凭据、输出模块继续使用现有实现。第一期不增加独立的 `+find-host`、轮询命令、流程 DSL 或全局重试机制。

## 验证与扩展

普通 action 和 Catalog 的请求等价性见[执行器测试](../internal/system/executor_test.go)。[JOB 测试](../cmd/shortcut/job/run_script_test.go)和[API 发现测试](../cmd/shortcut/apigateway/find_api_test.go)使用本地 HTTP 服务验证调用顺序、请求内容、失败边界及离线预览。集成测试用真实 CLI 调用模拟上游。

```bash
make test-integration SCENARIO=JOB-007
make test-integration SCENARIO=JOB-NEG-002
make test-integration SCENARIO=APIGW-012
```

后续新增快捷命令按[开发流程](../.agents/skills/create-bk-cli-shortcut/SKILL.md)操作。使用说明见 [JOB](../skills/bk-cli-job/SKILL.md) 和 [API Gateway](../skills/bk-cli-apigateway/SKILL.md)。
