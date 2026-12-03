package converter

import (
	"strconv"
	"strings"

	"github.com/bigwhite/issue2md/internal/github"
)

// Options 是渲染开关的值拷贝（plan.md §5：converter 不感知 flag 概念，
// 由调用方——cli 或未来 Web——构造并传入，宪法 3.2 显式注入）。
type Options struct {
	EnableReactions bool // spec §3.6：主楼与每条条目末尾追加 Reactions 统计行
	EnableUserLinks bool // spec §3.6：用户名渲染为 GitHub 主页链接
}

// renderEntry 渲染统一时间线的一条条目（spec §3.4/§5）。条目形态由 Kind 决定：
// 💬 评论/回复、📋 Review 结论、```diff 行内评论；IsAnswer 追加 ✅ 标注（TC-11）。
// 正文原样保留，不转义不清洗（spec §3.7，TC-18）；返回字符串以换行结束，
// 条目之间的空行由 Convert 装配层负责（TC-08：输入顺序即输出顺序，D-A3）。
func renderEntry(e github.Entry, opt Options) string {
	var b strings.Builder
	b.WriteString("### ")
	if e.IsAnswer {
		b.WriteString("✅ ")
	}
	switch e.Kind {
	case github.EntryReview:
		b.WriteString("📋 " + userRef(opt, e.Author))
	default:
		b.WriteString("💬 " + userRef(opt, e.Author))
	}
	b.WriteString(" · " + e.At.Format("2006-01-02 15:04 MST"))
	switch e.Kind {
	case github.EntryReply:
		b.WriteString(" ↩ 回复 " + userRef(opt, e.ReplyTo))
	case github.EntryInline:
		b.WriteString("（行内评论）")
	case github.EntryReview:
		b.WriteString("（Review：" + reviewStateLabel(e.ReviewState) + "）")
	}
	b.WriteString("\n\n")

	if e.IsAnswer {
		b.WriteString("> ✅ **已被标记为答案**\n\n")
	}

	switch e.Kind {
	case github.EntryInline:
		// TC-09：先 ```diff 代码块，正文再渲染为引用块（spec §5）。
		b.WriteString("```diff\n" + e.DiffHunk + "\n```\n\n")
		b.WriteString(quoteBody(e.Body) + "\n")
	case github.EntryReview:
		b.WriteString(quoteBody(e.Body) + "\n")
	default:
		b.WriteString(e.Body + "\n")
	}

	if line := reactionsLine(opt, e.Reactions); line != "" {
		b.WriteString("\n" + line + "\n")
	}
	return b.String()
}

// userRef 按开关渲染用户名（TC-13）：开启 → [@name](https://github.com/name)，
// 关闭 → @name 纯文本。frontmatter 的 author 恒为纯文本，不经此函数（TC-13）。
func userRef(opt Options, name string) string {
	if opt.EnableUserLinks {
		return "[@" + name + "](https://github.com/" + name + ")"
	}
	return "@" + name
}

// reactionsLine 渲染 `**Reactions:**` 统计行（spec §3.6，TC-12）：仅非零项，
// 未知 slug 原样显示；开关关闭或无非零项时返回空串，调用方据此省略整行。
func reactionsLine(opt Options, reactions []github.Reaction) string {
	if !opt.EnableReactions {
		return ""
	}
	parts := make([]string, 0, len(reactions))
	for _, r := range reactions {
		if r.Count == 0 {
			continue
		}
		parts = append(parts, reactionEmoji(r.Slug)+" "+strconv.Itoa(r.Count))
	}
	if len(parts) == 0 {
		return ""
	}
	return "**Reactions:** " + strings.Join(parts, " ")
}

// reactionEmoji 是 spec §3.6 的 slug→emoji 映射（用 switch 而非包级 map，
// 宪法 3.2：包级只允许不可变哨兵错误与常量）；未知 slug 原样返回（TC-12）。
func reactionEmoji(slug string) string {
	switch slug {
	case "+1":
		return "👍"
	case "-1":
		return "👎"
	case "laugh":
		return "😄"
	case "hooray":
		return "🎉"
	case "confused":
		return "😕"
	case "heart":
		return "❤️"
	case "rocket":
		return "🚀"
	case "eyes":
		return "👀"
	}
	return slug
}

// reviewStateLabel 将 Review 状态渲染为文档标注（TC-10）；未知状态原样返回。
func reviewStateLabel(state string) string {
	switch state {
	case "APPROVED":
		return "Approved"
	case "CHANGES_REQUESTED":
		return "Changes Requested"
	case "COMMENTED":
		return "Commented"
	}
	return state
}

// quoteBody 将正文逐行转为 Markdown 引用块（spec §5：行内评论与 Review 正文）。
func quoteBody(body string) string {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = "> " + line
	}
	return strings.Join(lines, "\n")
}
