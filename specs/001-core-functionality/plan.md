# issue2md 核心功能技术实现方案 (001-core-functionality)

> **版本**: v1.0
> **日期**: 2026-12-02
> **依据**: `spec.md` v1.0（需求冻结） + `constitution.md` v1.0 + `api-sketch.md` v0.1
> **性质**: 实现蓝图。签名细节以 `api-sketch.md` 为参考、以 TDD 产出的测试为准。

---

## 1. 技术上下文总结 (Tech Context)

| 维度 | 选型 | 说明 |
|---|---|---|
| 语言 | Go | 仓库 `go.mod` 已声明 `go 1.27.4`，为实际工具链下限；代码仅使用标准库中早已稳定的 API（`net/http`、`encoding/json`、`flag`、`os`、`fmt`、`errors`、`time`、`strconv`、`io`、`context`、`log/slog`） |
| Web 框架 | **无**，仅标准库 `net/http` | 本期无 Web 实现（US5 占位）；未来 Web 版也直接用 `net/http` + `html/template`（宪法 1.2） |
| GitHub API 客户端 | **无第三方库**，手写 REST API v3 客户端 | 见 §2 裁决记录 D-P1；认证、分页、错误透传均由 `internal/github` 显式实现（spec §3.3） |
| Markdown 输出 | **无第三方库**，手工构造 GFM | frontmatter 为手工 YAML（标准库无 yaml 包），字符串字段用 `strconv.Quote` 安全引用（api-sketch §4） |
| 数据存储 | **无数据库** | 全部数据经 API 实时获取，内存组装后一次性写出（spec §3.5 原子输出） |
| 测试 | 标准库 `testing` + `httptest` | 表格驱动优先；API 集成测试用真实 HTTP 服务，不用 mock 框架（宪法 §2） |
| 构建 | `Makefile` | `make test` / `make build`（`make web` 为未来占位） |
| 依赖 | `go.mod` 零 `require` | 交付后以 `go.mod` 中无第三方依赖作为合宪性硬检查点 |

### 1.1 技术选型裁决记录（本方案与原始指令的差异说明）

**D-P1（API 技术栈）**：原始任务指令提出 `google/go-github` + GraphQL API v4。经审查否决，理由如下，已获项目所有者确认（2026-12-02）：

1. **事实性错误**：`google/go-github` 是 REST v3 客户端，本身不支持 GraphQL；Go 生态的 GraphQL v4 客户端是 `shurcooL/githubv4`。原约束组合实际不存在。
2. **违反冻结 spec**：spec §3.3 明文"仅使用 GitHub REST API v3，仅标准库 `net/http`"；§4.3 明文"不引入第三方依赖"。18 个验收用例（TC-05 限流请求数、TC-07 Link header 分页、TC-15 原子输出）全部绑定 REST 语义，换栈需重写。
3. **违反宪法**：1.2 标准库优先、1.1 YAGNI（REST v3 已覆盖 spec 全部数据需求）。宪法治理条款效力高于单次会话指令。
4. **代价不对称**：GraphQL 唯一实质优势是原生解决 S2（Discussion 已标记答案）；spec 已为此预留砍掉路径（S2 若 REST 不可得则删 TC-11，YAGNI）。

GraphQL 作为 S2 兜底方案记录在 §8，仅当 S2 验证失败**且**产品决定保留 TC-11 时，才升级讨论修订 spec。

**D-P2（Go 版本）**：指令中 "Go >= 1.21.0" 与 CLAUDE.md ">= 1.24"、`go.mod` "1.27.4" 并存。以 `go.mod` 为实际下限；不在本方案中修改 `go.mod`（若确需支持 1.21 工具链，属独立变更，不在本 spec 范围）。

---

## 2. "合宪性"审查（逐条对照 constitution.md）

