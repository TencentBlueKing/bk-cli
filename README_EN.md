![bk-cli](docs/resource/img/bk_cli.png)

[![license](https://img.shields.io/badge/license-MIT-brightgreen.svg?style=flat)](https://github.com/TencentBlueKing/bk-cli/blob/master/LICENSE.txt) [![PRs Welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](https://github.com/TencentBlueKing/bk-cli/pulls)

[简体中文](README.md) | English

## Overview

bk-cli is a command-line tool for [BlueKing](https://bk.tencent.com/) APIs. Use it for day-to-day queries, automation, and agent integrations. Run a built-in system command, or use `bk-cli api` to send a gateway request directly. Commands return JSON by default.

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

Use `bk-cli --help` to find commands. Add `--dry-run` to preview requests on supported commands. Run `bk-cli doctor` if you have trouble connecting or signing in.

## Next Steps

### Basic Usage

- Configure multiple deployments, sign in with a personal token, preview requests, or filter output with `--jq`. [User Guide](docs/user-guide.md) · [FAQ](docs/faq.md)
- Browse the public MCP catalog, connect to Streamable HTTP servers, and call tools. [MCP Guide](skills/bk-cli-mcp/SKILL.md)
- Run `bk-cli skills list` to find bundled guides and `bk-cli skills read <name>` to read them. Install a standalone Skill from SkillHub, GitHub, a local directory, or a zip archive. [Skill Guide](skills/bk-cli-skills/SKILL.md)
- Build and extend bk-cli from source. [Development Setup](docs/develop-environment-guide.md) · [Extension Guide](docs/develop-extension-guide.md) · [Design](docs/design.md)

### Shortcuts

Commands starting with `+` combine several steps into one task.

- [`apigateway +find-api`](skills/bk-cli-apigateway/SKILL.md#shortcuts-用法) searches for APIs by keyword and can return published details and a call template.
- [`job +run-script`](skills/bk-cli-job/SKILL.md#shortcuts-用法) looks up hosts by IP in CMDB and submits a script to JOB after confirmation.

## Support

- [BlueKing Community](https://bk.tencent.com/s-mart/community)
- [BlueKing DevOps Video Tutorials](https://bk.tencent.com/s-mart/video)
![BlueKing technical discussion QQ group](docs/resource/img/bk_qq_group.png)

## BlueKing Community

- API hosting and publishing. [BK-APIGateway](https://github.com/TencentBlueKing/blueking-apigateway)
- Continuous integration and delivery. [BK-CI](https://github.com/TencentBlueKing/bk-ci)
- Container and microservice orchestration. [BK-BCS](https://github.com/TencentBlueKing/bk-bcs)
- Visual task orchestration. [BK-SOPS](https://github.com/TencentBlueKing/bk-sops)
- Asset and application configuration management. [BK-CMDB](https://github.com/TencentBlueKing/bk-cmdb)
- Operations script management and concurrent execution. [BK-JOB](https://github.com/TencentBlueKing/bk-job)

## Contributing

Issues and pull requests are welcome. [Contribution Guide](docs/CONTRIBUTING.md) · [Tencent Open Source Incentive Program](https://opensource.tencent.com/contribution)

## License

Released under the MIT License. [LICENSE](LICENSE.txt)
