# Skill 来源、目标目录与安装

安装前确认完整来源、目标目录和是否要替换现有内容。GitHub 来源依赖本机 Git 及已有 Git 认证。

## 安装一个 Skill

```text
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
