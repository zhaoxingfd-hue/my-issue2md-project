# api-sketch — 包接口草图 (001-core-functionality)

> **版本**: v0.1 参考稿
> **日期**: 2026-12-02
> **性质**: 后续开发的接口参考。签名允许在 TDD 过程中微调，**以测试为准**。

---

## 0. 依赖图与设计决策

```
parser ──────────────┐（叶子，无依赖）
config ──────────────┤（叶子，无依赖）
                     │
github → parser      │（获取层；持有领域类型）
converter → github   │（渲染层，纯函数无 I/O）
cli → parser, config, github, converter
cmd/issue2md → cli
cmd/issue2mdweb → github + converter（未来 US5，绕过 cli）
```

**决策记录**：

- **D-A1**: spec §4.1 原设想的共享模型并入 `internal/github`——领域类型与 API JSON 响应结构几乎重合，避免维护两套结构体（宪法 1.3 反过度工程）。若未来 Web 层需要中立模型，再抽取 `internal/model`，届时函数签名不变。
- **D-A2**: `converter` 是纯函数渲染层，**不感知 stdout / 文件 / flag**（spec §4.1 的 Web 复用点）；输出写入由 `internal/cli` 负责。
- **D-A3**: 排序责任在 `github.Fetch`（返回已按时间正序的 `Entries`，对应 TC-08），`converter` 不再排序——单一职责。

## 1. internal/parser

```go
package parser

type Kind string

const (
	KindIssue       Kind = "issue"
	KindPullRequest Kind = "pull_request"
	KindDiscussion  Kind = "discussion"
)

// Target 是一次转换的目标对象。
type Target struct {
	Owner  string
	Repo   string
	Number int
	Kind   Kind
}

// ParseURL 解析 spec §3.2 定义的三种合法 URL 形态；
// 其余一切形态（裸编号、api.github.com、非 GitHub 域名）返回包装了 ErrInvalidURL 的错误。
func ParseURL(rawURL string) (Target, error)

var ErrInvalidURL = errors.New("invalid github url")
```

测试映射：TC-01、TC-03（表格驱动）。

## 2. internal/config

```go
package config

// Config 汇总一次运行所需的全部输入（宪法 3.2：显式注入，无全局变量）。
type Config struct {
	URL             string // 位置参数 1
	OutputFile      string // 位置参数 2；为空表示 stdout
	Token           string // 仅来自环境变量 GITHUB_TOKEN；可为空（匿名）
	EnableReactions bool   // -enable-reactions
	EnableUserLinks bool   // -enable-user-links
}

// Load 解析 args（通常为 os.Args[1:]）与环境变量，构造 Config。
// 内部使用 flag.NewFlagSet(..., flag.ContinueOnError)，
// 不用 ExitOnError——退出码统一由 cli 层控制（spec §4.2）。
func Load(args []string) (Config, error)
```

## 3. internal/github（重点）

领域类型与获取层同居一包（决策 D-A1）。