| 条款 | 审查结论 | 方案中的落实点 |
|---|---|---|
| **1.1 YAGNI** | ✅ 合规 | 仅实现 spec 明确要求：Web（US5）只留包骨架与复用点，不写实现；无数据库；S2 若 REST 不可得则删 `Entry.IsAnswer` 与 TC-11（api-sketch §6）；不做重试/退避/并发（spec §3.3 fail-fast） |
| **1.2 标准库优先** | ✅ 合规 | 全部功能由标准库承担（见 §1 表格）；`go.mod` 零第三方依赖是可机械验证的硬指标；`net/http` 承担 Web、`encoding/json` 承担解析 |
| **1.3 反过度工程** | ✅ 合规 | Issue/PR/Discussion 元数据统一为单一 `Main` 结构体、时间线统一为单一 `Entry`，不做三套类型体系；领域类型与 API JSON 结构重合并入 `internal/github`（D-A1），不建 `internal/model`；`converter` 为纯函数包，不为"可测试性"引入接口抽象（httptest 即可测真实依赖） |
| **2.1 TDD 铁律** | ✅ 合规 | §7 实施阶段以"失败的测试"开启每一步：M1 起每个里程碑的入口都是红测；验收用例 TC-01～TC-18 一一映射到包与测试方式 |
| **2.2 表格驱动** | ✅ 合规 | `parser`、`config`、`converter` 及 `github` 内排序逻辑全部采用表格驱动（test case 名即 TC 编号） |
| **2.3 拒绝 Mocks** | ✅ 合规 | API 交互全部走 `httptest.Server` 真实 HTTP（注入 `baseURL`，api-sketch `NewClient`）；不引入 mockery/testify 等框架 |
| **3.1 错误显式处理** | ✅ 合规 | 所有错误路径显式处理、一律 `fmt.Errorf("...: %w", err)` 包装；`ErrInvalidURL` / `ErrNotFound` / `ErrRateLimited` 哨兵错误供上层 `errors.Is` 判定退出码；GitHub `message` 原文透传不吞（spec §4.2） |
| **3.2 无全局变量** | ✅ 合规 | token 经 `config.Load` 从 `getenv` 注入函数参数；HTTP 超时/客户端为 `Client` 结构体字段；`cli.Run(args, stdout, stderr, getenv)` 全参数注入；包级变量仅限不可变哨兵错误与常量（非状态传递，合宪） |
| **治理条款** | ✅ 合规 | 本方案即按宪法优先原则修订原始指令（D-P1/D-P2）的产物 |

---

## 3. 项目结构细化

### 3.1 目录与职责

```
cmd/issue2md/          CLI 入口。仅一行式装配：os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))。
                       禁止业务逻辑（spec §4.1）。
cmd/issue2mdweb/       Web 入口占位（US5）。本期仅 .gitkeep，不写代码。
internal/parser/       URL 解析与类型识别。叶子包，无依赖。持有 Kind、Target、ErrInvalidURL。
internal/config/       配置管理。叶子包，无依赖。flag.NewFlagSet(ContinueOnError) + GITHUB_TOKEN → Config。
internal/github/       GitHub REST 获取层 + 领域类型（D-A1）。职责：认证头、per_page=100 与 Link header
                       分页、30s 超时、串行请求、fail-fast 错误透传、统一时间线排序（D-A3）。
internal/converter/    GFM 渲染层。纯函数、无 I/O、无时间感知（D-A2）；输入已排序，不再排序。
internal/cli/          CLI 流程编排。Load → ParseURL → Fetch → Convert → 输出；持有退出码契约与
                       原子写文件；是唯一感知 stdout/stderr/环境变量的内部包。
web/templates/         Web 模板占位（US5）。
web/static/            静态资源占位（US5）。
```

### 3.2 依赖方向（单向，禁止反向）

```
cmd/issue2md ──→ cli ──→ parser   config   github   converter
                                  │        │          │
                                  └─→ github ←──────────┘   (converter → github：渲染领域类型)
                                      github → parser       (获取层复用 URL 类型)
未来: cmd/issue2mdweb ──→ github + converter（绕过 cli，spec §4.1 Web 复用点）
```

- `github`、`converter` 不得 import `cli` / `config` / `cmd`（不感知 CLI 概念，Web 可复用）。
- `parser`、`config` 为叶子包，不 import 任何 internal 包。
- `Makefile` 目标：`test`（`go test ./... -race`）、`build`（`go build ./cmd/issue2md`）、`web`（未来占位）、`fmt` / `vet`（提交前门禁）。

---

## 4. 核心数据结构（模块间流转的唯一模型）

全部定义于 `internal/github`（D-A1）；`parser`、`config` 的两个小结构体就地列出：

