![bk-cli](docs/resource/img/bk_cli.png)

[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://github.com/TencentBlueKing/bk-cli/blob/master/LICENSE.txt) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/TencentBlueKing/bk-cli/pulls)

简体中文 | [English](README_EN.md)

## 概览

bk-cli 用于在终端调用[蓝鲸平台](https://bk.tencent.com/) API，适合日常查询、脚本自动化和 Agent 集成。可以调用常用系统命令，也可用 `bk-cli api` 直接发起网关请求。命令默认输出 JSON。[蓝鲸平台](https://bk.tencent.com/)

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

用 `bk-cli --help` 查命令。支持预览的命令可加 `--dry-run` 检查请求。连接或登录异常时，用 `bk-cli doctor` 检查当前环境。

## 继续使用

### 基本用法

- 配置多个环境、用个人 token 登录、预览请求或用 `--jq` 筛选结果。[用户指南](docs/user-guide.md) · [常见问题](docs/faq.md)
- 浏览公开 MCP 目录，连接 Streamable HTTP 服务并调用工具。[MCP 使用指引](skills/bk-cli-mcp/SKILL.md)
- 用 `bk-cli skills list` 查找内置指引，用 `bk-cli skills read <name>` 阅读。需要在 Agent 中安装独立 Skill 时，可从 SkillHub、GitHub、本地目录或 zip 安装。[Skill 使用指引](skills/bk-cli-skills/SKILL.md)
- 从源码搭建和扩展 bk-cli。[开发环境](docs/develop-environment-guide.md) · [扩展开发指南](docs/develop-extension-guide.md) · [设计文档](docs/design.md)

### Shortcuts 用法

以 `+` 开头的命令可以组合多个操作，完成一项任务。

- [`apigateway +find-api`](skills/bk-cli-apigateway/SKILL.md#shortcuts-用法) 按关键词搜索 API，查看发布详情和调用模板。
- [`job +run-script`](skills/bk-cli-job/SKILL.md#shortcuts-用法) 在 CMDB 中按 IP 查找主机，确认后向 JOB 提交脚本。

## 支持

- [蓝鲸智云 - 学习社区](https://bk.tencent.com/s-mart/community)
- [蓝鲸 DevOps 在线视频教程](https://bk.tencent.com/s-mart/video)
![蓝鲸技术交流 QQ 群](docs/resource/img/bk_qq_group.png)

## 蓝鲸社区

- API 托管与开放。[BK-APIGateway](https://github.com/TencentBlueKing/blueking-apigateway)
- 持续集成和交付。[BK-CI](https://github.com/TencentBlueKing/bk-ci)
- 容器与微服务编排。[BK-BCS](https://github.com/TencentBlueKing/bk-bcs)
- 可视化任务编排。[BK-SOPS](https://github.com/TencentBlueKing/bk-sops)
- 资产与应用配置管理。[BK-CMDB](https://github.com/TencentBlueKing/bk-cmdb)
- 运维脚本管理与并发执行。[BK-JOB](https://github.com/TencentBlueKing/bk-job)

## 贡献

欢迎提交 Issue 或 Pull Request。[贡献指南](docs/CONTRIBUTING.md) · [腾讯开源激励计划](https://opensource.tencent.com/contribution)

## 许可证

采用 MIT 协议。[LICENSE](LICENSE.txt)
