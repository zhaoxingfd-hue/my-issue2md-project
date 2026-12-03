# issue2md 核心功能任务分解 (001-core-functionality)

> **版本**: v1.0
> **日期**: 2026-12-02
> **依据**: `spec.md` v1.0 + `plan.md` v1.0 + `constitution.md` v1.0
> **角色**: 技术组长分解，供 AI 逐任务执行

---

## 0. 执行约定（每个任务开工前必读）

1. **TDD 红绿定义**：先执行"红"任务（测试），再执行"绿"任务（实现）。Go 中**编译失败视为合法红灯**——测试文件引用尚未实现的签名即构成红。
2. **任务粒度**：每个任务只创建或修改**一个主要文件**（研究/验收任务除外）。绿任务禁止顺手修改其他文件；发现跨文件需求 → 记录为新任务。
3. **并行标记 `[P]`**：与**同阶段内其他 `[P]` 任务**无依赖，可并行执行；跨阶段依赖仍然生效。
4. **门禁**：每个绿任务完成时，对应测试必须通过，且 `make test` 不得引入回归。任务完成的唯一证据是测试输出。
5. **测试命名**：测试用例名携带 TC 编号（如 `TestParseURL/TC01_issue_url`），保证 spec ↔ 测试双向可追溯。
6. **错误处理**：所有实现任务的错误路径一律 `fmt.Errorf("...: %w", err)`；包级只允许不可变哨兵错误与常量（宪法 3.1/3.2）。

### 决策记录

**D-T1（`cli.Run` 签名微调）**：api-sketch §5 的 `Run(args, stdout, stderr, getenv)` 无法在集成测试中注入 httptest 服务地址（TC-14/15/16 需要端到端无网络测试）。按 api-sketch 开头"签名允许在 TDD 过程中微调，以测试为准"的授权，调整为：

```go
func Run(args []string, stdout, stderr io.Writer, getenv func(string) string, client *github.Client) int
```

- `client == nil`：由 Run 内部用 `getenv("GITHUB_TOKEN")` + 默认 baseURL 构造（生产路径，`main.go` 传 nil）。
- `client != nil`：测试注入 httptest 后端构造的客户端（宪法 2.3：注入真实 HTTP 依赖，非 mock）。
- 影响 T4.3/T4.4/T4.5，其余任务不受影响。

**D-T3.2（`Main` 增加 `URL` 字段）**：plan.md §4 的 `Main` 原文无 URL 字段，但 TC-17 要求 frontmatter 输出 `url:` 行、T3.3 归档行需要 `[owner/repo#n](url)`，而 `Convert(doc github.Document, opt)` 唯一入参是 `Document`——URL 无其他来源。裁决：`Main` 增加 `URL string` 字段（取元数据 `html_url`），由 T1.6b 回改落地。发现于 T3.2 执行时（2026-12-03），红灯证据为 frontmatter_test.go 的 `unknown field URL` 编译失败。

**D-T3.3（`Main` 增加 `Reactions` 字段）**：spec §3.6 要求 `-enable-reactions` 在**主楼**末尾也追加统计行（spec §5 示例主楼处亦有 `**Reactions:**` 行），但 plan.md §4 的 `Main` 无 Reactions 字段，`Convert` 无法取得主楼 reactions。裁决：`Main` 增加 `Reactions []Reaction` 字段（取元数据响应的 `reactions` 统计对象），并入 T1.6b 回改。发现于 T3.3 执行时（2026-12-03）。

---

## Phase 1: Foundation（数据结构 + 叶子包）

> 覆盖 plan.md 的 M0/M1/M2 与领域类型定义。本阶段全部任务无外部依赖，是后续一切的地基。**Phase 1 完成后，Phase 2 与 Phase 3 可以并行推进**（Phase 3 仅依赖 T1.6 的类型，不依赖 Phase 2 的实现）。

### T1.1 [P] 创建 Makefile（无 TDD，构建基建）
- **文件**: `Makefile`（新建）
- **依赖**: 无
- **内容**: 目标 `test`（`go test ./... -race`）、`build`（`go build ./cmd/issue2md`）、`fmt`（`go fmt ./...`）、`vet`（`go vet ./...`）、`web`（echo 占位，spec §4.1 US5）。默认目标 `test`。
- **完成标准**: `make test` 对当前骨架（仅 .gitkeep）通过；`make build` 在 Phase 4 前允许失败（包为空），不阻塞。