```go
// ── internal/parser ─────────────────────────────────────────────
type Kind string          // "issue" | "pull_request" | "discussion"（frontmatter type 字段同值）

type Target struct {      // 一次转换的目标（spec §3.2 URL 解析产物）
    Owner  string
    Repo   string
    Number int
    Kind   Kind
}

// ── internal/config ─────────────────────────────────────────────
type Config struct {      // 一次运行的全部输入（宪法 3.2：显式注入）
    URL             string
    OutputFile      string   // 空 = stdout
    Token           string   // 仅来自 GITHUB_TOKEN；空 = 匿名
    EnableReactions bool     // -enable-reactions
    EnableUserLinks bool     // -enable-user-links
}

// ── internal/github（领域类型 + 获取层同居一包，D-A1）──────────────
type Main struct {        // Issue/PR/Discussion 元数据的统一视图（宪法 1.3）
    Kind      parser.Kind
    Number    int
    Title     string
    Body      string
    Author    string
    CreatedAt time.Time
    State     string        // open | closed | merged（PR merged=true 时推导为 merged）
    Labels    []string      // Discussion 无则 nil，frontmatter 省略该字段
}

type Reaction struct {    // spec §3.6 slug→emoji 映射的原料
    Slug  string          // +1 -1 laugh hooray confused heart rocket eyes；未知原样显示
    Count int
}

type EntryKind string     // 统一时间线条目类型（spec §3.4）
const (
    EntryComment EntryKind = "comment"        // 普通评论（issue/PR 时间线评论、Discussion 评论）
    EntryReply   EntryKind = "reply"          // Discussion 嵌套回复（ReplyTo 非空）
    EntryInline  EntryKind = "inline_comment" // PR 行内评论（DiffHunk 非空）
    EntryReview  EntryKind = "review"         // PR Review 结论，仅收录含正文的（spec §3.4）
)

type Entry struct {       // 统一时间线的一条条目（spec §3.4 全部条目形态的字段并集）
    Kind        EntryKind
    Author      string
    At          time.Time  // created_at / submitted_at，排序唯一键
    Body        string     // 原样保留（spec §3.7：不转义、不清洗、不重排）
    ReplyTo     string     // EntryReply：父评论作者（↩ 标注，TC-10）
    DiffHunk    string     // EntryInline：渲染 ```diff 块（TC-09）
    ReviewState string     // EntryReview：APPROVED | CHANGES_REQUESTED | COMMENTED
    IsAnswer    bool       // Discussion 已标记答案（✅ S2 已验证：经 discussion answer_html_url 锚点 + 评论 id 匹配取得）
    Reactions   []Reaction // 原始 slug 数据；emoji 映射是渲染细节，归 converter
}

type Document struct {    // 获取层的完整输出 = 渲染层的完整输入（管道总线）
    Main    Main
    Entries []Entry       // 已按 At 时间正序排列（D-A3，TC-08）；converter 不再排序
}
```

**设计要点**：

- `Document` 是两层的唯一交接点——未来 Web 版（US5）同样以 `Document` → `converter.Convert` 复用，签名不变。
- 排序责任在 `github.Fetch`（D-A3）：同秒条目保持 API 返回的稳定次序，排序确定性由表格驱动单测锁定（TC-08）。
- `IsAnswer` 是唯一带"生存条件"的字段：S2 验证失败即删除字段 + TC-11，`converter` 无需改动（api-sketch §6）。

---

## 5. 接口设计（internal 包对外暴露的关键 Interface/函数）

> 原则：**只在模块边界定义行为，不为抽象而抽象**。Go 惯例是小接口 + 具体类型；本方案不定义 `interface{ Fetch(...) }` 之类的"面向 mock"接口（宪法 2.3、1.3）——真实依赖用 httptest 即可测试。仅当未来出现第二个实现（如缓存层）时再提取接口，届时 `Fetch` 签名不变。

```go
// ── internal/parser ─────────────────────────────────────────────
// 解析 spec §3.2 三种合法 URL；裸编号、api.github.com、非 GitHub 域一律
// 返回包装 ErrInvalidURL 的错误（TC-01/03）。纯函数，无 I/O。
func ParseURL(rawURL string) (Target, error)
var ErrInvalidURL = errors.New("invalid github url")

// ── internal/config ─────────────────────────────────────────────
// 解析 args（通常 os.Args[1:]）与环境变量 → Config。
// flag.ContinueOnError：退出码统一由 cli 层裁决（spec §4.2）。
// Token 仅读 GITHUB_TOKEN，禁止 --token flag（spec §3.1，防密钥入 shell 历史）。
func Load(args []string) (Config, error)

// ── internal/github ─────────────────────────────────────────────
type Client struct{ /* baseURL、token、*http.Client（30s 超时），全部私有 */ }

//   baseURL 空 = https://api.github.com；httptest 注入测试地址（宪法 2.3）
//   hc 为 nil = 默认客户端（单请求 30s 超时，spec §3.3）
func NewClient(token, baseURL string, hc *http.Client) (*Client, error)

//   行为契约：
//   - 按 Target.Kind 选端点；Issue 响应含 pull_request 字段 → 改走 PR 流程（TC-02）
//   - per_page=100，Link header 追页至尽，全量无截断（TC-07）
//   - 请求串行、支持 ctx 取消（spec §3.3）
//   - fail-fast：404→ErrNotFound；403/429→ErrRateLimited；其余非 2xx→通用 API 错误；
//     GitHub message 原文经 %w 透传（TC-04/05）
func (c *Client) Fetch(ctx context.Context, t parser.Target) (Document, error)

