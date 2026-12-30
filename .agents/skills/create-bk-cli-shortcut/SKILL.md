---
name: create-bk-cli-shortcut
description: 为 bk-cli 开发或修改以 + 开头的工作流命令，组合一个或多个系统的 Go 或 YAML action。用于独立注册、复用系统能力和验证多步失败行为。
---

# 开发快捷命令

先读 [AGENTS.md](../../../AGENTS.md) 和[快捷层设计](../../../docs/shortcuts_design.md)。单个接口的参数映射、分页或请求体合成沿用 [system 扩展流程](../create-bk-cli-system/SKILL.md)。

1. 列出用户目标、挂载路径、每一步的输入来源、成功判据及副作用。确定缺失、歧义、部分失败时的行为。写操作要明确确认方式和提交结果未知时的处理。
2. 在 `cmd/system/` 核对真实的 action、认证要求和响应结构。优先直接复用导出的 Go 函数或通过 `ActionCatalog.Call` 使用 YAML 定义。首次提取 Go 函数时保留原命令的默认值、校验和输出测试。
3. 在 `cmd/shortcut/<system>/` 或其子系统目录添加 Go 命令及同包测试。在 [register.go](../../../cmd/shortcut/register.go) 挂到已有命令组，名称使用 `+kebab-case`。检查所需 YAML action 均在目录中。不要在普通系统的 spec 中注册 shortcut。
4. 参考 [JOB](../../../cmd/shortcut/job/run_script.go) 处理依赖上一步结果的写操作，参考 [API Gateway](../../../cmd/shortcut/apigateway/find_api.go) 处理只读发现。一次解析 runtime。明确每一步的 stage 和 header 作用域，避免跨网关转发敏感头。中间请求检查 HTTP 及业务结果，只对最终 envelope 执行 `--jq`。
5. 用 `httptest` 断言请求顺序、次数和数据传递。验证失败时后续写请求为零、提交结果未知时不重试、dry-run 不联网且预览已脱敏。补充对应系统的集成场景，按[集成验证流程](../../../tests/integration/AGENTS.md#verification-workflow)及仓库检查清单验证。

## 更新使用指引

更新对应系统的使用 Skill。文档、系统 Skill 或参考页同时介绍两种用法时，先写「基本用法」，保留普通 action 的步骤和示例，再单列「Shortcuts 用法」。每个快捷命令独立说明适用场景、输入、确认条件和完成判据。不要把快捷命令设为普通流程的第一步。
