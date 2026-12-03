package converter

import (
	"strings"
	"testing"
	"time"

	"github.com/bigwhite/issue2md/internal/github"
)

// TestRenderEntry 覆盖 tasks.md T3.2 的单条目渲染契约。
// 返回字符串以换行结束；条目之间的额外空行由 Convert 装配层负责。
func TestRenderEntry(t *testing.T) {
	base := time.Date(2026, time.January, 15, 9, 30, 0, 0, time.UTC)

	tests := []struct {
		name  string
		entry github.Entry
		opt   Options
		want  string
	}{
		{
			name: "TC09_inline_diff_then_quoted_body",
			entry: github.Entry{
				Kind: github.EntryInline, Author: "octocat", At: base,
				DiffHunk: "@@ -12,6 +12,9 @@\n-\treturn p.nodes[0]\n+\treturn nil",
				Body:     "直接返回 nil\n下一行",
			},
			want: "### 💬 @octocat · 2026-01-15 09:30 UTC（行内评论）\n\n" +
				"```diff\n@@ -12,6 +12,9 @@\n-\treturn p.nodes[0]\n+\treturn nil\n```\n\n" +
				"> 直接返回 nil\n> 下一行\n",
		},
		{
			name: "TC10_reply_parent_author",
			entry: github.Entry{
				Kind: github.EntryReply, Author: "bob", At: base, Body: "回复正文", ReplyTo: "alice",
			},
			want: `### 💬 @bob · 2026-01-15 09:30 UTC ↩ 回复 @alice

回复正文
`,
		},
		{
			name: "TC10_review_state",
			entry: github.Entry{
				Kind: github.EntryReview, Author: "alice", At: base,
				Body: "需要补充测试", ReviewState: "CHANGES_REQUESTED",
			},
			want: `### 📋 @alice · 2026-01-15 09:30 UTC（Review：Changes Requested）

> 需要补充测试
`,
		},
		{
			name: "TC11_answer_heading_and_marker",
			entry: github.Entry{
				Kind: github.EntryReply, Author: "bob", At: base, Body: "同意，方案 A 已验证可行。",
				ReplyTo: "alice", IsAnswer: true,
			},
			want: `### ✅ 💬 @bob · 2026-01-15 09:30 UTC ↩ 回复 @alice

> ✅ **已被标记为答案**

同意，方案 A 已验证可行。
`,
		},
		{
			name: "TC12_all_reaction_mappings_unknown_and_zero",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "hubot", At: base, Body: "评论",
				Reactions: []github.Reaction{
					{Slug: "+1", Count: 1},
					{Slug: "-1", Count: 2},
					{Slug: "laugh", Count: 3},
					{Slug: "hooray", Count: 4},
					{Slug: "confused", Count: 5},
					{Slug: "heart", Count: 6},
					{Slug: "rocket", Count: 7},
					{Slug: "eyes", Count: 8},
					{Slug: "unknown-slug", Count: 9},
					{Slug: "zero", Count: 0},
				},
			},
			opt: Options{EnableReactions: true},
			want: `### 💬 @hubot · 2026-01-15 09:30 UTC

评论

**Reactions:** 👍 1 👎 2 😄 3 🎉 4 😕 5 ❤️ 6 🚀 7 👀 8 unknown-slug 9
`,
		},
		{
			name: "TC12_reactions_flag_disabled",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "hubot", At: base, Body: "评论",
				Reactions: []github.Reaction{{Slug: "+1", Count: 3}},
			},
			opt: Options{},
			want: `### 💬 @hubot · 2026-01-15 09:30 UTC

评论
`,
		},
		{
			name: "TC12_zero_reactions_omit_line",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "hubot", At: base, Body: "评论",
				Reactions: []github.Reaction{{Slug: "+1", Count: 0}, {Slug: "unknown", Count: 0}},
			},
			opt: Options{EnableReactions: true},
			want: `### 💬 @hubot · 2026-01-15 09:30 UTC

评论
`,
		},
		{
			name: "TC13_user_links_enabled",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "octocat", At: base, Body: "评论",
			},
			opt: Options{EnableUserLinks: true},
			want: `### 💬 [@octocat](https://github.com/octocat) · 2026-01-15 09:30 UTC

评论
`,
		},
		{
			name: "TC13_user_links_disabled",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "octocat", At: base, Body: "评论",
			},
			opt: Options{},
			want: `### 💬 @octocat · 2026-01-15 09:30 UTC

评论
`,
		},
		{
			name: "TC13_reply_author_and_parent_links",
			entry: github.Entry{
				Kind: github.EntryReply, Author: "bob", At: base, Body: "回复", ReplyTo: "alice",
			},
			opt: Options{EnableUserLinks: true},
			want: `### 💬 [@bob](https://github.com/bob) · 2026-01-15 09:30 UTC ↩ 回复 [@alice](https://github.com/alice)

回复
`,
		},
		{
			name: "TC18_body_preserved_verbatim",
			entry: github.Entry{
				Kind: github.EntryComment, Author: "octocat", At: base,
				Body: "### 用户标题\n![img](https://example.com/image.png)\n---",
			},
			want: `### 💬 @octocat · 2026-01-15 09:30 UTC

### 用户标题
![img](https://example.com/image.png)
---
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := renderEntry(tt.entry, tt.opt)
			if got != tt.want {
				t.Errorf("renderEntry() =\n%s\n期望:\n%s", got, tt.want)
			}
		})
	}
}

// TC08：渲染层按调用顺序输出，不根据 At 重新排序（D-A3）。
func TestRenderEntryTC08InputOrder(t *testing.T) {
	base := time.Date(2026, time.January, 15, 9, 30, 0, 0, time.UTC)
	entries := []github.Entry{
		{Kind: github.EntryComment, Author: "later", At: base.Add(time.Hour), Body: "later body"},
		{Kind: github.EntryComment, Author: "earlier", At: base, Body: "earlier body"},
	}

	got := renderEntry(entries[0], Options{}) + renderEntry(entries[1], Options{})
	later := strings.Index(got, "@later")
	earlier := strings.Index(got, "@earlier")
	if later < 0 || earlier < 0 {
		t.Fatalf("渲染结果缺少测试条目:\n%s", got)
	}
	if later > earlier {
		t.Errorf("渲染层改变了输入顺序:\n%s", got)
	}
}