var (
    ErrNotFound    = errors.New("not found")
    ErrRateLimited = errors.New("rate limited")
)

// ── internal/converter ──────────────────────────────────────────
// 纯函数：GFM 文档 = YAML frontmatter + 主楼 + 统一时间线（spec §5）。
// 无 I/O、无时间感知（D-A2）；不感知 flag 概念，Options 是渲染开关的值拷贝。
func Convert(doc github.Document, opt Options) string

type Options struct {
    EnableReactions bool
    EnableUserLinks bool
}

// 非导出辅助（全部表格驱动覆盖）：
//   buildFrontmatter  (TC-17)   renderEntry (TC-09/10/11/12/13/18)
//   reactionsLine     (TC-12)   userRef     (TC-13)

// ── internal/cli ────────────────────────────────────────────────
// 编排全流程并返回进程退出码（spec §4.2：0 成功 / 1 用法 / 2 API / 3 写文件）。
// stdout、stderr、getenv 全参数注入 → 可端到端集成测试（宪法 2.3、3.2）。
func Run(args []string, stdout, stderr io.Writer, getenv func(string) string) int
```

**错误流转设计**（宪法 3.1 全链路显式化）：

```
github（哨兵错误 + %w 包装 GitHub message）
   → cli 用 errors.Is 判定类别：ErrInvalidURL/用法 → 1；API 类 → 2；写文件 → 3
   → stderr 输出中文用户信息 + 透传的 GitHub message + owner/repo#n + 状态码
   → slog 诊断日志（端点/页码）仅走 stderr，不与用户信息混行
```

---

## 6. 获取层与渲染层设计要点

### 6.1 REST 端点矩阵（spec §3.3，全部串行执行）

| Kind | 元数据 | 评论/条目 | 时间字段 |
|---|---|---|---|
| Issue | `GET /repos/{o}/{r}/issues/{n}` | `.../issues/{n}/comments` | `created_at` |
| PR | `GET /repos/{o}/{r}/pulls/{n}` | 时间线评论 `.../issues/{n}/comments` + 行内评论 `.../pulls/{n}/comments` + Review `.../pulls/{n}/reviews`（仅含正文者） | `created_at` / `submitted_at` |
| Discussion | `GET /repos/{o}/{r}/discussions/{n}` | `.../discussions/{n}/comments`；嵌套回复端点见 S1 | `created_at` |

- **TC-02 分流**：Issue 元数据响应含非空 `pull_request` 对象 → `Main.Kind` 改判 `pull_request`，追加拉取行内评论与 Review。
- **分页**：所有列表端点 `per_page=100`；解析 `Link` header 的 `rel="next"` 追页，无 next 即终止（TC-07）。`Link` 缺失视为单页。
- **认证**：`GITHUB_TOKEN` 非空 → `Authorization: Bearer <token>`（TC-06）。
- **超时**：`http.Client{Timeout: 30s}`（经 `NewClient` 可注入覆盖，供测试加速）。

### 6.2 渲染管线（spec §5）

```
Convert(doc, opt)
  ├─ buildFrontmatter: 手工 YAML；title/author/url 用 strconv.Quote 引用；
  │   labels 仅非 nil 时输出；state 按 PR merged 推导；RFC3339 时间戳
  ├─ "# {标题}" + 归档来源引用行（userRef 按 opt.EnableUserLinks 决定纯文本/链接）
  ├─ "## 📄 主楼 — {user} · {时间}" + Body 原样 + 可选 Reactions 行
  └─ "## 💬 时间线 (N 条)" → 逐条 renderEntry：
      条目形态由 Kind 决定（💬 评论 / 📋 Review+状态 / ↩ 回复标注 / ✅ 答案标记）；
      EntryInline 先渲染 ```diff 代码块再渲染正文引用块（TC-09）；
      Reactions 行仅 opt.EnableReactions 且非零项（TC-12）；未知 slug 原样显示
```

- **内容保真**（spec §3.7）：Body/DiffHunk 原样输出，不转义不清洗；与模板结构的 `###`/`---` 串扰为已知接受限制。
- **frontmatter 安全**：`strconv.Quote` 防标题中的引号/换行破坏 YAML（TC-17 覆盖含特殊字符标题）。

### 6.3 输出原子性（TC-15/16，责任在 cli）

