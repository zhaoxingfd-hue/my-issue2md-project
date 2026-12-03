# issue2md 核心功能需求规格 (001-core-functionality)

> **版本**: v1.0（需求冻结）
> **日期**: 2026-12-02
> **范围**: MVP——单 URL 转换，仅公开 GitHub 仓库

---

## 1. 概述

`issue2md` 是一个 Go 编写的命令行工具：输入一个公开 GitHub 仓库的 **Issue / Pull Request / Discussion** URL，自动识别类型，将"讨论过程"（主楼描述 + 全部评论）转换为一份 **GitHub Flavored Markdown (GFM)** 文档，输出到 stdout 或指定文件。

**产品定位**：归档"发生了什么对话"。不归档代码变更（PR 的 diff、commits 历史不在范围内）。

## 2. 用户故事

**CLI（本期实现）**

- **US1**: 作为开发者，我想输入一个公开 Issue 的 URL，把主楼和全部评论转换为一份 Markdown 文件，以便归档和离线阅读。
- **US2**: 作为开发者，我想输入一个 PR 的 URL，归档其描述与全部讨论（含 Review 行内评论），且不包含任何 diff / commits 信息。
- **US3**: 作为开发者，我想输入一个 Discussion 的 URL，归档其主楼、评论与嵌套回复，并看到哪条回复被标记为答案。
- **US4**: 作为脚本使用者，我想让结果默认输出到 stdout，以便用管道衔接其他工具。

**Web（未来版本，本期不实现）**

- **US5（未来）**: 作为用户，我想在网页上粘贴一个 Issue/PR/Discussion URL，页面预览转换结果并提供 .md 下载（对应 `Makefile` 的 `make web` 目标）。本期架构必须为此预留复用点（见 §4.1）。

## 3. 功能性需求

### 3.1 CLI 接口

```
issue2md [flags] <url> [output_file]

Flags（Go flag 包风格）:
  -enable-reactions     在主楼和每条时间线条目下方显示 Reactions 统计（默认关闭）
  -enable-user-links    将用户名渲染为指向其 GitHub 主页的链接（默认关闭）
```

- 不提供 `output_file` 时，默认打印到 **stdout**。
- `output_file` 为位置参数：必须是文件路径；若指向已存在的目录或路径不可写，报错退出（退出码 3）。
- **Token 只通过环境变量 `GITHUB_TOKEN` 获取，禁止提供 `--token` 参数**（防止密钥进入 shell 历史）。

### 3.2 URL 自动识别（核心体验）

用户**不需要手动指定类型**，工具解析 URL 路径自动判断：

| URL 形态 | 识别为 |
|---|---|
| `https://github.com/{owner}/{repo}/issues/{n}` | Issue |
| `https://github.com/{owner}/{repo}/pull/{n}` | PR |
| `https://github.com/{owner}/{repo}/discussions/{n}` | Discussion |

- URL 路径即类型来源，不做探测式识别。
- 用户用 Issue URL 指向实际是 PR 的编号时（GitHub 中两者共用编号空间）：识别出响应含 `pull_request` 字段后，按 **PR** 流程获取并渲染。
- 不接受裸编号、`api.github.com` 形态或其他平台的 URL；无法解析 → 用法错误（退出码 1）。

### 3.3 数据获取与认证

仅使用 GitHub REST API v3，仅标准库 `net/http`：

| 类型 | 元数据端点 | 评论端点 |
|---|---|---|
| Issue | `GET /repos/{owner}/{repo}/issues/{n}` | `GET .../issues/{n}/comments` |
| PR | `GET /repos/{owner}/{repo}/pulls/{n}` | 时间线评论 `GET .../issues/{n}/comments`；行内评论 `GET .../pulls/{n}/comments`；Review 结论 `GET .../pulls/{n}/reviews` |
| Discussion | `GET /repos/{owner}/{repo}/discussions/{n}` | `GET .../discussions/{n}/comments`（✅ S1 已验证：单一列表端点平铺含全部回复，`parent_id` 指向父评论 id，按 `created_at` 正序交错；见 §7 S1） |

