# Skill 来源、下载和安装设计

[总设计](design.md)说明共享请求和输出契约。命令参数、安装目录和使用示例见 [Skill 使用指引](../skills/bk-cli-skills/SKILL.md)。

| 层 | 职责 | 入口 |
|---|---|---|
| 命令 | 区分内置文档读取、市场 API、安装来源与输出 | [cmd/skills.go](../cmd/skills.go) |
| 来源解析 | 选择来源、解析 GitHub ref、获取和发现候选 | [internal/skillsource](../internal/skillsource) |
| 包处理 | 校验完整包、计算内容 hash、暂存、复制、替换及安装追踪 | [internal/skillpkg](../internal/skillpkg) |

## 来源与选择

`skills` 直接注册在 root 的 `cmd/skills*.go`，不属于 public system，也不使用 `actions.yaml`。`list/read` 保持读取当前二进制内置指引的行为；`search/download/install` 提供市场发现、制品获取和安装。市场访问复用 `systemcmd.ResolveRuntime -> internal/system -> internal/requestexec`，不另建 HTTP 客户端。

`install <source>` 的顺序为解析来源、获取并发现候选、选择一个 Skill、校验、复制和追踪。无需交互，一次只安装一个 Skill。

| 来源 | 识别和版本 | 选择约束 |
|---|---|---|
| SkillHub | `skillhub:ID` 或裸 `p_`/`g_` 市场 ID。仅 `--version` 选择 Hub 版本。 | `--skill` 在请求前拒绝。 |
| GitHub | `owner/repo` 或 HTTPS 仓库 URL，含 `.git` 或 `/tree/<ref>/<path>`。`--ref` 选择 Git ref，ref 可含斜线。 | Git 使用本机已有认证，BlueKing 凭据不传给 Git。 |
| 本地 | 完整目录或 zip。路径按语法识别，支持平台分隔符及 `~/`，文件存在性不会覆盖 GitHub 简写。 | 选中的包必须通过同等的包校验。 |

多候选未选择或名称歧义时返回 `skill_selection_required`，并提供可复制的相对路径。无匹配返回 `skill_not_found`。裸 selector 优先匹配 frontmatter name，再匹配相对目录。`./path` 明确选目录，`.` 选择根目录。候选提示按这两种格式给出路径，可用于重新选择同一目录。

### GitHub ref 与目录校验

Git checkout 在创建临时工作目录前，将可信的系统临时父目录解析为规范路径；用户来源目录祖先可以经过软链接；checkout 内选择的子目录和包内路径仍拒绝符号链接。候选发现跳过 `.git` 目录，不跟随链接，忽略无关的特殊文件和无效 Skill 元数据；选中包仍须独立完成严格校验。

GitHub tree URL 的 ref 与子目录分别校验：未解析的 suffix 先按安全相对路径检查，解析最长匹配分支/标签后再校验所选 ref 与子目录；允许 `.agents`、`.claude`，继续拒绝穿越、`.git`、控制字符及链接。远端公告采用 Git 分支/标签格式校验，允许无关合法名称中的 shell 标点；用户输入及最终所选 ref 保持严格校验。公告继续校验 hash、HEAD、分支/标签命名空间和 peeled tag 记录；fetch 的参数始终是解析出的固定 commit。

### 内容快照

Git/local 来源快照在每一层排除 `.git` 目录及普通 worktree `.git` 文件，不读取其内容，不计入包大小、条目限制、内容 hash 或安装文件。已安装目标的快照只排除根安装记录，其他实际内容（包括 zip 安装的普通 `.git` 文件或目录）均参与 hash 和修改检查。

## 市场与包校验

市场搜索、下载和 SkillHub 安装使用应用认证，沿用网关的 context、tenant 和 stage。市场访问权限与运行 Skill 所需的网关权限分别判断。

- `search` 调用 `bk-apigateway` 的 `GET /api/v2/open/skills/`，只发送显式设置的 `--keyword`、`--tag`、`--type`、`--order_by`、`--limit`、`--offset`。未设置时使用服务端默认值：最近发布时间排序、limit 10、offset 0；limit 必须为正、offset 非负，type/order_by 的取值由服务端校验。命令没有位置查询参数或 `--body`。
- `download --skill_id ID` 调用 `GET /api/v2/open/skills/{skill_id}/download/`，ID 按单个路径段转义；可选 `--version` 指定市场版本，否则下载线上版本。默认保存到当前目录并使用安全的服务端文件名：须以 `.zip` 结尾、不能以 `.` 开头、不能含控制字符或不安全路径；文件名无效时回退为 `{skill_id}-{version}.zip`，未指定版本时为 `{skill_id}.zip`。`--output ZIP` 与 `--dir SKILL_PARENT` 互斥，后者解压到 `<parent>/<name>/`。目录名来自包内唯一顶层目录，不来自 ID。