`Fetch` 与 `Convert` 全部成功后才触碰输出目标：stdout 场景最后一次性 `Write`；文件场景先写同目录临时文件再 `os.Rename`。任何前置失败：stdout 零字节、目标文件不创建不残留。

---

## 7. 测试策略与实施阶段（TDD：每步从失败的测试开始）

**通用规则**：先写红测（名称含 TC 编号）→ 最小实现转绿 → 重构；`make test` 全绿才进下一里程碑。

| 里程碑 | 内容 | 先行的测试 | 方式 |
|---|---|---|---|
| **M0** 骨架 | Makefile（test/build/fmt/vet）、包骨架就位（已存在） | — | 构建 |
| **M1** parser | `ParseURL` + `ErrInvalidURL` | TC-01 全形态 ×（合法 3 种 + 裸编号/非 GitHub/api.github.com/缺参） | 表格驱动 |
| **M2** config | `Load`（flag 解析、ContinueOnError、GITHUB_TOKEN、未知 flag 报错） | 用法错误类 TC-03 的 config 部分 | 表格驱动 |
| **M3** github | `NewClient` + `Fetch`：认证头、分页、错误透传、TC-02 分流、时间线组装排序 | TC-02/04/05/06/07 + TC-08 的数据侧 | httptest（真实 HTTP） |
| **M4** converter | `Convert` + 4 个非导出辅助 | TC-08 渲染侧 / 09 / 10 / 11(S2 通过后) / 12 / 13 / 17 / 18 | 表格驱动 |
| **M5** cli+cmd | `Run` 编排、退出码契约、原子写文件、slog 接线 | TC-03 端到端 / 14 / 15 / 16 | 集成（内存注入 stdout/stderr/getenv） |
| **M6** spike+收尾 | S1/S2 验证并回填 spec §3.3/§7；真实 GitHub 冒烟 | 回归全量 TC | httptest + 手工冒烟 |

**M3 的 httptest 固定套路**（宪法 2.3 示范）：测试内建 `httptest.Server` 按路径返回预制 JSON，并用计数器断言"限流时请求数=1"（TC-05 不重试）；`NewClient(token, server.URL, nil)` 注入，零 mock。

**Spike 决策门**（M6，回填 spec 后才关闭）：

- **S1** Discussion 回复端点：验证 `GET .../discussions/{n}/comments/{c}/replies` 的字段与分页 → 仅影响 `Fetch` 内部，`Entry.ReplyTo` 契约不变。
- **S2** 已标记答案：✅ 已验证（2026-12-03，T2.2）——经 Discussion 元数据 `answer_html_url` 锚点 + 评论 id 匹配可得，保留 `IsAnswer`，不引 GraphQL。

---

## 8. 风险与开放问题

| # | 风险/问题 | 影响 | 对策 |
|---|---|---|---|
| R1 | ~~S1/S2 端点能力不确定~~（已全部消除） | Discussion 回复/答案功能完整性 | S1（回复经主评论列表平铺可得）、S2（答案经 `answer_html_url` 锚点匹配可得）均于 2026-12-03 验证关闭 |
| R2 | Discussion 评论的 `reactions` 字段在 REST 的可得性待验证 | TC-12 对 Discussion 条目可能无数据 | ✅ 已验证（2026-12-03，T2.1）：评论（含回复）响应携带完整 `reactions` 对象（`total_count` + 8 种 slug 计数），TC-12 有数据，无需退化 |
| R3 | 用户正文与模板标记串扰（`###`/`---`） | 输出观感 | spec §3.7 已明示接受，文档标注已知限制，不加工（内容保真优先） |
| R4 | 匿名访问限流（60 req/h） | 大评论量 URL 失败 | fail-fast 透传限流信息即为正确行为；文档引导设置 `GITHUB_TOKEN`，不做自动重试 |
| R5 | Go 版本三方表述不一致（1.21 / 1.24 / 1.27.4） | 工具链基线混乱 | D-P2：以 `go.mod` 为准；如需下探到 1.21 另立变更 |
| R6 | `go-github` + GraphQL 原始指令残留 | 后续会话可能重提 | 本方案 §1.1 D-P1 已记录否决理由，作为治理依据引用 |

---

## 9. 验收定义

1. TC-01～TC-18 全绿（S2 砍除路径触发时为 TC-01～TC-10、12～18），`make test` 含 `-race`。
2. 真实公开仓库三种 URL 各跑一次冒烟，输出可被 YAML 解析器解析（TC-17 的端到端复核）。
3. `go.mod` 无任何第三方 `require`（宪法 1.2 机械验证）。
4. `grep` 全库无包级可变全局状态（宪法 3.2 机械验证）。
