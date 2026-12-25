![img](docs/resource/img/bk_cli.png)

[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://github.com/TencentBlueKing/bk-cli/blob/main/LICENSE.txt) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/TencentBlueKing/bk-cli/pulls)

简体中文 | [English](README_EN.md)

## 概览

一个用于与 [BlueKing](https://bk.tencent.com/) 平台 API 交互的命令行工具。它面向 **开发者、自动化任务和 agent 集成** 场景，默认输出结构化 JSON；涉及远端请求或执行更新的命令支持 `--dry-run`，并提供带真实示例的丰富 `--help`。

详细设计请参考 [docs/design.md](docs/design.md)。

## 功能特性

- **三层调用方式**: 原始 API 调用、系统子命令，以及快捷指令（未来）
- **多上下文支持**: 管理多个 BlueKing 部署的凭据
- **环境自检**: 使用 `bk-cli doctor` 检查 context、凭据、URL 渲染和网关连通性，凭据值脱敏显示
- **自动化友好的输出**: 带 `ok` 字段的 JSON 信封、机器可读错误、可预测的退出码；API 响应保留 JSON 数字精度
- **内置结果筛选**: `api`、MCP 子命令、`skills search/download/install` 和 system action 支持 `--jq '<表达式>'`，以完整最终 envelope 为输入，每个结果输出一行 JSON；无需安装外部 jq
- **灵活请求体输入**: `--body` 支持内联 JSON、`@file` 文件读取和 stdin 输入
- **丰富的系统命令**: 内置多个 BlueKing system 子命令，也保留原始 `api` 调用作为兜底能力
- **内置 Agent Skills**: 可通过 `bk-cli skills list` 和 `bk-cli skills read <name>` 查看随当前版本打包的 bk-cli 本身及系统命令使用指引，`skills read --raw` 可输出原始 Markdown
- **网关 SKILL 市场**: 通过 `bk-cli skills search/download` 搜索、下载基于网关 API 编排的 Skill；`skills install <source>` 支持从 SkillHub、GitHub 或本地目录/zip 安装完整 Skill
- **个人 token 登录**: `bk-cli auth login --personal_token='<personal-token>'`，使用个人中心生成的 token 调用支持 Bearer 鉴权的 API
- **加密凭据存储**: 每个上下文使用 AES-256-GCM 加密
- **单一二进制文件**: 无运行时依赖
- **MCP 工具调用**: 配置并连接 Streamable HTTP MCP 服务，发现工具、查看参数并单次调用。详见 [MCP 使用指引](skills/bk-cli-mcp/SKILL.md)。

## 快速开始

使用者：

- [用户指南](docs/user-guide.md)

Bash 示例中的 URL 模板和凭据使用单引号包裹；替换引号内的示例值，避免 `$` 和命令替换被 shell 展开。

### 搜索、下载和安装 Skill

先用 `bk-cli skills list` 和 `bk-cli skills read <name>` 查看与当前版本对应的 bk-cli 及系统命令使用指引。需要基于网关 API 编排的 Skill 时，按[共享使用指引](skills/bk-cli-shared/SKILL.md)配置 context 和登录，再搜索网关 SKILL 市场取得 `skill_id`：

```bash
bk-cli skills search --keyword apigateway \
  --jq '.data.data.results[] | {skill_id, version, related_gateways}'
bk-cli skills download --skill_id p_bk-apigateway-skill-creator --output ./creator.zip
bk-cli skills install skillhub:p_bk-apigateway-skill-creator --agent codex
```

也可从 GitHub 或本地目录/zip 安装完整 Skill，例如 `bk-cli skills install TencentBlueKing/bk-cli --skill bk-cli-shared --agent codex`。

默认及 `--agent codex`、`--agent cursor`、`--agent gemini-cli`、`--agent github-copilot` 均复制到当前项目的 `.agents/skills/<name>/`，加 `--global` 使用 `~/.agents/skills/<name>/`。`--agent claude-code` 使用项目的 `.claude/skills/<name>/`，加 `--global` 使用 `~/.claude/skills/<name>/`。`--dir <父目录>` 自定义目标且不能与 agent/global 选项组合，安装始终复制完整目录。

每次安装一个 Skill；来源有多个候选时用 `--skill` 选择。市场搜索和下载无需申请接口权限，运行 Skill 所需的 `related_gateways` 权限需另行检查。完整参数、覆盖规则和排障见[Skill 使用指引](skills/bk-cli-skills/SKILL.md)，也可用 `bk-cli skills read bk-cli-skills` 查看。

### 搜索和使用 MCP Server

按[共享使用指引](skills/bk-cli-shared/SKILL.md)配置 context 并登录。搜索和查看详情仅需应用认证，无需申请接口权限。

```bash
bk-cli mcp search
bk-cli mcp search --keyword cmdb --is_official=true \
  --jq '.data.data.results[] | {id, name, is_official, protocol_type, url, install}'
bk-cli mcp get --id 42
```

`--is_official=true` 只看官方服务，`--is_official=false` 只看非官方服务，省略时两者都可见。将 `42` 替换为搜索结果中的 `id`，即可查看服务详情和工具列表。搜索结果保留网关返回的安装指引。两个命令都不会安装或调用服务。

服务配置完成后，用本地配置名查看和检查服务。

```bash
bk-cli mcp show demo
bk-cli mcp check demo
bk-cli mcp call demo search --help
```

`show` 离线读取配置文件。连接和调用只使用所选服务配置的 headers。分页、配置和调用示例见 [MCP 使用指引](skills/bk-cli-mcp/SKILL.md)。

开发者：

- [开发环境搭建](docs/develop-environment-guide.md)
- [扩展开发指南](docs/develop-extension-guide.md)

## 支持

- [蓝鲸智云 - 学习社区](https://bk.tencent.com/s-mart/community)
- [蓝鲸 DevOps 在线视频教程](https://bk.tencent.com/s-mart/video)
- 加入技术交流 QQ 群：

![img](docs/resource/img/bk_qq_group.png)

## 蓝鲸社区

- [BK-APIGateway](https://github.com/TencentBlueKing/blueking-apigateway)：蓝鲸 API 网关是一个高性能、高可用的 API 托管服务，可以帮助开发者创建、发布、维护、监控和保护 API， 以快速、低成本、低风险地对外开放蓝鲸应用或其他系统的数据或服务。
- [BK-CI](https://github.com/TencentBlueKing/bk-ci)：蓝鲸持续集成平台是一个开源的持续集成和持续交付系统，可以轻松将你的研发流程呈现到你面前。
- [BK-BCS](https://github.com/TencentBlueKing/bk-bcs)：蓝鲸容器管理平台是以容器技术为基础，为微服务业务提供编排管理的基础服务平台。
- [BK-SOPS](https://github.com/TencentBlueKing/bk-sops)：标准运维（SOPS）是通过可视化的图形界面进行任务流程编排和执行的系统，是蓝鲸体系中一款轻量级的调度编排类
  SaaS 产品。
- [BK-CMDB](https://github.com/TencentBlueKing/bk-cmdb)：蓝鲸配置平台是一个面向资产及应用的企业级配置管理平台。
- [BK-JOB](https://github.com/TencentBlueKing/bk-job)：蓝鲸作业平台（Job）是一套运维脚本管理系统，具备海量任务并发处理能力。

## 贡献

如果你有好的意见或建议，欢迎给我们提 Issues 或 PullRequests，为蓝鲸开源社区贡献力量。关于分支 / Issue 及 PR,
请查看 [CONTRIBUTING](docs/CONTRIBUTING.md)。

[腾讯开源激励计划](https://opensource.tencent.com/contribution) 鼓励开发者的参与和贡献，期待你的加入。

## 证书

基于 MIT 协议，详细请参考 [LICENSE](LICENSE.txt)
