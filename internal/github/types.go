// Package github 定义 issue2md 的领域类型与 GitHub REST 获取层（D-A1：
// 类型与获取层同居一包，不建 internal/model）。
// 本文件仅含数据结构定义，不含任何行为函数（tasks.md T1.6）。
package github

import (
	"time"

	"github.com/bigwhite/issue2md/internal/parser"
)

// Main 是 Issue/PR/Discussion 元数据的统一视图（宪法 1.3：单一结构体，
// 不做三套类型体系）；是 frontmatter 与主楼渲染的全部原料（spec §3.5）。
type Main struct {
	Kind      parser.Kind // 目标类型；TC-02 分流：Issue 响应含 pull_request 字段时改判为 KindPullRequest（spec §3.2）
	Number    int         // 编号；GitHub 中 Issue/PR 共用编号空间（spec §3.2）
	Title     string      // 标题；frontmatter title 与 "# 标题" 的来源（spec §3.5）
	Body      string      // 主楼正文；原样保留（spec §3.7：不转义、不清洗）
	Author    string      // 作者登录名；frontmatter author 保持纯文本（spec §3.6）
	CreatedAt time.Time   // 创建时间；frontmatter created_at，RFC3339（spec §3.5）
	State     string      // open | closed | merged；PR merged=true 时推导为 merged（spec §3.5）
	Labels    []string    // 标签；Discussion 无则 nil，frontmatter 省略该行（spec §3.5）
	URL       string      // 资源规范地址（元数据 html_url）；frontmatter url 行与归档行原料（spec §3.5，D-T3.2）
	Reactions []Reaction  // 主楼 reactions 统计（元数据 reactions 对象，仅非零项）；主楼 Reactions 行原料（spec §3.6，D-T3.3）
}

// Reaction 是一次 reaction 统计的原始数据（spec §3.6）；
// slug→emoji 映射是渲染细节，归 converter（TC-12）。
type Reaction struct {
	Slug  string // +1 -1 laugh hooray confused heart rocket eyes；未知 slug 原样显示（spec §3.6）
	Count int    // 次数；仅非零项会被渲染（spec §3.6，TC-12）
}

// EntryKind 是统一时间线条目的类型标识（spec §3.4 的四种条目形态）。
type EntryKind string

const (
	EntryComment EntryKind = "comment"        // 普通评论：issue/PR 时间线评论、Discussion 评论，时间取 created_at（spec §3.4）
	EntryReply   EntryKind = "reply"          // Discussion 嵌套回复：以 ↩ 标注进时间线，ReplyTo 非空，时间取 created_at（spec §3.4）
	EntryInline  EntryKind = "inline_comment" // PR 行内评论：.../pulls/{n}/comments，DiffHunk 非空，时间取 created_at（spec §3.4）
	EntryReview  EntryKind = "review"         // PR Review 结论：仅收录含正文的（裸 Approve 不产生条目），时间取 submitted_at（spec §3.4）
)

// Entry 是统一时间线的一条条目——spec §3.4 全部条目形态的字段并集
// （宪法 1.3：单一结构体，不做类型继承体系）。各字段是否生效由 Kind 决定。
type Entry struct {
	Kind        EntryKind
	Author      string     // 作者登录名（spec §3.4）
	At          time.Time  // created_at / submitted_at，排序唯一键（spec §3.4）
	Body        string     // 正文；原样保留（spec §3.7：不转义、不清洗、不重排）
	ReplyTo     string     // EntryReply：父评论作者，渲染 ↩ 回复 @父作者 标注（TC-10）
	DiffHunk    string     // EntryInline：diff 原文，渲染 ```diff 代码块（TC-09）
	ReviewState string     // EntryReview：APPROVED | CHANGES_REQUESTED | COMMENTED（TC-10）
	IsAnswer    bool       // Discussion 已标记答案，渲染 ✅（spec §3.5；S2 已验证：由 answer_html_url 锚点与评论 id 匹配取得，TC-11）
	Reactions   []Reaction // 原始 slug 数据；emoji 映射归 converter（spec §3.6，TC-12）
}

// Document 是获取层的完整输出 = 渲染层的完整输入（管道总线，plan.md §4）。
// 未来 Web 版（US5）同样以 Document → converter.Convert 复用，签名不变。
type Document struct {
	Main    Main    // 元数据统一视图
	Entries []Entry // 已按 At 时间正序排列（D-A3，TC-08）；converter 不再排序
}
