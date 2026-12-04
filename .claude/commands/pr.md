---
description: 以项目维护者角色整合分支全部变更，撰写面向审查者的 PR 描述，并完成 push 与 PR 创建。
argument-hint: [补充说明，可纳入 PR 描述]
allowed-tools: Bash(git status:*), Bash(git diff:*), Bash(git log:*), Bash(git push:*), Bash(git ls-remote:*), Bash(gh pr:*), Bash(gh auth:status), Bash(make:test), Read, Grep, Glob
---

扮演本项目的维护者（资深 Go 工程师）。基于当前分支相对 `main` 的全部工作，撰写一份面向团队其他审查者的 PR 描述，并完成 push 与 PR 创建。用户通过 `$1` 提供的补充说明（如 `fix/merged-pr-error-handling 补充了限流透传测试`）应纳入 PR 描述。

请执行以下步骤：

1. **信息收集**：
   - 运行 `git status --short`、`git log --oneline main..HEAD`、`git diff main...HEAD --stat`，掌握分支全貌；
   - 若工作区存在未提交变更，先向用户确认如何处理（提交或保留），不要把未提交内容悄悄带进 PR；
   - 按需阅读 `specs/001-core-functionality/spec.md`（核心用户故事）、`README.md`、`Makefile` 与相关源码，确保描述与代码一致。

2. **提交前自检**：运行 `make test`。若测试失败，报告失败原因并停止，不要 push。

3. **Push**：`git push -u origin HEAD`。禁止 force push；若远端分支已存在且被拒绝，报告原因并询问用户，不要自行重试。

4. **撰写 PR 描述**（中文 Markdown，面向团队其他审查者），必须包含以下四个部分：

   - `## 背景 (Context)`：这个 PR 解决什么问题、为什么现在做；引用 `spec.md` 中的核心用户故事（如 US1–US4）作为需求锚点；
   - `## 实现方案 (Implementation)`：概述实现思路与关键模块的职责划分（例如 `internal/github` 获取层与 `internal/converter` 渲染层的单向依赖），点到为止，不复述代码；
   - `## 测试 (Testing)`：说明 TDD 流程与测试形态（表格驱动单测 + `httptest` 集成测试，无 mock 框架），给出测试运行方式；
   - `## 如何手动验证 (How to Verify)`：给出审查者可逐条复制执行的步骤——检出分支、`make build`、运行示例命令（使用真实可用的示例 URL 与预期输出形态）、运行 `make test` 自验。

   撰写要求：
   - 从收集到的真实变更（提交列表、diff、代码）出发，不编造未实现的功能；
   - 术语与项目文档一致（统一时间线、原子输出、frontmatter、fail-fast 等）；
   - 描述末尾追加一行：`🤖 Generated with [Claude Code](https://claude.com/claude-code)`。

5. **创建 PR**：
   - 先用 `gh pr view --json url` 检查当前分支是否已有 PR：已存在则把描述写入临时文件后执行 `gh pr edit --body-file <文件>` 更新；不存在则执行 `gh pr create --base main --title <标题> --body-file <文件>`；
   - 多行描述一律先写入临时文件再经 `--body-file` 传入，不要在命令行内嵌多行文本（Windows 转义问题）；
   - PR 标题遵循 Conventional Commits 风格概括整条分支的主旨；
   - 若 `gh` 不可用或未登录，停止并提示用户运行 `gh auth login`，不要改用其他方式创建。

6. **汇报**：输出 PR 标题与链接，并简要说明四个部分分别覆盖了哪些变更。只创建 PR，不执行合并操作。

请使用中文完成 PR 描述与汇报。