### T1.2 [P] parser 红测（红）
- **文件**: `internal/parser/parser_test.go`（新建）
- **依赖**: 无
- **内容**: 表格驱动 `TestParseURL`，签名按 plan.md §5（`ParseURL(rawURL string) (Target, error)`）：
  - **TC-01**: `/issues/1` → KindIssue；`/pull/2` → KindPullRequest；`/discussions/3` → KindDiscussion（Owner/Repo/Number 全字段断言）
  - **TC-03**（解析侧）: 裸编号 `123`、`https://api.github.com/...`、非 GitHub 域名、缺 URL（空串）、缺编号路径、非法编号 → 均返回 `errors.Is(err, ErrInvalidURL)`
- **完成标准**: 编译失败或全部断言失败（红）。

### T1.3 parser 实现（绿）
- **文件**: `internal/parser/parser.go`（新建）
- **依赖**: T1.2
- **内容**: `Kind` 常量（`"issue" | "pull_request" | "discussion"`，与 frontmatter `type` 字段同值）、`Target` 结构体、哨兵错误 `ErrInvalidURL`、`ParseURL`（`net/url` + 路径段匹配，**不做探测式识别**，spec §3.2）。错误一律 `%w` 包装。
- **完成标准**: T1.2 全绿。

### T1.4 [P] config 红测（红）
- **文件**: `internal/config/config_test.go`（新建）
- **依赖**: 无
- **内容**: 表格驱动 `TestLoad`（签名 `Load(args []string) (Config, error)`）：
  - 合法：`[url]` → OutputFile 空；`[url, out.md]` → OutputFile 置位
  - flags：`-enable-reactions` / `-enable-user-links` 默认 false，传入置 true
  - **TC-03**（用法侧）: 缺 URL、未知 flag、多余位置参数 → 报错（中文提示可断言非空即可）
  - `Load` **不读环境变量**（Token 由 cli 层经 getenv 注入，宪法 3.2——断言 Config 无环境副作用即可）
- **完成标准**: 编译失败或全部断言失败（红）。

### T1.5 config 实现（绿）
- **文件**: `internal/config/config.go`（新建）
- **依赖**: T1.4
- **内容**: `Config` 结构体（plan.md §4）、`Load` 用 `flag.NewFlagSet("issue2md", flag.ContinueOnError)`（**禁止 ExitOnError**，退出码归 cli 层）。**禁止**提供 `--token` flag（spec §3.1）。
- **完成标准**: T1.4 全绿。

### T1.6 [P] 领域类型定义（纯结构，无 TDD）
- **文件**: `internal/github/types.go`（新建）
- **依赖**: T1.3（引用 `parser.Kind`）
- **内容**: plan.md §4 全部定义——`Main`、`Reaction`、`EntryKind` 及四常量、`Entry`（含 `IsAnswer`）、`Document`。字段注释携带 spec 章节号。**不含任何行为函数**。
- **完成标准**: `go vet` 通过；被 Phase 2/3 测试引用时编译通过。
- **附注**: 若 T2.2 裁决砍除 S2，本文件由该任务回改（删 `IsAnswer`），不属于新任务。

### T1.6b 跨文件回改：`Main` 增加 `URL`/`Reactions` 字段（依据 D-T3.2/D-T3.3）
- **文件**: `internal/github/types.go`（修改）、`internal/github/fetch_test.go`（补红测断言）、`internal/github/fetch.go`（组装 `Main` 时填充）
- **依赖**: D-T3.2、D-T3.3；**时点约束**: 不得晚于 T3.4（否则 converter 包红测无法转绿）
- **内容**: 按 TDD 先在 fetch_test.go 为元数据→`Main` 组装补 `URL`/`Reactions` 断言（红），再回改 types.go 增加 `URL string`（frontmatter `url:` 行 + 归档行原料，spec §3.5）与 `Reactions []Reaction`（主楼 reactions 行原料，spec §3.6），fetch.go 以元数据 `html_url` 与 `reactions` 统计对象填充。
- **完成标准**: `go test ./internal/github/` 全绿；frontmatter_test.go/converter_test.go 中 `Main` 字面量的 `unknown field` 编译错误消除。

---

## Phase 2: GitHub Fetcher（API 交互，TDD）

> 覆盖 plan.md 的 M3 + Spike 决策门。Spike 排在最前：S1/S2 的结论决定 T2.8 的端点与 T3.2 的 TC-11 去留。

