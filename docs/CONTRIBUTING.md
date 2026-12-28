# 参与 bk-cli 开发

贡献代码前请确认接受 [MIT 许可证](../LICENSE.txt)。首次提交代码还需签署[腾讯贡献者许可协议](https://bk-cla.bktencent.com/TencentBlueKing/bk-cli)。

## Issues

先搜索[已有 Issue](https://github.com/TencentBlueKing/bk-cli/issues)。已有相同问题或近似需求时，请在原讨论中补充信息。准备动手时说明方案和进度，避免重复开发。

- **功能建议**。说明场景和期望行为。团队会定期查看并参与讨论。确认方向后，在 Issue 里补充设计、实现细节和测试用例。
- **缺陷报告**。提供操作系统、开发语言版本、bk-cli 版本或提交 ID、脱敏日志和准确的复现步骤。尽量附上复现脚本或工具。

## 如何开始

1. Fork 仓库，同步上游 `master` 并从中创建分支，例如 `fix/query-encoding`。
2. 按[开发环境指南](develop-environment-guide.md)构建并运行测试。新增系统或操作时参考[扩展开发指南](develop-extension-guide.md)。
3. 遵循[蓝鲸开发规范](https://bk.tencent.com/docs/document/7.0/250/46218)，同步更新代码、注释、文档和测试。修复缺陷时应确保回归用例能在修复前复现问题。

## Git Commit 规范

提交信息和 PR 标题使用 `标记: 简短说明`，例如

```bash
git commit -m 'fix: 修复请求预览中查询参数重复编码的问题'
```

| 标记       | 说明            |
|----------|---------------|
| feat     | 新功能/特性开发      |
| fix      | 修复存在的 bug     |
| docs     | 添加/修改文档类内容    |
| style    | 修改注释，按代码规范格式化等 |
| refactor | 代码重构，架构调整     |
| perf     | 优化配置、参数、逻辑或功能 |
| test     | 添加/修改单元测试用例   |
| chore    | 调整构建脚本、任务等    |

## Pull Request

- 在本地验证受影响的命令，运行全部单元测试及[适用检查](../AGENTS.md#change-checklist)。
- 向 `master` [提交 PR](https://github.com/TencentBlueKing/bk-cli/pulls) 并关联 Issue。让一次修复包含相关实现、测试和使用说明，整理重复提交。
- 大功能可拆成多个独立 PR，每一步都保持现有功能可用。蓝鲸团队审查通过后合入 `master`。
