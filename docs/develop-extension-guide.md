# bk-cli 扩展开发指南

扩展一个系统或命令时，先准备一个可验证的调用示例和对应的 OpenAPI 声明。只想提出需求，可直接[提交 Issue](https://github.com/TencentBlueKing/bk-cli/issues)，写明系统、命令、参数和预期结果。项目使用 Agent 跟进需求、开发测试并提交 PR，合并后可能需要你协助灰度验证。

## 前置准备

按[开发环境指南](develop-environment-guide.md)克隆仓库。在项目根目录启动 Codex、Claude Code 或 Cursor，加载项目的 [create-bk-cli-system](../.agents/skills/create-bk-cli-system/SKILL.md)。项目采用 Agent 辅助开发，仓库约定见 [AGENTS.md](../AGENTS.md) 和 [CLAUDE.md](../CLAUDE.md)，共享契约见[设计文档](design.md)。

| 变更 | 命令形态 | 需要补充的信息 |
| --- | --- | --- |
| 为已有系统增加操作 | `bk-cli <system> <action>` | 现有系统名、操作说明、参数类型和默认值 |
| 新增系统 | `bk-cli <system> <action>` | 系统名、`-h` 中的系统描述、实际调用的网关名。建议先接一个操作 |
| 新增子系统 | `bk-cli <system> <subsystem> <action>` | 子系统名、说明和独立的 `gateway_name` |

API 天然分组时，先让 Agent 比较扁平命令与一层子系统，确认后实现。模块使用不同网关时优先考虑子系统。只支持一层，例如 `bk-cli devops pipeline get_build_list`。

从自动化导入文件或网关导出的 YAML 中提取方法、路径、资源名、描述、参数、请求体和 `authConfig`。可以省略无关的 `responses`。涉及多次调用时，补充调用顺序、依赖和失败处理。

<details>
<summary>查看网关列表接口的 OpenAPI 片段</summary>

```yaml
/api/v2/open/gateways/:
  get:
    operationId: v2_open_list_gateways
    description: 获取网关列表
    tags:
    - v2_open
    parameters:
      - name: name
        in: query
        schema:
          type: string
        description: 网关名称，用于过滤网关
        example: bk-apigateway
      - name: fuzzy
        in: query
        schema:
          type: boolean
        description: 是否模糊匹配，true：模糊匹配（name 包含），false：精确匹配
        example: true
      - name: keyword
        in: query
        schema:
          type: string
        description: 搜索关键字，模糊匹配 name 或 description
        example: apigateway
    x-bk-apigateway-resource:
      authConfig:
        userVerifiedRequired: false
        appVerifiedRequired: true
        resourcePermissionRequired: false
      descriptionEn: None
```

</details>

复杂请求体沿用 `--body '<json>'`、`--body @file` 或 `--body -`。在 YAML 中写 `examples` 和 `body_schema`，上游要求请求体时加 `body_required: true`。默认帮助依次展示 Usage、Examples 和 Schema 提示。用 `bk-cli <system> [subsystem] <action> -h --body-schema` 查看完整结构。

新增系统时创建 `affordance/<system>.md`。对于已有指引的系统，在同一份文件中维护分组和 action 的完整相对路径。改名、删除或调整参数时也要检查引用该命令的其他条目。例如查询构建状态需要构建 ID，应说明从哪个列表取得。见[命令指引维护流程](../.agents/skills/create-bk-cli-system/SKILL.md#维护命令指引)。

## Prompts

选择能处理仓库上下文的模型。小改动可直接使用计划模式或 Superpowers，按独立功能拆分 PR。下面的模板适用于表中三种任务，替换占位符，删掉无关行。

```text
请阅读 @AGENTS.md 和 @docs/design.md，使用 @.agents/skills/create-bk-cli-system/SKILL.md。

任务：<新增操作、新增系统或新增一层子系统>
系统：<系统名、描述、网关名>
子系统（如需）：<子系统名、描述、网关名>
命令：bk-cli <system> [subsystem] <action> --<arg1> xxx --<arg2> xxx
用途与预期结果：<说明>
参数：<arg1> string 必填，<arg2> int 可选，默认值 <值>
接口：<粘贴 OpenAPI YAML>
特殊逻辑：<前置条件、调用顺序和失败处理>

对照已有实现做最小扩展。保留已发布命令的路径和行为，子系统最多一层。
若父级已有同名操作或子系统，停止并说明冲突。
若必须修改公共契约，停止实现并给出 proposal issue 建议。
检查 affordance 中的输入来源、替代命令和 Skill 引用，补齐帮助、测试和对应的使用指引，按 AGENTS.md 的 Change checklist 检查并报告验证命令和结果。
```

## 开发完成后的检查

1. 核对实现、`_test.go`、集成用例、命令帮助、`affordance/` 中的关联条目和 `skills/` 下对应的系统指引。
2. 运行 `make fmt`、`make lint`、`make test` 和 `make build`。集成验证按[验证流程](../tests/integration/AGENTS.md#verification-workflow)选择 Compose 或本地方式。写操作仅在获准的测试环境验证。
3. 建议用另一模型复核，再进行人工审查并[提交 PR](CONTRIBUTING.md#pull-request)。

## 涉及公共契约的变更

公共契约包括输出、错误码和退出码，context 与凭据解析，预览、日志、证书校验、header、body、超时和租户规则，YAML Schema、共享请求语义、命令层级、命名冲突与路径兼容性。

如果必须修改这些规则，**停止当前扩展**，新建 proposal issue，与维护者确认方向后单独提交公共契约 PR。禁止将公共契约改动与系统或操作扩展放入同一个 PR。

[仓库](https://github.com/TencentBlueKing/bk-cli) · [首页](../README.md) · [用户指南](user-guide.md) · [FAQ](faq.md)
