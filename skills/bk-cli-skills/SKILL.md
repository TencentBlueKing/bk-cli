---
name: bk-cli-skills
description: 当需要用 bk-cli 查看内置的 bk-cli 本身及系统命令使用指引，或搜索、下载网关 SKILL 市场中基于 API 编排的 Skill 时使用；也支持从 SkillHub、GitHub 或本地目录/zip 安装完整 Skill，以及排查安装和运行权限问题。
---

# bk-cli skills — 查看、搜索、下载和安装 Skill

开始前先读 [共享使用指引](../bk-cli-shared/SKILL.md)。只通过 CLI 读取内置指引时，执行 `bk-cli skills read bk-cli-shared --raw`。

## 选择命令与准备环境

| 任务 | 操作 | 按需读取 |
| --- | --- | --- |
| 查看当前二进制内置的用法 | `skills list` 查看名称，`skills read <name>[/<path>] [path]` 读取对应指引或参考。两条命令均离线，不安装 Skill，也不支持 `--jq` | 使用 `--raw` 直接读原文 |
| 搜索或获取市场 Skill | `skills search` 查 ID、版本和 `related_gateways`。`skills download` 按 ID 获取 zip，用 `--output` 保存或用 `--dir` 解压 | [搜索、下载参数和输出](references/market.md) |
| 安装完整 Skill | `skills install <source>` 从 SkillHub、GitHub 或本地目录/zip 选一个 Skill，复制完整目录并记录来源 | [来源、选择、目标和预览](references/install.md) |
| 运行 Skill 或处理错误 | 先读安装后的指引和必要参考，检查所需网关与资源授权 | [运行权限与排障](references/run-and-troubleshoot.md) |

通过 CLI 读取参考时，在 `bk-cli skills read bk-cli-skills/references/market.md --raw` 中换用表内对应的文件名。以下命令演示内置指引和参考文件的读取。

```bash
bk-cli skills list
bk-cli skills read bk-cli-skills
bk-cli skills read bk-cli-shared/references/api-debug.md --raw
bk-cli skills read bk-cli-shared references/api-debug.md
```

## 安装、权限与重试

- 内置用法随 CLI 版本发布。市场由服务端发布，`skills list` 不展示市场内容。`skills search/download/install` 支持 `--jq`。
- Hub 访问用应用认证。GitHub 来源用本机 `git` 和已有 Git 认证。本地来源须可读且完整，目标须可写。安装复制 `references`、`scripts`、`assets` 等文件，不创建符号链接或执行包内脚本。`skills read --raw` 的文档输出不构成安装包。
- 市场结果中选择确切 Skill；安装来源有多个候选时，通过 `--skill` 明确选择。用 `--dry-run` 核对来源、选项和目标。Git 或本地预览不读取来源，也不验证包和目标冲突。
- 覆盖需先确认现有内容可替换。`--force` 整体替换目标目录，旧文件及本地修改将被删除。HTTP 200 下载会增加市场下载数。CLI 不会自动重试下载或安装。下载或写入失败、`--jq` 投影失败都应先核对原输出和落地目标，避免重复执行。
- 获取市场包只需市场访问权限。运行前检查 `related_gateways` 对应的网关与接口授权。缺少授权时先预览申请，再取得用户对这次具体申请的明确同意。申请须使用应用 code 与 secret，提交成功仅表示已创建申请单。详见[网关权限申请指引](../bk-cli-apigateway/SKILL.md#apply_gateway_permission)。

## 开发与维护入口

新增命令、修改来源或包处理、共享请求及输出契约时，参阅 [AGENTS.md](../../AGENTS.md) 与 [设计文档](../../docs/design.md)。
