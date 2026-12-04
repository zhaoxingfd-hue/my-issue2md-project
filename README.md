# issue2md

把公开 GitHub 仓库的 **Issue / Pull Request / Discussion** 一键归档为一份结构化的 GitHub Flavored Markdown 文档。

## 项目简介 (Overview)

`issue2md` 是一个用 Go 编写的命令行工具：输入一个公开 GitHub 仓库的 Issue、Pull Request 或 Discussion 的 https URL，工具从 URL 路径自动识别类型，将"讨论过程"（主楼描述 + 全部评论、Review、嵌套回复）转换为一份带 YAML frontmatter 的 GFM 文档，输出到 stdout 或指定文件。

产品定位是归档"发生了什么对话"——只归档主楼与全部讨论内容，**不**包含 PR 的 diff 与 commits 历史。

设计原则（详见 [constitution.md](constitution.md) 与 [specs/](specs/)）：

- **仅标准库**：`net/http` / `encoding/json` / `flag` / `log/slog` 等，零第三方依赖
- **fail-fast**：失败立即退出，透传 GitHub API 的错误信息，不重试、不退避
- **原子输出**：先全量拉取并在内存中组装，最后一次性写出；任何环节失败，stdout 保持零字节、输出文件不产生半成品

## 核心特性 (Features)

- **URL 自动识别**：从 URL 路径直接判断 Issue / PR / Discussion，无需手动指定类型；用 Issue URL 指向实际为 PR 的编号时（两者共用编号空间），识别到响应含 `pull_request` 字段后自动按 PR 流程处理
- **统一时间线**：普通评论、PR 行内评论、Review 结论（仅收录含正文的）、Discussion 嵌套回复全部进入同一条时间线，按时间正序渲染，不做任何分组
- **Discussion 答案标记**：被标记为 Answer 的回复带 `✅` 标注
- **YAML Frontmatter**：`title` / `type` / `number` / `author` / `created_at` / `state`（PR 已合并时为 `merged`）/ `url` / `labels`，可直接供 Hugo、Jekyll 等工具解析
- **可选渲染开关**：Reactions emoji 统计行、@用户名转主页链接（见下文 Flags）
- **认证安全**：Token 仅经环境变量 `GITHUB_TOKEN` 注入，不提供 `--token` 参数，避免密钥进入 shell 历史
- **全量分页**：`per_page=100`，依据 `Link` header 串行追页直到取完，评论全量收录无截断
- **可预测的退出码**：0 / 1 / 2 / 3 四种契约（见下文），便于脚本集成

## 安装指南 (Installation)

需要 **Go 1.27.4+** 或 **Docker**。

```bash
# 方式一：go install（模块发布到 GitHub 后可用）
go install github.com/bigwhite/issue2md/cmd/issue2md@latest

# 方式二：克隆仓库从源码构建
git clone https://github.com/bigwhite/issue2md.git
cd issue2md
make build          # 产物：bin/issue2md-cli 与 bin/issue2md-web
```

