# Skill 市场搜索与下载

市场搜索和下载依赖所选 context 的应用认证。先核对结果的 Skill ID、版本和关联的网关，再选择保存 zip 或解压。

## 搜索市场

```text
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

```text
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
