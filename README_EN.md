![img](docs/resource/img/bk_cli.png)

[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://github.com/TencentBlueKing/bk-cli/blob/master/LICENSE.txt) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/TencentBlueKing/bk-cli/pulls)

[简体中文](README.md) | English

## Overview

A command-line tool for interacting with [BlueKing](https://bk.tencent.com/) platform APIs. It is built for **developers, automation workflows, and agent integrations**, with structured JSON as the default output. Use `--help` for options and examples, and `--dry-run` to preview requests where supported.

For the full design contract, see [docs/design.md](docs/design.md).

## Features

- **Three layers of invocation**: raw API calls, system subcommands, and shortcuts (planned)
- **Multi-context support**: manage credentials for multiple BlueKing deployments
- **Environment diagnostics**: use `bk-cli doctor` to check contexts, credentials, URL rendering, and gateway connectivity, with credential values masked
- **Automation-friendly output**: JSON envelopes with an `ok` field, machine-readable errors, and predictable exit codes; API responses preserve JSON number precision
- **Built-in result filtering**: `api`, MCP subcommands, `skills search/download/install`, and system actions accept `--jq '<expression>'` over the complete final envelope, emitting one JSON value per line without an external jq installation
- **Flexible request body input**: `--body` supports inline JSON, `@file` file reads, and stdin
- **Rich system commands**: built-in BlueKing system subcommands, with raw `api` calls kept as a fallback
- **Embedded agent skills**: inspect version-matched usage guidance for bk-cli itself and its system commands with `bk-cli skills list` and `bk-cli skills read <name>`; use `skills read --raw` for raw Markdown
- **Gateway SKILL marketplace**: use `bk-cli skills search/download` to discover and download skills that orchestrate gateway APIs; `skills install <source>` installs complete skills from SkillHub, GitHub, or a local directory/zip. See the [Skill guide](skills/bk-cli-skills/SKILL.md).
- **Personal token login**: `bk-cli auth login --personal_token='<personal-token>'` uses a token from the personal center to call APIs that support Bearer authentication
- **Encrypted credential storage**: AES-256-GCM encryption per context
- **Single binary** runs standalone. Installing a Skill from GitHub requires `git`.
- **MCP tool calls**: configure Streamable HTTP MCP servers, discover tools, inspect their parameters, and call a tool once. See the [MCP guide](skills/bk-cli-mcp/SKILL.md).

## Quick Start

Install with npm and check the version. The [user guide](docs/user-guide.md) also covers binary downloads and building from source.

```bash
npm i -g @blueking/bk-cli
bk-cli version
```

For a new installation, replace the example URL with your deployment’s gateway URL template. Keep `{gateway_name}` and the single quotes. Skip initialization if you already have a context.

```bash
bk-cli context init --bk_api_url_tmpl='https://bkapi.example.com/api/{gateway_name}'
```

Supply one set of [login credentials](docs/user-guide.md#通过环境变量登录) to `auth login` only. For example, inject `BK_CLI_BK_APP_CODE`, `BK_CLI_BK_APP_SECRET` and `BK_CLI_BK_TOKEN` through your secret manager. Check the saved credentials locally, then list public gateways.

```bash
bk-cli auth login
bk-cli auth check
bk-cli apigateway list_gateways
```

Use `bk-cli --help` to discover commands and `bk-cli skills list` to find built-in guides.

### For developers

- [Development Environment Setup](docs/develop-environment-guide.md)
- [Extension Development Guide](docs/develop-extension-guide.md)

## Support

- [BlueKing Community](https://bk.tencent.com/s-mart/community)
- [BlueKing DevOps Video Tutorials](https://bk.tencent.com/s-mart/video)
- Join the technical discussion QQ group:

![img](docs/resource/img/bk_qq_group.png)

## BlueKing Community

- [BK-APIGateway](https://github.com/TencentBlueKing/blueking-apigateway): BlueKing API Gateway is a high-performance, high-availability API hosting service that helps developers create, publish, maintain, monitor, and protect APIs, to quickly, low-cost, and low-riskly expose BlueKing applications or other system's data or services.
- [BK-CI](https://github.com/TencentBlueKing/bk-ci): BlueKing Continuous Integration is an open-source CI/CD system that brings your delivery pipeline into view.
- [BK-BCS](https://github.com/TencentBlueKing/bk-bcs): BlueKing Container Service is a container-based orchestration platform for microservice workloads.
- [BK-SOPS](https://github.com/TencentBlueKing/bk-sops): Standard Operations (SOPS) is a lightweight scheduling and orchestration SaaS product in the BlueKing ecosystem, with visual workflow design and execution.
- [BK-CMDB](https://github.com/TencentBlueKing/bk-cmdb): BlueKing Configuration Management Database is an enterprise-grade platform for asset and application configuration.
- [BK-JOB](https://github.com/TencentBlueKing/bk-job): BlueKing Job is an operations script management platform with high-concurrency task execution.

## Contributing

We welcome issues and pull requests with ideas, feedback, and improvements for the BlueKing open-source community. For branch, issue, and PR conventions, see [CONTRIBUTING](docs/CONTRIBUTING.md).

The [Tencent Open Source Incentive Program](https://opensource.tencent.com/contribution) encourages developer participation—we would love to have you involved.

## License

Released under the MIT License. See [LICENSE](LICENSE.txt) for details.
