---
name: bk-cli-skills
description: 当需要用 bk-cli 查看内置的 bk-cli 本身及系统命令使用指引，或搜索、下载网关 SKILL 市场中基于 API 编排的 Skill 时使用；也支持从 SkillHub、GitHub 或本地目录/zip 安装完整 Skill，以及排查安装和运行权限问题。
---

# bk-cli skills — 查看、搜索、下载和安装 Skill

开始前先读 [bk-cli-shared](../bk-cli-shared/SKILL.md)，确认认证、context、tenant、stage、header、dry-run 和结构化输出规则。本指引补充 `skills` 的来源、参数、目标目录和安装行为；`skills search/download/install` 支持内置 `--jq`，`skills list/read` 保持现有行为，不支持该选项。

## 选择命令与准备环境

内置 Skill 随当前 bk-cli 版本打包，说明 bk-cli 本身及各系统命令的用法。使用 `skills list/read` 查阅，例如 `bk-cli-shared` 提供共享使用规则，`bk-cli-apigateway` 提供网关命令指引；这些内容与当前 CLI 版本对应。

网关 SKILL 市场提供基于网关 API 编排的 Skill，用于完成具体业务流程。使用 `skills search/download` 发现和获取市场包，关注版本、业务说明及 `related_gateways`。市场内容由服务端发布，与二进制内置的命令使用指引分别维护。

需要安装完整 Skill 目录时，还可使用 `skills install <source>`，从 SkillHub、GitHub 或本地目录/zip 获取，作为查阅内置指引和使用市场 Skill 的补充。

| 命令 | 来源与用途 |
|------|------------|
| `skills list` | 列出当前 bk-cli 版本打包的使用指引，不访问市场 |
| `skills read <name>[/<path>] [path]` | 读取内置 SKILL.md 或 references 文件，不发请求、不安装 |
| `skills search` | 搜索网关 Skill 市场，返回下载用的 `skill_id`、版本及 `related_gateways` |
| `skills download --skill_id ID` | 下载市场 zip，保存或解压完整目录 |
| `skills install <source>` | 从 SkillHub、GitHub 或本地目录/zip 选择一个 Skill，复制到目标目录并记录来源 |

```bash
bk-cli skills list
bk-cli skills read bk-cli-skills
bk-cli skills read bk-cli-shared/references/api-debug.md --raw
bk-cli skills read bk-cli-shared references/api-debug.md
```

`skills search/download` 仅依赖应用认证。

GitHub 安装需要已安装的 `git`，使用已有 Git 认证访问仓库；bk-cli 不替 Git 登录，BlueKing 登录也不提供 GitHub 访问权限。本地安装需要可读的完整 Skill 目录或 zip。目标父目录需要写权限。安装始终复制完整目录，包含 references、scripts、assets；不创建符号链接，也不运行 Skill 中的脚本。

## 搜索市场

```bash
bk-cli skills search [--keyword KW] [--tag TAG] [--type platform|gateway] \
  [--order_by -published_time|-download_count|name] [--limit N] [--offset N] \
  [--stage STAGE] [--header 'Key:Value'] [--jq 'EXPR']
```

| 参数 | 用法 |
|------|------|
| `--keyword` | 不区分大小写，模糊匹配名称、展示名、描述、标签及线上版本关联的网关/接口名 |
| `--tag` | 不区分大小写，精确匹配标签 |
| `--type` | 当前取值 `platform`（市场内置 Skill）或 `gateway`（网关 Skill），省略返回全部 |
| `--order_by` | 当前取值 `-published_time`、`-download_count`、`name` |
| `--limit` | 正整数，服务端默认 10 |
| `--offset` | 非负整数，服务端默认 0 |

查询参数只发送显式传入的选项；未传入的由服务端决定，默认最近发布在前。`type/order_by` 由服务端校验。查询使用 `--keyword`，不接受位置关键字；没有 `--body`。一次只查询一页，需要继续查时增加 `--offset`。