```go
package github

// Main 是主对象的统一视图：Issue/PR/Discussion 的元数据字段高度重合，
// 统一为一个结构体而非三套（宪法 1.3）。
type Main struct {
	Kind      parser.Kind
	Number    int
	Title     string
	Body      string
	Author    string
	CreatedAt time.Time
	State     string   // open | closed | merged（PR 由 merged 字段推导，spec §3.5）
	Labels    []string // Discussion 无则 nil，frontmatter 中省略
}

type Reaction struct {
	Slug  string // +1, -1, laugh, hooray, confused, heart, rocket, eyes（spec §3.6）
	Count int
}

// EntryKind 区分统一时间线中条目的渲染形态（spec §3.4）。
type EntryKind string

const (
	EntryComment EntryKind = "comment"        // 普通评论
	EntryReply   EntryKind = "reply"          // Discussion 回复（ReplyTo 非空）
	EntryInline  EntryKind = "inline_comment" // PR 行内评论（DiffHunk 非空）
	EntryReview  EntryKind = "review"         // PR Review 结论，仅收录含正文的
)

// Entry 是统一时间线的一条条目。
type Entry struct {
	Kind        EntryKind
	Author      string
	At          time.Time
	Body        string
	ReplyTo     string   // EntryReply：父评论作者（spec §3.4 ↩ 标注）
	DiffHunk    string   // EntryInline：代码上下文（spec §3.4 / TC-09）
	ReviewState string   // EntryReview：APPROVED | CHANGES_REQUESTED | COMMENTED
	IsAnswer    bool     // Discussion 已标记答案（S2 已验证：answer_html_url 锚点匹配评论 id，spec §7）
	Reactions   []Reaction
}

// Document 是获取层的完整输出、渲染层的完整输入。
type Document struct {
	Main    Main
	Entries []Entry // 已按时间正序排列（决策 D-A3，TC-08）
}

type Client struct{ /* 内部字段：baseURL、token、*http.Client */ }

// NewClient 构造客户端。
//   - baseURL 为空时使用 https://api.github.com（生产）；httptest 集成测试注入测试服务地址
//   - hc 为 nil 时使用默认 *http.Client（单请求 30s 超时，spec §3.3）
func NewClient(token, baseURL string, hc *http.Client) (*Client, error)

// Fetch 拉取主对象与全部对话条目，行为契约：
//   - 按 Target.Kind 选择端点；Issue 响应含 pull_request 字段时改走 PR 流程（spec §3.2，TC-02）
//   - per_page=100，依据 Link header 追页，全量无截断（spec §3.3，TC-07）
//   - 请求串行，支持 ctx 取消
//   - fail-fast 不重试（spec §3.3）：
//       404 → ErrNotFound；403/429 → ErrRateLimited；
//       GitHub 返回的 message 原文经 %w 包装透传（spec §4.2，TC-04/05）
func (c *Client) Fetch(ctx context.Context, t parser.Target) (Document, error)

var (
	ErrNotFound    = errors.New("not found")
	ErrRateLimited = errors.New("rate limited")
)
```

测试映射：TC-02/04/05/06/07/15（httptest，真实 HTTP，无 mock 框架——宪法 2.3）。

## 4. internal/converter（重点）

```go
package converter

type Options struct {
	EnableReactions bool // spec §3.6
	EnableUserLinks bool // spec §3.6
}

// Convert 渲染完整 GFM 文档：YAML frontmatter + 主楼 + 统一时间线（spec §5）。
// 纯函数，无 I/O、无时间感知（决策 D-A2）；输入已排序，本包不再排序（决策 D-A3）。
func Convert(doc github.Document, opt Options) string
```

非导出辅助函数（全部表格驱动覆盖）：`buildFrontmatter`（TC-17）、`renderEntry`（TC-09/10/11/12/13/18）、`reactionsLine`、`userRef`。

**注意**：frontmatter 为手工构造的 YAML（标准库无 yaml 包，宪法 1.2 不引第三方），字符串字段用 `strconv.Quote` 安全引用，防止标题中的引号/换行破坏结构。

## 5. internal/cli 与 cmd

```go
package cli

// Run 编排全流程：Load 配置 → ParseURL → Fetch → Convert → 输出。
// 返回进程退出码（spec §4.2：0 成功 / 1 用法 / 2 API / 3 写文件）。
// stdout、stderr、getenv 全部由参数注入，无全局状态（宪法 3.2），可端到端集成测试。
func Run(args []string, stdout, stderr io.Writer, getenv func(string) string) int
```

```go
// cmd/issue2md/main.go 预期全部内容：
func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}
```

**写文件的原子性**（TC-15/16）：仅在 Convert 全量成功后写文件；先写同目录临时文件再 `os.Rename`，任何失败不残留半成品。

## 6. Spike 对接口的影响

| Spike | 影响 |
|---|---|
| S1（Discussion 回复端点） | 仅影响 `github.Fetch` 内部实现，`Entry.ReplyTo` 对外契约不变 |
| S2（已标记答案字段） | ✅ REST 可得：Discussion 元数据 `answer_html_url` 锚点匹配评论 id；保留 `Entry.IsAnswer` 与 TC-11 |