### T2.1 [P] Spike S1 + R2 验证（研究任务，无 TDD）
- **产出**: `spec.md` §3.3/§7 回填 + 结论写入任务备注
- **依赖**: 无（需网络与有效 `GITHUB_TOKEN`）
- **内容**: 对真实公开仓库验证：(a) `GET /repos/{o}/{r}/discussions/{n}/comments/{c}/replies` 的存在性、响应字段、分页方式（plan.md R1）；(b) Discussion 评论响应是否携带 `reactions` 统计对象（plan.md R2）。串行请求，遵守限流。
- **完成标准**: spec §7 表格 S1 行回填验证结论；R2 结论写入 plan.md §8。

### T2.2 [P] Spike S2 验证（研究任务，无 TDD）
- **产出**: `spec.md` §7 回填 + go/no-go 裁决
- **依赖**: 无（与 T2.1 可并行）
- **内容**: 验证 REST 能否取得 Discussion"已标记答案"（候选：comments 列表响应中的 `accepted_answer` 类字段 / discussion 元数据 `acceptedAnswerCommentId`？以实际响应为准）。
- **完成标准**: 三选一裁决回填 spec：(a) REST 可得 → 保留 `IsAnswer`；(b) 不可得 → 删 `Entry.IsAnswer` + 删 TC-11（YAGNI，需回改 T1.6/T3.2）；(c) 部分可得 → 记录获取路径。**默认未裁决前，按 (a) 实现，裁决后立即同步。**

### T2.3 [P] 客户端传输层红测（红）
- **文件**: `internal/github/client_test.go`（新建）
- **依赖**: T1.6（编译需领域类型）
- **内容**: 全部经 `httptest.Server` 注入 `NewClient(token, server.URL, nil)`（签名按 plan.md §5）：
  - **TC-06**: token 非空 → 请求头 `Authorization: Bearer <token>`；token 空 → 无该头
  - **TC-04**: 404 响应体 `{"message": "..."}` → `errors.Is(err, ErrNotFound)` 且错误链含 message 原文与 `owner/repo#n`
  - **TC-05**: 403/429 → `errors.Is(err, ErrRateLimited)`；**服务端计数器断言请求数 = 1**（无重试）
  - 其他非 2xx → 通用 API 错误，message 透传
  - 响应体非法 JSON → 包装错误（非 panic）
- **完成标准**: 红。

### T2.4 [P] 时间线组装红测（红，纯函数）
- **文件**: `internal/github/timeline_test.go`（新建）
- **依赖**: T1.6
- **内容**: 表格驱动 `TestAssembleEntries`（对纯函数，不触 HTTP）：
  - **TC-08**（数据侧）: 混合 comment/inline/review 输入 → 输出按 `At` 升序、无分组；同秒条目保持输入稳定次序
  - Review 无正文（body 为空）→ 不产生条目（spec §3.4）
  - inline 评论 → `EntryInline` 且 `DiffHunk` 透传；review → `EntryReview` 且 `ReviewState` 透传
  - reply → `EntryReply` 且 `ReplyTo` = 父评论作者（T2.1 结论决定输入形态）；`IsAnswer` 透传（受 T2.2 裁决约束）
- **完成标准**: 红。

### T2.5 客户端传输层实现（绿）
- **文件**: `internal/github/client.go`（新建）
- **依赖**: T2.3
- **内容**: `Client` 私有结构体（baseURL/token/`*http.Client`）、`NewClient`（baseURL 空 → `https://api.github.com`；hc nil → 默认 30s 超时）、哨兵错误、`do` 私有方法（认证头、GET、错误映射与 message 透传）、`getPaged` 私有方法（`per_page=100` + `Link` header `rel="next"` 追页）。**本任务不定义 `Fetch`**。
- **完成标准**: T2.3 全绿。

### T2.6 时间线组装实现（绿）
- **文件**: `internal/github/timeline.go`（新建）
- **依赖**: T2.4
- **内容**: `assembleEntries` 纯函数（输入各来源条目切片，输出排好序的 `[]Entry`）。`time.Time` 相等比较用 `Equal`（时区无关）。
- **完成标准**: T2.4 全绿。