```bash
bk-cli skills search --keyword sops
bk-cli skills search --type platform --order_by -download_count
bk-cli skills search --tag apigateway --limit 20 --offset 20
bk-cli skills search --keyword release \
  --jq '.data.data.results[] | {skill_id, display_name, version, related_gateways}'
```

默认返回 JSON envelope，上游列表位于 `.data.data.results[]`，总数位于 `.data.data.count`。使用返回的 `skill_id` 下载或安装：`p_...` 表示市场内置 Skill，`g_...` 表示网关 Skill。市场内置 Skill 与 bk-cli 二进制中的使用指引是两个来源；`skills list` 不展示市场内容。

## 下载或解压市场包

```bash
bk-cli skills download --skill_id ID [--version VERSION] \
  [--output ZIP | --dir SKILL_PARENT] [--force] \
  [--stage STAGE] [--header 'Key:Value'] [--jq 'EXPR']
```

`--skill_id` 必填，取自搜索结果；`--version` 省略时下载线上版本。`--output` 与 `--dir` 互斥，传入的 `~/` 路径会展开为用户主目录；Windows 也支持 `~\`。已有项目、来源目录及 Agent 父目录可以经过目录软链接，包内链接和最终 zip/Skill 目标链接仍被拒绝。非法目标父目录在请求前检查；权限、磁盘空间及请求后的目录变化仍可能导致落地失败。

| 目标选项 | 结果 |
|----------|------|
| 不指定 | 保存到当前目录，使用服务端提供的安全文件名，通常为 `{skill_id}-{version}.zip` |
| `--output ./dist/skill.zip` | 保存到指定 zip 文件，自动创建缺失的父目录；目标不能是目录 |
| `--dir ./agent-skills` | 解压到 `./agent-skills/<name>/`，自动创建父目录，不保留 zip |

服务端文件名须以 `.zip` 结尾，不能以 `.` 开头，也不能包含控制字符或不安全路径；缺失或不符合要求时，回退为 `{skill_id}-{version}.zip`，未指定版本时为 `{skill_id}.zip`。解压后的目录名取自包内 Skill 名称，不能用 `skill_id` 推测。

```bash
# 下载线上版本到当前目录
bk-cli skills download --skill_id p_bk-apigateway-skill-creator

# 保存为明确的 zip 路径
bk-cli skills download --skill_id p_bk-apigateway-skill-creator \
  --output ./dist/creator.zip

# 解压到当前项目的 Claude Code skills 父目录
bk-cli skills download --skill_id p_bk-apigateway-skill-creator \
  --version 1.0.0 --dir .claude/skills --jq '.data.path'
```

已有 zip 或 `<parent>/<name>/` 默认返回 `target_exists`（exit 1）。确认可以替换后用 `--force`；解压覆盖会整体替换旧目录，不合并文件，旧版本的多余文件也会删除。需要来源记录和重复安装检查时使用 `install`。

保存 zip 和解压均在落地前完整校验包：必须只有一个顶层 Skill 目录，SKILL.md 的 frontmatter 含与目录名一致的 `name` 和非空 `description`；拒绝越界路径、符号链接和特殊文件。zip 上限 32 MiB，解压总量上限 128 MiB，包条目数（含目录及隐式父目录）上限 4096。校验或落地失败不留下半成品，也不破坏已有目标。

成功时 stdout 只输出 JSON：`.data` 包含 `skill_id`、`version`、`name`、`mode`（`save`/`extract`）、绝对 `path`、`filename`、`size` 和 `overwritten`；解压还有 `files`。`--jq '.data.path'` 输出一行带引号的路径字符串，其他投影规则见共享指引。

## 安装一个 Skill

```bash
bk-cli skills install <source> [--skill NAME] [--agent AGENT] \
  [-g|--global] [--dir PARENT] [--ref REF] [--version HUBVER] \
  [--copy] [--force] [--stage STAGE] [--header 'Key:Value'] [--jq 'EXPR']