**认证**：
- 环境变量 `GITHUB_TOKEN` 非空时，请求携带 `Authorization: Bearer <token>`；为空时匿名访问。
- 不读取任何其他认证来源。

**分页**：`per_page=100`，依据 `Link` header 追页直到取完。**评论全量获取，无截断。**

**失败策略（fail-fast，不做重试）**：
- 任何 HTTP 错误、网络错误 → 立即失败退出，**直接透传 GitHub API 返回的 `message` 错误信息**到 stderr，附最小上下文（`owner/repo#n` + HTTP 状态码）。
- 限流（403/429）：同样透传 GitHub 的错误信息（如 `API rate limit exceeded ...`），不自动重试、不等待。
- 单请求超时 30 秒。
- 请求串行执行，不并发。

### 3.4 排序与时间线结构（统一时间线规则）

**所有对话内容进入同一条时间线，按时间正序（升序）渲染，不做任何分组**：

| 条目类型 | 来源 | 时间戳字段 |
|---|---|---|
| 普通评论 | Issue / PR / Discussion comments | `created_at` |
| 行内评论（PR Review Comment） | `.../pulls/{n}/comments` | `created_at` |
| Review 结论 | `.../pulls/{n}/reviews`，**仅收录含正文的**；无正文的（如裸 Approve）不产生条目 | `submitted_at` |
| Discussion 回复 | 父评论的回复 | `created_at` |

- Discussion 回复不独立排序：以 `↩ 回复 @父评论作者` 标注的形式**同样进入时间线**按时间正序排列。
- 各条目的类型差异通过条目标题后缀标注（见 §5 示例），不改变统一结构。

### 3.5 输出内容规则

**必须包含**：标题、作者、创建时间、状态、主楼内容、全部评论。

**YAML Frontmatter**（文件头部，供 Hugo/Jekyll 等工具解析）：

```yaml
---
title: "<标题>"
type: issue | pull_request | discussion
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open | closed | merged      # PR 时若 merged 为 true 则输出 merged
url: "https://github.com/{owner}/{repo}/issues/42"
labels: ["bug", "help-wanted"]     # Issue / PR 有则输出；Discussion 无此字段则省略
---
```

**正文结构**：`# {标题}` → 归档来源引用行 → `## 📄 主楼` → 分隔线 → `## 💬 时间线 (N 条)`（N 为全部条目数）。

**Discussion 已解答标记**：被标记为 Answer 的条目，在其标题行加 `✅` 并在正文首行加 `> ✅ **已被标记为答案**`（获取方式见 §7 附注；若 API 不可得则 v1 不展示）。

**原子输出**：先全量拉取并在内存中组装，最后一次性写出。任何环节失败：stdout 保持零字节；`output_file` 不创建、不残留半成品。

### 3.6 可选 Flag 行为

- `-enable-reactions`：主楼和每条时间线条目末尾追加 `**Reactions:** 👍 3 ❤️ 1`（仅显示非零项）。slug→emoji 映射：`+1`→👍 `-1`→👎 `laugh`→😄 `hooray`→🎉 `confused`→😕 `heart`→❤️ `rocket`→🚀 `eyes`→👀；未知 slug 原样显示。
- `-enable-user-links`：所有用户名渲染为 `[@octocat](https://github.com/octocat)`（frontmatter 的 `author` 字段保持纯文本）。

### 3.7 内容保真原则

- 评论正文 Markdown **原样保留**：不转义、不清洗、不重排；图片仅保留原始 URL，不下载。
- 用户正文含 `###`、`---` 等标记可能与模板结构串扰——已知限制，接受（简单性优先）。

## 4. 非功能性需求

### 4.1 架构解耦

核心逻辑全部放在 `internal/` 下（标准 Go 项目布局），分三层单向依赖：

```
cmd/issue2md          CLI 入口（仅参数解析与装配）
cmd/issue2mdweb       Web 入口（未来 US5 占位）
internal/parser       URL 解析与类型识别
internal/config       配置管理（flag + GITHUB_TOKEN）
internal/github       GitHub REST 获取层（认证、分页、透传错误；持有领域类型）
internal/converter    GFM 渲染层（frontmatter + 统一时间线）
internal/cli          CLI 流程编排（stdout/stderr/环境变量显式注入）
web/                  Web 模板与静态资源（未来 US5 占位）
```