### T2.7 Fetch 编排红测（红）
- **文件**: `internal/github/fetch_test.go`（新建）
- **依赖**: T2.5、T2.6（绿任务先行，否则无法表达行为断言）
- **内容**: 全部经 httptest 注入，断言 `Fetch(ctx, target)` 端到端行为：
  - **端点矩阵**（spec §3.3）: Issue 走 issues 端点；PR 走 pulls + issues comments + pulls comments + reviews 四端点；Discussion 走 discussions + comments（+ replies，按 T2.1 结论）
  - **TC-02**: Issue 元数据响应含非空 `pull_request` 对象 → 返回 Document 的 `Main.Kind == KindPullRequest`，且行内评论/Review 端点被调用
  - **TC-07**: 评论跨 2 页（首响应带 `Link: rel="next"`，`per_page=100` 断言查询参数）→ 全量收录无遗漏
  - `ctx` 取消 → 返回错误（不 panic）
- **完成标准**: 红。

### T2.8 Fetch 编排实现（绿）
- **文件**: `internal/github/fetch.go`（新建）
- **依赖**: T2.7
- **内容**: `Fetch(ctx, t parser.Target) (Document, error)`——按 Kind 调度私有 per-kind 获取函数（issue/pull/discussion 各一），内部：元数据 → `Main` 组装（PR merged 推导 State）→ 列表端点分页拉取 → 交 `assembleEntries`（T2.6）→ 返回 `Document`。TC-02 分流在此实现。请求串行（spec §3.3）。
- **完成标准**: T2.7 全绿；`make test` 无回归。
- **附注**: T2.1 的 replies 端点与 T2.2 的答案字段在本任务落地；若 S2 砍除，无 `IsAnswer` 赋值代码。

---

## Phase 3: Markdown Converter（转换逻辑，TDD）

> 覆盖 plan.md 的 M4。**仅依赖 T1.6 的类型定义**，Phase 1 完成后可与 Phase 2 全程并行。纯函数包，全部表格驱动，零 I/O（宪法 2.2、D-A2）。

### T3.1 [P] frontmatter 红测（红）
- **文件**: `internal/converter/frontmatter_test.go`（新建）
- **依赖**: T1.6
- **内容**: 表格驱动 `TestBuildFrontmatter`（对非导出 `buildFrontmatter(m github.Main) string`）：
  - **TC-17**: 全字段断言（title/type/number/author/created_at/state/url 顺序与格式，RFC3339）；`labels` 非 nil 时输出数组
  - Discussion（Labels nil）→ **无 labels 行**；PR `merged` 推导 → `state: merged`
  - 标题含双引号、换行 → `strconv.Quote` 后 YAML 仍安全（TC-17 扩展）
- **完成标准**: 红。