```

| 来源 | 示例与版本选择 |
|------|----------------|
| SkillHub | `skillhub:p_bk-apigateway-skill-creator`；也接受搜索返回的裸 `p_...`/`g_...` ID。`--version` 选择 Hub 版本，否则线上版本 |
| GitHub 简写 | `TencentBlueKing/bk-cli`；`--ref` 选择分支、tag 或 commit |
| GitHub HTTPS | 仓库地址、带 `.git` 的地址、`/tree/<ref>/<path>` 子目录地址；ref 支持含斜线的分支名 |
| 本地目录 | `./downloaded-skills` 或 `./my-skill`，包含完整 Skill 文件 |
| 本地 zip | `./creator.zip`，使用与市场包相同的完整校验 |

每次只安装一个 Skill。来源发现多个 Skill 而未传 `--skill NAME` 时，命令以用户错误退出并返回候选列表；候选包含可复制的 `name (--skill ./<相对目录>)`，根目录候选使用 `--skill .`。裸名称优先匹配 frontmatter name，找不到名称时才匹配相对目录；`./` 前缀明确按目录选择，避免目录名与另一份 Skill 的名称相撞。同名歧义也返回 `skill_selection_required`，向用户展示选项后，复制所选候选的参数重新执行。单个候选可以省略 `--skill`。该参数选择 Skill，不是重命名。Hub 每包只有一个 Skill，不接受 `--skill`，传入时会在请求前拒绝。本地路径按语法识别，Windows 的 `.\my-skill`、`..\my-skill` 和 `~\my-skill` 均支持，不会通过文件存在性猜测来源类型。`--ref` 用于 GitHub，`--version` 用于 Hub，不能把它们当成通用版本选项。

GitHub tree 地址支持 `.agents/skills` 和 `.claude/skills` 等隐藏目录。省略 `--ref` 时，命令查找与 URL 匹配的最长分支或标签；传入时必须匹配 URL 的完整 ref 前缀。Git/local 目录来源排除 Git 管理数据；zip 中的普通 `.git` 文件和目录属于包内容，会保留并参与已安装目标的修改检查。在目标内新增或修改这些内容同样需要 `--force` 才能替换。

```bash
# 从市场安装到当前项目
bk-cli skills install skillhub:p_bk-apigateway-skill-creator --agent codex

# 安装 bk-cli 仓库中的一个完整 Skill
bk-cli skills install TencentBlueKing/bk-cli --skill bk-cli-shared --agent codex

# GitHub HTTPS 仓库和指定 ref（feature/skills 是分支名示例）
bk-cli skills install 'https://github.com/TencentBlueKing/bk-cli.git' \
  --ref 'feature/skills' --skill bk-cli-shared --agent codex

# 直接选择仓库子目录
bk-cli skills install 'https://github.com/TencentBlueKing/bk-cli/tree/master/skills/bk-cli-shared' \
  --agent codex

# 从已下载的 zip 安装到自定义父目录
bk-cli skills install ./creator.zip --dir ./agent-skills

