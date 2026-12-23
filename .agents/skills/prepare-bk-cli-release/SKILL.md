---
name: prepare-bk-cli-release
description: 准备 bk-cli 发布前的最后一个 PR，更新 CHANGELOG.md 和版本信息，输出可粘贴到 GitHub Release 的原始 Markdown。也适用于从已有发布 PR 或标签提取发布说明。
---

# 准备 bk-cli 发布 PR

用户要求提发布 PR 时，完成版本更新、验证、提交、推送和提 PR，最后给出 GitHub Release 正文。只要求检查或生成文案时保持只读，沿用用户指定的范围和交付方式。

## 确认版本和范围

1. 将目标版本统一为标签 `vX.Y.Z` 和包版本 `X.Y.Z`。从上下文确定版本和发布日期，缺少版本时询问，未指定日期时按准备当天填写并说明。默认向 `TencentBlueKing/bk-cli` 的 `master` 提 PR，先核对远端、工作区和分支。
2. 用 `gh` 查目标版本的 PR 和 Release，核对上游远端标签。已有发布 PR 时复用并检查实际 diff。已打标签或发布 PR 已合并时，只提取正文，优先使用标签提交，其次使用合并提交。不要重复提 PR 或移动标签。
3. 从上游标签按语义版本确定紧邻目标的前一版本，核对祖先关系。准备新版本时以最新上游目标分支为终点，固定起止 SHA，检查 `git log`、`git diff` 和对应的已合并 PR。若历史分叉或版本归属不清，先澄清范围。

## 准备并验证

- 新 PR 从已核对的上游基线建分支。已有 PR 在原分支上补齐差异，内容一致时跳过写入。
- 在 [CHANGELOG.md](../../../CHANGELOG.md) 顶部新增或更新唯一的 `## [X.Y.Z] - YYYY-MM-DD`，保留历史内容。沿用中文写法，按需使用 `### Highlights`、`### Improvements`、`### Fixes`、`### Upgrade Guide`。同一能力涉及多个 PR 时写成一条，附完整 PR 链接和经核实的 GitHub 用户名。说明兼容性影响、服务端依赖和用户需要做的升级操作，省略纯内部改动。
- 将 [npm/package.json](../../../npm/package.json) 的 `version` 设为 `X.Y.Z`，将 [latest.json](../../../latest.json) 的 `version` 设为 `vX.Y.Z`。常规发布只改这三个文件。
- 解析两个 JSON，核对版本、变更日志标题和日期。检查历史条目未变、PR 引用准确，在 `npm/` 执行 `npm pack --dry-run --ignore-scripts` 并核对包名、版本及安装脚本。检查完整 diff 和 `git diff --cached --check`。其他改动按 [AGENTS.md](../../../AGENTS.md) 执行相应验证。
- 不要运行 `make changelog` 覆盖手写历史，或运行 `make release`。后者会创建标签并发布 npm 包。推送版本标签也会触发 [发布工作流](../../../.github/workflows/release.yaml)。

## 交付 PR 和原始 Markdown

提交前复查上游是否前进，补齐遗漏的变更并重新验证。遵循当前环境的提交身份和签名要求。提交标题可用 `chore(release): prepare vX.Y.Z metadata and release notes`。推送到可写远端，用 `gh` 创建或更新 PR，回读目标分支、提交 SHA、签名状态和文件列表。不合并、不打标签、不发布。

先简报 PR 链接、验证结果和未完成项。**最后单独输出一个标记为 markdown 的围栏代码块**，方便用户复制到 GitHub Release 描述框。标签和标题均用 `vX.Y.Z`，放在代码块外。

1. 用 `git show <已核对的提交 SHA>:CHANGELOG.md` 读取最终 PR 头提交、合并提交或标签提交的内容。仅本地草稿用工作区文件，并在块外注明草稿。
2. 从目标版本标题之后取到下一个二级标题之前或文件末尾。保留三级标题、列表、链接、署名和升级提醒，去掉首尾空行。不要复制版本标题、日期、PR 描述或验证过程。目标段缺失、重复或为空时先核对，避免误用其他版本。
3. 空一行后追加 `**Full Changelog**: https://github.com/TencentBlueKing/bk-cli/compare/<前一标签>...<目标标签>`，用实际带 `v` 的标签替换占位符。该链接在目标标签创建后生效。
