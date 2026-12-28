![img](docs/resource/img/bk_cli.png)

[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://github.com/TencentBlueKing/bk-cli/blob/master/LICENSE.txt) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/TencentBlueKing/bk-cli/pulls)

简体中文 | [English](README_EN.md)

## 概览

一个用于与 [BlueKing](https://bk.tencent.com/) 平台 API 交互的命令行工具。它面向 **开发者、自动化任务和 agent 集成** 场景，默认输出结构化 JSON。可用 `--help` 查看参数和示例，支持预览的命令可加 `--dry-run` 检查请求。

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
- **网关 SKILL 市场**: 通过 `bk-cli skills search/download` 搜索、下载基于网关 API 编排的 Skill；`skills install <source>` 支持从 SkillHub、GitHub 或本地目录/zip 安装完整 Skill。详见 [Skill 使用指引](skills/bk-cli-skills/SKILL.md)。
- **个人 token 登录**: `bk-cli auth login --personal_token='<personal-token>'`，使用个人中心生成的 token 调用支持 Bearer 鉴权的 API
- **加密凭据存储**: 每个上下文使用 AES-256-GCM 加密
- **单一二进制文件** 可独立运行。从 GitHub 安装 Skill 时需要本机提供 `git`。
- **MCP 工具调用**: 配置并连接 Streamable HTTP MCP 服务，发现工具、查看参数并单次调用。详见 [MCP 使用指引](skills/bk-cli-mcp/SKILL.md)。

## 快速开始

用 npm 安装并检查版本。也可按[用户指南](docs/user-guide.md)下载二进制文件或从源码构建。

```bash
npm i -g @blueking/bk-cli
bk-cli version
```

首次使用时，把示例地址换成所在环境的网关 URL 模板，保留 `{gateway_name}` 和单引号。已有 context 可跳过初始化。

```bash
bk-cli context init --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'
```

按[环境变量登录说明](docs/user-guide.md#通过环境变量登录)为 `auth login` 单独注入一组凭据，例如通过密钥管理工具提供 `BK_CLI_BK_APP_CODE`、`BK_CLI_BK_APP_SECRET` 和 `BK_CLI_BK_TOKEN`。登录后先检查本地凭据，再查询公开网关。

```bash
bk-cli auth login
bk-cli auth check
bk-cli apigateway list_gateways
```

用 `bk-cli --help` 查看可用命令，或用 `bk-cli skills list` 查找内置使用指引。

### 开发者入口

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