# 从本地来源选择一个 Skill，安装到 Claude Code 用户目录
bk-cli skills install ./downloaded-skills --skill my-skill --agent claude-code -g
```

当前实现的默认目录选择如下，项目路径以当前工作目录为基准，最终写入 `<父目录>/<name>/`：

| 选项 | 项目范围（默认） | 用户范围（`-g` / `--global`） |
|------|------------------|-------------------------------|
| 不指定 agent | `.agents/skills` | `~/.agents/skills` |
| `--agent codex` | `.agents/skills` | `~/.agents/skills` |
| `--agent cursor` | `.agents/skills` | `~/.agents/skills` |
| `--agent gemini-cli` | `.agents/skills` | `~/.agents/skills` |
| `--agent github-copilot` | `.agents/skills` | `~/.agents/skills` |
| `--agent claude-code` | `.claude/skills` | `~/.claude/skills` |

`codex`、`cursor`、`gemini-cli` 和 `github-copilot` 共用 `.agents/skills` 目录，项目与用户范围均如此。

`--dir PARENT` 自定义父目录，与 `--agent` 及 `-g/--global` 互斥。`--copy` 仅用于参数兼容；无论是否传入，安装都复制完整目录。BlueKing `--context` 选择市场连接，不选择项目或用户安装范围。`--stage` 和 `--header` 只用于 Hub 请求，Git/local 来源显式传入时返回参数错误；Git 认证由 Git 自己处理。

安装在 Skill 目录内生成 `.bk-cli-install.json`，记录稳定来源、版本、Skill 名称、内容 hash 和目标。同来源、同版本、同内容且目标未被修改时重复安装跳过。若目标有本地修改或来自其他来源，需要确认替换后传 `--force`；替换整个目录会删除旧文件和本地修改。成功结果为 JSON envelope，包含来源、解析版本、内容 hash、目标与变更状态，可用 `--jq '.data'` 查看。

已安装的目录可作为新的本地来源，即使内容已修改；有效的旧安装记录会被校验并排除，新安装重新计算 hash 和记录本地来源。损坏的记录仍返回 `invalid_source`（exit 1）；修改过的安装目标仍需 `--force`。

bk-cli 使用自身安装记录，不维护上游 `skills-lock.json`，不提供按其锁文件恢复、更新或移除的功能。`install` 必须给出来源，也不支持从二进制内置指引安装；若要安装 bk-cli 自带的完整 Skill，用上述 GitHub 仓库来源，不能把 `skills read --raw` 的输出当成完整安装包。

## 预览与无重试规则

```bash
bk-cli --dry-run skills search --keyword release
bk-cli --dry-run skills download --skill_id p_bk-apigateway-skill-creator \
  --dir .claude/skills
bk-cli --dry-run skills install skillhub:p_bk-apigateway-skill-creator --agent codex
bk-cli --dry-run skills install TencentBlueKing/bk-cli --skill bk-cli-shared --agent codex
bk-cli --dry-run skills install ./creator.zip --dir ./agent-skills
```

Hub dry-run 输出共享的脱敏请求预览，安装还在 `data` 中提供 `dir`、`source` 和 `mode: copy`，不发请求、不读写安装文件。Git/local dry-run 只展示来源、选择和目标计划，不获取 Git、读取或遍历来源，也不写目标。因此预览不能确认来源是否存在、包是否有效、有几个 Skill、目标是否冲突或最终 hash。必填参数和互斥选项仍校验。

每次 HTTP 200 下载都会增加市场下载数，包括 Hub 安装的下载；后续无效包、目标冲突或写入失败不撤销计数。下载和安装不自动重试。`--jq` 投影失败时原 envelope 会保留，文件可能已经落地；先检查结果和目标，不能把展示失败当作请求未执行。

## 从市场发现到运行

1. 搜索并展示候选 Skill 的 ID、版本、说明和 `related_gateways`，确定要使用的 Skill。
2. 需要离线分发时用 `download --output`；直接解压时用 `download --dir <Agent skills 父目录>`；需要来源追踪时用 `install`。
3. 读取安装后的 SKILL.md 和 references，确认运行时涉及的网关与具体接口。
4. 检查 `related_gateways` 的授权，缺少有效权限时按 [bk-cli-apigateway](../bk-cli-apigateway/SKILL.md#apply_gateway_permission) 的流程准备、预览并确认申请。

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

## 开发与维护入口

本文件只描述使用与排障。新增命令、修改来源或包处理、共享请求/输出契约时，转到仓库 [AGENTS.md](../../AGENTS.md) 与 [docs/design.md](../../docs/design.md)。
