---
name: bk-cli-shared
description: bk-cli 共享请求规则与排障。处理登录、context、tenant、stage、超时、header、body、dry-run、verbose 和内置 --jq。执行系统命令或原始 API 前先读。
---

# bk-cli 共享使用指引

先确认部署和身份，再读目标系统的 Skill。接口未知时用 `bk-cli-apigateway` 查找，系统命令未覆盖或需要原始请求时看 `bk-cli-api` 的 `--path` 和 `--query` 示例。开发与维护见仓库的 `AGENTS.md` 和 `docs/design.md`。

本地用 Read 按需打开链接。内置指引使用 `bk-cli skills read <技能名>/references/<文件名>.md --raw`，例如 `bk-cli skills read bk-cli-shared/references/setup.md --raw`。

## 请求前检查

- **部署**。`bk-cli context list` 查看部署，`--context <name>` 单次指定。网关请求通常依次使用显式指定、当前激活、已有的 context。显式名称不存在会报错。每个 context 独立保存凭据、tenant 和超时。网关阶段另用 `--stage`，默认 `prod`，测试常用 `testing`。
- **身份**。`bk-cli auth status` 看 `data.has_credentials`，无凭据也会返回 `ok:true`。脚本用 `bk-cli auth check`，无凭据时返回 `no_credentials`、退出码 1。本地检查无法确认远程有效期和权限。初始化、切换部署、四种登录方式和环境变量冲突见[配置与登录](references/setup.md)。
- **个人 token**。单独登录，不带 `Bearer ` 前缀。原始 API 和要求认证的系统命令自动使用 Bearer，明确匿名的命令不带凭据。检查目标接口有无额外的应用身份要求。
- **MCP**。`mcp search/get` 使用 context 的应用认证。已配置服务仅使用指定或激活的 context 下的 `mcp.json`，也可用 `--config` 指定独立文件。`mcp add --header` 会保存请求头，连接与调用只用该配置，详见 `bk-cli-mcp`。

## 构造与预览

- 网关请求先用 `--dry-run` 检查 URL、query、headers 和 body。路径占位值按单个路径段转义，不能用 `/` 或 `?` 改变结构。已配置的 `mcp call` 预览须给完整 `--body`。
- `context init/create/use/delete`、`auth login/logout` 和 `doctor` 不支持 `--dry-run`，返回 `dry_run_not_supported`、退出码 1。用 `context list`、`auth status` 或 `doctor --offline` 检查本地状态。不要自动去掉 `--dry-run` 重试写操作。独立二进制的 `update --dry-run` 会联网查版本，不安装更新。
- `--header 'Key:Value'` 可重复，网关请求仅本次生效。缺冒号或名称为空会在本地失败。同名覆盖忽略大小写，租户用 `X-Bk-Tenant-Id`。旧凭据可覆盖 `X-Bkapi-Authorization`，个人 token 可覆盖 `Authorization`，自动生成个人认证时叠加前者会报错。
- 支持 JSON 请求体的命令可用 `--body '<json>'`、`--body @file` 或 `--body -`。传入后由 CLI 管理 `Content-Type: application/json`，禁止手动覆盖。
- context 超时默认 `60s`，`api --timeout 180s` 单次覆盖。系统命令的特殊规则见各命令帮助。`mcp check/tools/call` 的 `--timeout` 覆盖连接、发现和调用的总时间。
- `--verbose` 将请求和响应写入 stderr。预览、详细日志和响应头都会脱敏上述两个认证头（含手动覆盖），分享前另查请求体和自定义头中的敏感值。`--insecure` 只在临时调试真实 HTTPS 请求时用于跳过证书校验。

## 内置 `--jq` 结果投影

请求默认在 stdout 输出 JSON envelope，CLI 错误写到 stderr。`api`、MCP 子命令、系统 action 和 `skills search/download/install` 支持内置 `--jq`，对最终结果投影并输出 JSON Lines。`ok:false` 原样输出。**投影失败时请求可能已执行，先核对原结果和任务 ID，禁止自动重发。** [示例、预算和退出码](references/jq.md)

## 排障顺序

1. `bk-cli doctor --offline` 检查 context、凭据摘要和 URL 模板。需确认连通性时运行 `bk-cli doctor`。
2. 核对 stage、租户、超时和 TLS，再预览请求。必要时结合系统 Skill 与 `--verbose` 定位问题。
3. 已有 HTTP 状态、`code_name` 或错误消息时，按[网关错误速查](references/api-debug.md)区分网关与后端，再按状态和消息查原因及处理方法（400、403、404、429、499、502、504、508）。