下载通过共享请求层的 `HandleResponse` 消费 HTTP 200 响应。SkillHub 下载回调把响应体流式写入临时 zip，限制压缩包 **32 MiB**、解压总量 **128 MiB**、包条目数（含目录及隐式父目录）**4096**。在保存 zip 或解压前完整校验包，包括所有条目的内容及完整性，而不只检查目录表；临时文件在成功和失败路径均清理。最终落地结果生成后才执行 `--jq`，二进制内容不进入 stdout 或 verbose 日志。

GitHub 来源需要本机已安装 `git`。市场 zip 必须恰有一个合法顶层目录，含有效 frontmatter 的 `SKILL.md`，其 name 与目录名一致、description 非空；拒绝越界路径、绝对路径、Windows 盘符或反斜杠路径、符号链接和特殊文件，完整验证后才提交。复制保留 references/scripts/assets 的相对结构，不执行脚本，不创建符号链接。权限归一化为目录 0755、普通文件 0644，可保留普通文件的可执行位。

## 安装与替换

安装目标独立于 BlueKing context。项目路径以当前工作目录为基准；自定义 `--dir PARENT` 与 `--agent`、`-g/--global` 互斥，最终目录为 `<parent>/<name>/`。路径参数支持 `~/` 展开。`--copy` 是兼容用的无操作选项，所有安装始终复制完整目录。install 的 `--stage`、`--header` 只接受 Hub 来源，Git/local 来源显式使用时返回参数错误。

每个安装目录内的 `.bk-cli-install.json` 记录稳定来源、选中 Skill 名称、解析版本（Hub 版本或 Git commit）、内容 hash 和目标，不保存凭据或临时下载 URL。已存在的用户来源/目标目录祖先可经软链接解析后作为可信路径；缺失分量仍用锚定 Root 逐层创建，包内链接和最终目标链接继续拒绝。合法但 hash 已过时的本地来源追踪记录仅校验字段后排除，重新快照当前内容并记录新的本地来源和 hash；损坏元数据仍拒绝。

同来源、同版本、同内容且目标未被修改时重复安装跳过；本地修改、同名来源冲突或需要替换现有内容时要求 `--force`。替换以暂存完成后的整个目录为单位，失败清理暂存并保留已有目标，不合并旧文件。追踪由 bk-cli 自己维护，不读写上游 `skills-lock.json`，不提供其 restore/update/remove 生命周期；也不把内置 `list/read` 内容当作安装来源。

## 结果与失败处理

`skills search` 保留上游响应结构，列表位于 `.data.data.results[]`。`skills download` 仅 HTTP 200 进入包处理并视为成功，`data` 为 `skill_id`、`version`、`name`、`mode`（save/extract）、绝对 `path`、`filename`、zip 字节数 `size`、`overwritten`，extract 另有 `files`；失败响应仍保留上游状态与数据。Hub 安装复用下载回调，成功数据替换为安装结果；Git/local 安装返回本地成功 envelope，不伪造 HTTP 状态。所有结果在落地和状态判断完成后再投影。

### 错误分类与请求边界

| 条件 | 结果 |
|---|---|
| 下载目标已存在且没有 `--force` | `target_exists`，退出码 1 |
| 非法目标路径 | `invalid_argument`，退出码 1 |
| 无效本地包或元数据 | `invalid_source`，退出码 1 |
| HTTP 200 但包无效或超限 | `invalid_skill_package`，退出码 2 |
| 本地 I/O 错误 | 退出码 2 |
| HTTP 404 | 保留上游响应，提示检查 ID、版本、归档、网关停用或租户可见性 |
| HTTP 3xx | 禁止跟随，提示核对部署是否直接返回 zip |

下载回调错误只在最终打印时附加 `X-Request-Id` 和 `X-Bkapi-Request-Id`，每个值最多 256 字节并且不能含控制字符。其他响应头留在正常响应路径。

`--dir`、默认保存 cwd 和 Hub 安装父目录在请求前做只读合法性预检。预检不保证后续权限、磁盘空间或目录状态。能提前确定的 zip 目标先检查冲突。需要下载才能获知的文件名或 Skill 名称等到校验后再检查。

HTTP 200 已计入下载数，即使后续包校验、落地或投影失败也不撤销。下载及安装不自动重试。

### 预览与投影

dry-run 只做参数和来源形态校验：Hub 来源走共享请求预览，安装补充 `data.dir/source/mode`，不发请求，也不读写安装文件或调用响应回调；Git/local 来源只报告安装计划，不获取 Git、遍历或读取来源内容、验证包或写入目标，因此不能断言候选 Skill、内容 hash 或目标冲突。安装测试只使用临时 source/project/home/target，不能触碰 worker 的 runtime skills。

投影失败时下载或安装可能已完成，先检查保留的结果和目标，不自动重试。