### T3.2 [P] 条目渲染红测（红）
- **文件**: `internal/converter/entry_test.go`（新建）
- **依赖**: T1.6；**T2.2 裁决**（仅影响 TC-11 用例去留，不阻塞其余用例编写）
- **内容**: 表格驱动，覆盖非导出 `renderEntry(e github.Entry, opt Options) string` 及辅助：
  - **TC-09**: `EntryInline` → 先 ` ```diff ` 包裹 `DiffHunk`，正文渲染为 `>` 引用块
  - **TC-10**: `EntryReply` → 标题含 `↩ 回复 @父作者`；`EntryReview` → 标题含 `📋` 与 ReviewState 中文/原文标注
  - **TC-11**（受 T2.2 裁决）: `IsAnswer=true` → 标题带 `✅` 且正文首行 `> ✅ **已被标记为答案**`
  - **TC-12**: `EnableReactions=true` → 非零 slug 渲染 emoji 统计行（七种映射 + 未知 slug 原样）；零值项不出现；flag 关闭 → 无该行
  - **TC-13**: `EnableUserLinks=true` → `[@octocat](https://github.com/octocat)`；false → `@octocat` 纯文本
  - **TC-18**: Body 含 `###`、`![img](url)` → 原样输出，零转义零清洗
  - **TC-08**（渲染侧）: 输入顺序即输出顺序（不再排序，D-A3）
- **完成标准**: 红。

### T3.3 [P] Convert 装配红测（红）
- **文件**: `internal/converter/converter_test.go`（新建）
- **依赖**: T1.6
- **内容**: 表格驱动 `TestConvert`（签名 `Convert(doc github.Document, opt Options) string`，spec §5 结构）：
  - 整体骨架顺序：frontmatter → `# 标题` → 归档来源引用行 → `## 📄 主楼 — …` → 分隔线 → `## 💬 时间线 (N 条)`，N 与 Entries 长度一致
  - 归档行格式：`> 归档自：[owner/repo#n](url) · @author · 时间 UTC`（user links 开关影响 @ 形态）
  - **TC-13**（frontmatter 侧）: `author` 字段任何情况下保持纯文本
  - `opt` 两个开关向子渲染的传递
- **完成标准**: 红。

### T3.4 frontmatter 实现（绿）
- **文件**: `internal/converter/frontmatter.go`（新建）
- **依赖**: T3.1
- **内容**: `buildFrontmatter` 手工 YAML（无 yaml 库，plan.md §6.2）：`strconv.Quote` 引用字符串字段、RFC3339、labels 仅非 nil 输出。
- **完成标准**: T3.1 全绿。

### T3.5 条目渲染实现（绿）
- **文件**: `internal/converter/entry.go`（新建）
- **依赖**: T3.2
- **内容**: `Options` 结构体、`renderEntry`、`userRef`（按开关返回链接/纯文本）、`reactionsLine`（slug→emoji 映射表 + 未知 slug 原样 + 仅非零项）。
- **完成标准**: T3.2 全绿。

### T3.6 Convert 装配实现（绿）
- **文件**: `internal/converter/converter.go`（新建）
- **依赖**: T3.3、T3.4、T3.5
- **内容**: `Convert` 按 spec §5 骨架装配三段（frontmatter/主楼/时间线），主楼复用 `renderEntry` 的 user/时间格式，末尾时间线条目计数 N。
- **完成标准**: T3.3 全绿；`make test` 无回归。

---

## Phase 4: CLI Assembly（命令行入口集成）

> 覆盖 plan.md 的 M5 + 最终验收。依赖 Phase 2 与 Phase 3 全部完成。签名变更见决策记录 D-T1。

### T4.1 [P] 原子输出红测（红）
- **文件**: `internal/cli/output_test.go`（新建）
- **依赖**: 无（测试对纯文件系统行为，经 `t.TempDir()`）
- **内容**: 表格驱动 `TestWriteFileAtomic`：
  - 正常写入 → 目标存在且内容完整
  - 目标为**已存在目录** → 报错，错误含路径（TC-16 依据）
  - 写临时文件失败注入（非法目标路径）→ **目标路径与临时文件均不残留**（TC-15 依据）
- **完成标准**: 红。

### T4.2 [P] 原子输出实现（绿）
- **文件**: `internal/cli/output.go`（新建）
- **依赖**: T4.1
- **内容**: `writeFileAtomic(path, data string) error`——同目录临时文件 + `os.Rename`；stdout 场景由 cli.go 直接一次性 `Write`（不经本函数）。错误 `%w` 包装且含路径。
- **完成标准**: T4.1 全绿。

### T4.3 CLI 编排红测（红，端到端集成）
- **文件**: `internal/cli/cli_test.go`（新建）
- **依赖**: T2.8、T3.6、T4.2
- **内容**: 表格驱动 `TestRun`（签名按 D-T1，五个注入参数；API 侧经 httptest 客户端注入，**零网络**）：
  - **TC-03**（端到端）: 裸编号/非 GitHub URL/缺 URL/未知 flag → 退出码 1，stderr 含中文提示
  - **TC-14**: 无 output_file → 内容完整出现在注入的 stdout；有 output_file → 文件写入且 stdout 零字节
  - **TC-15**: 注入"第 2 页失败"的 httptest 客户端 → 退出码 2、stdout 零字节、output_file 未创建
  - **TC-16**: output_file 指向已存在目录 → 退出码 3，stderr 含路径
  - 退出码 2 透传链: httptest 返回 404 → stderr 含 GitHub message + `owner/repo#n` + 状态码
  - getenv 注入 `GITHUB_TOKEN` → 请求头携带（端到端复核 TC-06）
- **完成标准**: 红。

### T4.4 CLI 编排实现（绿）
- **文件**: `internal/cli/cli.go`（新建）
- **依赖**: T4.3
- **内容**: `Run`——流程：`config.Load` → `parser.ParseURL`（用法错误 → 1）→ client（nil 则 `getenv` 构造）→ **前置校验 output_file**（已存在目录/不可写 → 3，先于任何 API 请求，fail-fast）→ `github.Fetch`（错误按 `errors.Is` 分类 → 2）→ `converter.Convert` → 输出（stdout 一次性写 / `writeFileAtomic` → 3）。`log/slog` 诊断走 stderr。`client == nil` 时经 `NewClient(token, "", nil)` 构造。
- **完成标准**: T4.3 全绿。

### T4.5 main 入口装配（绿）
- **文件**: `cmd/issue2md/main.go`（新建）
- **依赖**: T4.4
- **内容**: 全部内容（plan.md §5 + D-T1）：

  ```go
  func main() {
      os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil))
  }
  ```
- **完成标准**: `go build ./cmd/issue2md` 成功。

### T4.6 全量验收（验收任务，无新文件）
- **产出**: 验收报告（会话记录即可），问题转化为新任务
- **依赖**: T4.5
- **内容**:
  1. `make test` 全绿（TC-01～TC-18 全覆盖，S2 砍除路径则为 17 项）
  2. `make build` 产出二进制；`make vet` / `make fmt` 零告警
  3. 合宪性机械检查：`go.mod` 零第三方 `require`（宪法 1.2）；grep 全库无可变包级变量（宪法 3.2）
  4. 真实公开仓库三种 URL 冒烟（Issue/PR/Discussion 各一，含 TC-17 端到端 YAML 可解析复核）
- **完成标准**: plan.md §9 四条验收定义全部满足。

---

## 附：TC 覆盖矩阵（spec §6 ↔ 任务）

| TC | 内容 | 覆盖任务 |
|---|---|---|
| TC-01 | 三种 URL 识别 | T1.2 → T1.3 |
| TC-02 | Issue→PR 分流 | T2.7 → T2.8 |
| TC-03 | 用法错误退出码 1 | T1.2、T1.4（单测）+ T4.3（端到端） |
| TC-04 | 404 透传退出码 2 | T2.3 → T2.5；T4.3（端到端） |
| TC-05 | 限流透传、请求数=1 | T2.3 → T2.5 |
| TC-06 | Bearer 认证头 | T2.3 → T2.5；T4.3（端到端） |
| TC-07 | Link 分页全量 | T2.7 → T2.8 |
| TC-08 | 统一时间线正序 | T2.4 → T2.6（数据侧）；T3.2 → T3.5（渲染侧） |
| TC-09 | diff hunk 渲染 | T3.2 → T3.5 |
| TC-10 | ↩ 回复标注 | T3.2 → T3.5 |
| TC-11 | ✅ 答案标记 | T3.2 → T3.5（✅ T2.2 已裁决：保留，经 `answer_html_url` 锚点匹配可得） |
| TC-12 | Reactions 行 | T3.2 → T3.5（条目侧）；T3.3 → T3.6（主楼侧，D-T3.3） |
| TC-13 | 用户链接 | T3.2 → T3.5；T3.3 → T3.6（frontmatter 纯文本） |
| TC-14 | stdout / 文件输出 | T4.3 → T4.4 |
| TC-15 | 原子输出（中途失败） | T4.1 → T4.2（机制）；T4.3 → T4.4（端到端） |
| TC-16 | 目录目标退出码 3 | T4.1 → T4.2；T4.3 → T4.4 |
| TC-17 | frontmatter 可解析 | T3.1 → T3.4；T4.6（冒烟复核） |
| TC-18 | 内容保真 | T3.2 → T3.5 |

## 附：执行顺序速览（关键路径）

```
T1.1 ─────────────────────────────────────────────────────────┐
T1.2 → T1.3 → T1.6 ─┬─ T2.3 → T2.5 → T2.7 → T2.8 ─┐          │
T1.4 → T1.5         ├─ T2.4 → T2.6 ───────────────┤          │
                    └─ T3.1/T3.2/T3.3（[P]并行）→ T3.4/T3.5 → T3.6 ─┤
T2.1/T2.2（Spike，越早越好，门控 T2.8/T3.2）───────────────────┤
                                              T4.1 → T4.2 → T4.3 → T4.4 → T4.5 → T4.6
```

**共 26 个任务**：Phase 1 × 6，Phase 2 × 8（含 2 个 Spike），Phase 3 × 6，Phase 4 × 6。并行窗口两个：Phase 1 内 4 组 `[P]` 任务，Phase 1 完成后 Phase 2/3 全线并行（Phase 3 不依赖 Phase 2 实现，仅 T3.2 的 TC-11 子用例受 T2.2 门控）。