- 依赖方向：`cmd → cli → parser/config/github/converter`、`github → parser`、`converter → github`，禁止反向。共享数据模型（Main/Entry 等）由 `internal/github` 持有——领域类型与 API JSON 结构重合，避免两套结构体（宪法 1.3）。
- **Web 版（US5）复用点**：未来 Web 界面直接调用 `githubapi` + `render`，不经过 `cmd`。获取层与渲染层不得引入 CLI 概念（不感知 stdout / flag）。
- 所有依赖（token、HTTP client、输出目标）通过函数参数或结构体字段**显式注入**，禁止全局变量传递状态（宪法 3.2）。

### 4.2 错误处理

- 错误传递一律 `fmt.Errorf("...: %w", err)` 包装（宪法 3.1），调用链顶层统一输出。
- fail-fast：无重试、无退避、无队列。
- 退出码契约：

| 场景 | stderr | 退出码 |
|---|---|---|
| 成功 | 无 | 0 |
| URL 无法解析 / 缺 URL / 未知 flag | 中文用法提示 + 具体原因 | 1 |
| API / 网络错误（404、限流、超时、5xx） | 透传 GitHub `message` + `owner/repo#n` + HTTP 状态码 | 2 |
| 写文件失败（目录、无权限等） | 含路径与原因 | 3 |

- 内部诊断日志使用 `log/slog` 输出到 stderr（如所请求的端点与页码）；用户面向的错误信息为中文。

### 4.3 工程约束

- **仅标准库**：`net/http`、`encoding/json`、`flag`、`os`、`fmt`、`log/slog` 等，不引入第三方依赖（宪法 1.2）。
- 测试遵循宪法 §2：表格驱动单元测试优先；API 交互用 `httptest`（标准库真实 HTTP 服务）做集成测试，不用 mock 框架。
- 构建走 `Makefile`（`make test` / `make build`）。

## 5. 输出格式示例

**完整示例（PR，开启全部 Flag 时的形态）**：

````markdown
---
title: "Fix nil pointer dereference in parser"
type: pull_request
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: merged
url: "https://github.com/octocat/hello-world/pull/42"
labels: ["bug"]
---

# Fix nil pointer dereference in parser

