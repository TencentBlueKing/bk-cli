# Skill 授权、运行与排障

确定 Skill 实际调用的网关与资源。市场获取成功只说明已拿到包，运行需单独核对授权。

## 从市场发现到运行

1. 搜索并展示候选 Skill 的 ID、版本、说明和 `related_gateways`，确定要使用的 Skill。
2. 需要离线分发时用 `download --output`；直接解压时用 `download --dir <Agent skills 父目录>`；需要来源追踪时用 `install`。
3. 读取安装后的 SKILL.md 和 references，确认运行时涉及的网关与具体接口。
4. 检查 `related_gateways` 的授权，缺少有效权限时按 [bk-cli-apigateway](../../bk-cli-apigateway/SKILL.md#apply_gateway_permission) 的流程准备、预览并确认申请。

```bash
bk-cli skills search --tag apigateway \
  --jq '.data.data.results[] | {skill_id, version, related_gateways}'
bk-cli skills download --skill_id p_bk-apigateway-skill-creator --dir .claude/skills
```

需要来源追踪时，将下载步骤换成 `bk-cli skills install skillhub:p_bk-apigateway-skill-creator --agent claude-code`。

下载或安装的权限与运行 Skill 的权限分开。以搜索或 Skill 指引中确认的 `bk-demo` 网关和 `user_query` 接口为示例，查询两个授权维度：

```bash
bk-cli apigateway list_current_app_permissions \
  --grant_dimension gateway --gateway_name bk-demo
bk-cli apigateway list_current_app_permissions \
  --grant_dimension resource --gateway_name bk-demo --resource_name user_query
```

有效的整网关授权也能覆盖该网关资源；检查到期时间及分页，不要把已过期记录或第一页没有结果当成最终结论。缺权限时先按同一网关汇总所需资源，准备包含 `target_app_code`、`grant_dimension`、`resource_names`、`applicant` 等真实字段的 `permission.json`：

```bash
bk-cli apigateway apply_gateway_permission --gateway_name bk-demo \
  --body @permission.json --dry-run
# 仅在用户明确同意这次具体申请后提交
bk-cli apigateway apply_gateway_permission --gateway_name bk-demo \
  --body @permission.json --confirmed
```

权限申请需要含 `bk_app_code` 和 `bk_app_secret` 的 app+user 凭据，不支持 access_token 或个人 token；预览也遵循该限制。申请会带来审批与通知成本，提交成功只代表申请单已创建。完整请求字段、确认和后续查询以 apigateway 指引为准。

## 排障

| 现象 | 处理 |
|------|------|
| 搜不到预期 Skill | 核对 keyword/tag/type、stage、当前 context 和租户；`list` 只能看 bk-cli 内置指引，其他租户不可见的市场 Skill 不会出现在搜索结果中 |
| 下载 HTTP 3xx | 当前部署应直接返回 zip；命令不跟随重定向，检查接口部署 |
| 下载 HTTP 404 | 检查 ID、指定版本、归档状态、所属网关是否启用及租户可见性；上游 JSON 或文本保留在 envelope 的 `data`，不自动重试 |
| `target_exists`（exit 1） | 检查现有 zip/目录；换目标，或确认整体替换后加 `--force`。目标可预先确定时会先检查，否则 HTTP 200 下载数可能已增加 |
| `invalid_argument`（exit 1） | 检查目录型 zip 目标、非目录父路径、损坏的目录链接或 Hub 与 `--skill` 组合；可预判的非法目标不会发送请求 |
| `invalid_source`（exit 1） | 检查本地包内容、文件类型和安装记录；损坏元数据仍拒绝，合法记录的旧 hash 不阻止迁移修改内容 |
| `invalid_skill_package`（exit 2） | 市场下载包无效、SKILL.md 缺失/无效、不安全路径或链接、压缩包损坏、大小或文件数超限；联系包维护者，下载数可能已增加 |
| 返回多个安装候选（exit 1） | 展示候选，使用提示里的 `--skill <相对目录>` 选择一个；名称歧义为 `skill_selection_required`，真正无匹配为 `skill_not_found` |
| 安装来源冲突或目标被修改 | 检查 `.bk-cli-install.json` 与现有目录，保留需要的本地内容后再决定是否 `--force` |
| Git 来源失败 | 确认 `git` 已安装、仓库及 ref/子目录有效、现有 Git 认证可读仓库；含斜线的 ref 可用 `--ref` 明确指定 |
| 写入失败（exit 2） | 检查目标父目录权限和磁盘空间；失败不留下半成品，已有目标保留 |
| `--jq` 执行失败 | 先读取保留的完整 envelope，确认下载/安装是否已经完成；不要自动重试 |
| 安装成功但调用无权限 | 检查相关网关与资源授权，按上述查询及 apigateway 确认流程处理；市场接口无须申请权限不代表运行 Skill 无须权限 |

排查 Hub 请求先用 `bk-cli doctor --offline`、`--dry-run` 和需要时的 `--verbose`，按共享指引检查 URL、stage、tenant、凭据和 TLS。下载回调失败时，错误消息保留长度受限且无控制字符的 `X-Request-Id` / `X-Bkapi-Request-Id`，可对应网关日志；不打印任意响应头。verbose 输出到 stderr，认证头脱敏，不打印 zip 正文。GitHub 获取时 verbose 提供阶段提示，Git 原始 stderr 继续隔离。