Docker 镜像的构建与运行见 [构建方法](#构建方法-building-from-source)。

## 使用方法 (Usage)

### 命令行格式

```
issue2md [flags] <github-url> [output-file]
```

| 参数 | 说明 |
|---|---|
| `<github-url>` | 必填。仅接受 `https://github.com` 的三种 URL 形态（见下表） |
| `[output-file]` | 可选。省略时输出到 **stdout**；若指向已存在的目录或路径不可写，报错退出（退出码 3） |

### Flags

| Flag | 默认 | 说明 |
|---|---|---|
| `-enable-reactions` | 关闭 | 在主楼和每条时间线条目末尾追加 Reactions 统计行（仅显示非零项），如 `**Reactions:** 👍 3 ❤️ 1`；支持 👍 👎 😄 🎉 😕 ❤️ 🚀 👀，未知 slug 原样显示 |
| `-enable-user-links` | 关闭 | 将用户名渲染为指向 GitHub 主页的链接（`[@octocat](https://github.com/octocat)`）；frontmatter 的 `author` 字段保持纯文本 |

### 支持的 URL 形态

| URL 形态 | 识别为 |
|---|---|
| `https://github.com/{owner}/{repo}/issues/{n}` | Issue |
| `https://github.com/{owner}/{repo}/pull/{n}` | Pull Request |
| `https://github.com/{owner}/{repo}/discussions/{n}` | Discussion |

不接受裸编号、`api.github.com` 形态或其他平台的 URL；无法解析时按用法错误退出（退出码 1）。

### 认证

Token 只通过环境变量 `GITHUB_TOKEN` 提供（请求头 `Authorization: Bearer <token>`）；未设置时匿名访问公开仓库。为避免密钥进入 shell 历史，**不提供 `--token` flag**。

### 示例

```bash
# 输出到 stdout
issue2md https://github.com/golang/go/issues/1

# 开启全部渲染开关
issue2md -enable-reactions -enable-user-links https://github.com/ant-design/ant-design/discussions/28261

# 保存到文件
issue2md https://github.com/octocat/hello-world/pull/42 out.md

# 携带认证 Token
GITHUB_TOKEN=ghp_xxx issue2md -enable-user-links https://github.com/octocat/hello-world/pull/42 out.md

# 管道衔接其他工具
issue2md https://github.com/golang/go/issues/1 | pandoc -f gfm -t html

# Docker（镜像内二进制名为 issue2md）
docker run --rm issue2md:latest https://github.com/ant-design/ant-design/discussions/28261 > archive.md
```

### 输出格式

文档由 `YAML frontmatter → # 标题 → 归档来源引用行 → ## 📄 主楼 → ## 💬 时间线 (N 条)` 组成。以下是一个 PR（开启全部 Flag 时）的输出示例：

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

### 💬 [@octocat](https://github.com/octocat) · 2026-01-15 10:20 UTC（行内评论）

```diff
@@ -12,6 +12,9 @@ func Parse(s string) *Node {
```

> 直接返回 nil 会不会影响上游调用方？

### 📋 [@alice](https://github.com/alice) · 2026-01-15 11:00 UTC（Review：Changes Requested）

> 需要补充一个针对空输入的测试用例。
````

条目的类型差异通过标题行标注，全部条目按时间正序排列：

- **普通评论**：`### 💬 @user · 时间`
- **Discussion 回复**：标题行带 `↩ 回复 @父评论作者`，同样进入时间线正序位置
- **已标记为答案**：标题行首加 `✅`，正文首行加 `> ✅ **已被标记为答案**`
- **PR 行内评论**：标题行带 `（行内评论）`，正文先渲染为 diff 代码块，再跟逐行引用块
- **Review 结论**：`### 📋 @user · 时间（Review：Approved | Changes Requested | Commented）`，正文渲染为引用块；不含正文的裸 Approve 不产生条目

评论正文 Markdown **原样保留**：不转义、不清洗、不重排；图片仅保留原始 URL，不下载。

### 退出码

| 退出码 | 场景 | stderr 输出 |
|---|---|---|
| 0 | 成功 | 无 |
| 1 | URL 无法解析 / 缺 URL / 未知 flag | 中文用法提示 + 具体原因 |
| 2 | API / 网络错误（404、限流、超时、5xx） | 透传 GitHub `message` + `owner/repo#n` + HTTP 状态码 |
| 3 | 写文件失败（目标是目录、无权限等） | 含路径与原因 |

单请求超时 30 秒，请求串行执行、不并发；任何错误立即退出，不重试。内部诊断日志经 `log/slog` 输出到 stderr，成功运行时 stderr 为空。

## 构建方法 (Building from Source)

所有构建与质量检查走 `Makefile`：

| 命令 | 说明 |
|---|---|
| `make` / `make test` | 运行全部测试（`go test -race ./...`），默认目标 |
| `make build` | 构建 CLI 与 Web 两个二进制，产物在 `bin/` |
| `make cli` | 仅构建 CLI → `bin/issue2md-cli` |
| `make web` | 仅构建 Web → `bin/issue2md-web`（Web 功能尚未实现，当前为可编译入口） |
| `make lint` | `golangci-lint run ./...` |
| `make fmt` / `make vet` | 格式化 / 静态检查 |
| `make docker-build` | 构建 Docker 镜像，默认 tag `issue2md:latest`，可用 `DOCKER_IMAGE=issue2md:v1.0.0` 覆盖 |
| `make clean` | 清理 `bin/` 与旧版根目录产物 |

> **Windows 注意**：`make test` 会为 `-race` 注入 `CGO_ENABLED=1`，本机需已安装 gcc；该设置仅经 make 注入子进程环境，不修改全局 `go env`。

### Docker

镜像采用多阶段构建：builder 阶段基于 `golang:1.27.4-alpine` 以 `CGO_ENABLED=0` 静态编译（`-trimpath -ldflags="-s -w"`）；运行阶段为 `gcr.io/distroless/static-debian12:nonroot`——不含 shell 和包管理器，内置访问 GitHub HTTPS API 所需的 CA 证书，以 UID/GID 65532 的非 root 用户运行。

```bash
make docker-build                                 # 构建为 issue2md:latest
make docker-build DOCKER_IMAGE=issue2md:v1.0.0    # 指定 tag

docker run --rm -e GITHUB_TOKEN issue2md:latest <github-url> [output-file]
```

## 项目结构

```
cmd/issue2md/        CLI 进程入口（仅装配，无业务逻辑）
cmd/issue2mdweb/     Web 进程入口（未来版本占位）
internal/parser/     URL 解析与类型识别
internal/config/     配置管理（flag 解析；Token 由 cli 层经 getenv 注入）
internal/github/     GitHub REST 获取层（认证、分页、错误透传；持有领域类型）
internal/converter/  GFM 渲染层（frontmatter + 统一时间线）
internal/cli/        CLI 流程编排（stdout/stderr/环境变量显式注入）
specs/               需求与设计文档（001-core-functionality）
```

依赖方向单向：`cmd → cli → parser/config/github/converter`，获取层与渲染层不感知 CLI 概念，为未来 Web 版（复用获取层 + 渲染层）预留了调用点。

## 相关文档

- [constitution.md](constitution.md) — 项目开发宪法（简单性优先、测试先行、明确性）
- [specs/001-core-functionality/spec.md](specs/001-core-functionality/spec.md) — 核心功能需求规格（含输出格式与验收标准）