> 归档自：[octocat/hello-world#42](https://github.com/octocat/hello-world/pull/42) · [@octocat](https://github.com/octocat) · 2026-01-15 08:00 UTC

## 📄 主楼 — [@octocat](https://github.com/octocat) · 2026-01-15 08:00 UTC

解析器在输入为空时会发生空指针解引用，本 PR 增加了前置校验。

**Reactions:** 👍 3 ❤️ 1

---

## 💬 时间线 (3 条)

### 💬 [@hubot](https://github.com/hubot) · 2026-01-15 09:30 UTC

我 reproduce 了这个问题，确认在 v1.2.0 上存在。

**Reactions:** 👎 1

### 💬 [@octocat](https://github.com/octocat) · 2026-01-15 10:20 UTC（行内评论）

```diff
@@ -12,6 +12,9 @@ func Parse(s string) *Node {
 	if len(s) == 0 {
-		return p.nodes[0]
+		return nil
 	}
```

> 直接返回 nil 会不会影响上游调用方？

### 📋 [@alice](https://github.com/alice) · 2026-01-15 11:00 UTC（Review：Changes Requested）

> 需要补充一个针对空输入的测试用例。
````

**Discussion 片段差异**（仅展示不同的条目形态）：

````markdown
### 💬 [@alice](https://github.com/alice) · 2026-03-01 10:00 UTC

推荐使用方案 A。

### ✅ 💬 [@bob](https://github.com/bob) · 2026-03-01 12:30 UTC ↩ 回复 @alice

> ✅ **已被标记为答案**

同意，方案 A 已验证可行。
````

（`✅` = 已被标记为答案；`↩` = 回复关系标注；未开启对应 Flag 时，用户名显示为 `@octocat` 纯文本且无 Reactions 行。）

## 6. 验收标准（测试 Case）

| # | Case | 预期 | 验证方式 |
|---|---|---|---|
| TC-01 | 传入 `/issues/1`、`/pull/2`、`/discussions/3` 三种合法 URL | 类型分别识别为 issue / pull_request / discussion | 表格驱动单测 |
| TC-02 | Issue URL 指向实际是 PR 的编号 | 响应含 `pull_request` 字段 → 按 PR 流程渲染 | httptest |
| TC-03 | 裸编号 `123`、非 GitHub URL、缺 URL、未知 flag | 退出码 1，stderr 中文提示 | 集成测试 |
| TC-04 | API 返回 404 | 退出码 2，stderr 透传 GitHub `message` + `owner/repo#4` | httptest |
| TC-05 | API 返回 403（限流） | 退出码 2，透传限流信息，无重试请求（请求数=1） | httptest |
| TC-06 | 设置 `GITHUB_TOKEN` 后请求 | 请求头含 `Authorization: Bearer <token>`；未设置则无该头 | httptest |
| TC-07 | 评论跨 2 页（Link header） | 全量收录、无遗漏、无截断 | httptest |
| TC-08 | 评论 / 行内评论 / Review 结论混合 | 统一时间线、时间正序、无分组 | 表格驱动单测 |
| TC-09 | 行内评论含 `diff_hunk` | 渲染为 ```diff 代码块 + 正文引用块 | 表格驱动单测 |
| TC-10 | Discussion 回复 | 条目标题带 `↩ 回复 @父作者`，位于时间线正序位置 | 表格驱动单测 |
| TC-11 | 含已标记答案的 Discussion | 该条目带 `✅` 标记（✅ S2 已验证可得，见 §7） | 表格驱动单测 |
| TC-12 | `-enable-reactions` | 非零项渲染为 emoji 统计行；缺省时不渲染 | 表格驱动单测 |
| TC-13 | `-enable-user-links` | 用户名渲染为主页链接，frontmatter `author` 保持纯文本 | 表格驱动单测 |
| TC-14 | 提供 `output_file` / 不提供 | 写完整文件 / 打印 stdout | 集成测试 |
| TC-15 | 转换中途 API 失败 | stdout 零字节；`output_file` 不产生半成品；退出码 2 | httptest |
| TC-16 | `output_file` 指向已存在目录 | 退出码 3，stderr 含路径原因 | 集成测试 |
| TC-17 | 输出 frontmatter | 可被 YAML 解析，字段齐全（title/type/number/author/created_at/state/url） | 表格驱动单测 |
| TC-18 | 评论正文含 `###`、图片链接 | 正文原样保留，不转义、图片仅保留 URL | 表格驱动单测 |

## 7. 附：实现期待验证项（TDD spike，验证后回填本文档）

| # | 待验证项 | 说明 |
|---|---|---|
| S1 | Discussion 嵌套回复的 REST 获取端点 | ✅ 已验证（2026-12-03，T2.1 实测；原引用 golang/go#47203 有误，T4.6 更正并经 ant-design/ant-design/discussions/28261 冒烟复核成立）：独立 replies 端点 `GET .../comments/{c}/replies` 不存在（404，路由级）；回复经主评论列表**平铺返回**——`parent_id` 指向父评论全局 id（顶级评论为 null），列表按 `created_at` 正序交错，每条含 `child_comment_count`；分页 Link header 机制同 TC-07。§3.3 已按此回填 |
| S2 | Discussion"已标记答案"是否可从 REST 获取 | ✅ 已验证（2026-12-03，T2.2，ant-design/ant-design#28261 实测）：评论对象无直接 answer 字段，但 Discussion 元数据携带 `answer_html_url`（锚点 `#discussioncomment-175101`）+ `answer_chosen_at` + `answer_chosen_by`；锚点 id 与平铺评论列表中的评论 `id=175101` 精确匹配（评论 `html_url` 亦完全一致），即定位答案条目。**裁决：保留 `Entry.IsAnswer` 与 TC-11** |
