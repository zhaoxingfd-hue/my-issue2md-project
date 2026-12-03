package converter

import (
	"strings"
	"testing"
	"time"

	"github.com/bigwhite/issue2md/internal/github"
)

// TestConvert 覆盖 tasks.md T3.3 / spec §3.5 §5 的整档装配契约。
// 骨架顺序：frontmatter → # 标题 → 归档来源引用行 → ## 📄 主楼 → 分隔线 →
// ## 💬 时间线 (N 条)；主楼复用 renderEntry 的 user/时间格式（plan.md §6.2）。
func TestConvert(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)

	baseDoc := github.Document{
		Main: github.Main{
			Kind:      "issue",
			Number:    42,
			Title:     "Issue title",
			Body:      "主楼正文",
			Author:    "octocat",
			CreatedAt: base,
			State:     "open",
			URL:       "https://github.com/octocat/hello-world/issues/42",
			Labels:    []string{"bug"},
		},
		Entries: []github.Entry{
			{Kind: github.EntryComment, Author: "hubot", At: base.Add(90 * time.Minute), Body: "第一条评论"},
			{Kind: github.EntryComment, Author: "alice", At: base.Add(2 * time.Hour), Body: "第二条评论"},
		},
	}

	reactionsDoc := baseDoc // D-T3.3：主楼 Reactions 行的原料（spec §3.6）
	reactionsDoc.Main.Reactions = []github.Reaction{
		{Slug: "+1", Count: 3},
		{Slug: "heart", Count: 1},
		{Slug: "rocket", Count: 0}, // 零值项不出现（spec §3.6）
	}
	reactionsDoc.Entries = []github.Entry{
		{
			Kind: github.EntryComment, Author: "hubot",
			At: base.Add(90 * time.Minute), Body: "第一条评论",
			Reactions: []github.Reaction{{Slug: "-1", Count: 1}},
		},
	}

	emptyDoc := baseDoc
	emptyDoc.Entries = nil

	tests := []struct {
		name string
		doc  github.Document
		opt  Options
		want string
	}{
		{
			name: "TC13_skeleton_flags_off",
			doc:  baseDoc,
			opt:  Options{},
			want: `---
title: "Issue title"
type: issue
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/42"
labels: ["bug"]
---

# Issue title

> 归档自：[octocat/hello-world#42](https://github.com/octocat/hello-world/issues/42) · @octocat · 2026-01-15 08:00 UTC

## 📄 主楼 — @octocat · 2026-01-15 08:00 UTC

主楼正文

---

## 💬 时间线 (2 条)

### 💬 @hubot · 2026-01-15 09:30 UTC

第一条评论

### 💬 @alice · 2026-01-15 10:00 UTC

第二条评论
`,
		},
		{
			name: "TC13_skeleton_user_links_on",
			doc:  baseDoc,
			opt:  Options{EnableUserLinks: true},
			want: `---
title: "Issue title"
type: issue
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/42"
labels: ["bug"]
---

# Issue title

> 归档自：[octocat/hello-world#42](https://github.com/octocat/hello-world/issues/42) · [@octocat](https://github.com/octocat) · 2026-01-15 08:00 UTC

## 📄 主楼 — [@octocat](https://github.com/octocat) · 2026-01-15 08:00 UTC

主楼正文

---

## 💬 时间线 (2 条)

### 💬 [@hubot](https://github.com/hubot) · 2026-01-15 09:30 UTC

第一条评论

### 💬 [@alice](https://github.com/alice) · 2026-01-15 10:00 UTC

第二条评论
`,
		},
		{
			name: "TC12_reactions_propagate_to_main_and_entries",
			doc:  reactionsDoc,
			opt:  Options{EnableReactions: true},
			want: `---
title: "Issue title"
type: issue
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/42"
labels: ["bug"]
---

# Issue title

> 归档自：[octocat/hello-world#42](https://github.com/octocat/hello-world/issues/42) · @octocat · 2026-01-15 08:00 UTC

## 📄 主楼 — @octocat · 2026-01-15 08:00 UTC

主楼正文

**Reactions:** 👍 3 ❤️ 1

---

## 💬 时间线 (1 条)

### 💬 @hubot · 2026-01-15 09:30 UTC

第一条评论

**Reactions:** 👎 1
`,
		},
		{
			name: "skeleton_empty_timeline_zero_count",
			doc:  emptyDoc,
			opt:  Options{},
			want: `---
title: "Issue title"
type: issue
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/42"
labels: ["bug"]
---

# Issue title

> 归档自：[octocat/hello-world#42](https://github.com/octocat/hello-world/issues/42) · @octocat · 2026-01-15 08:00 UTC

## 📄 主楼 — @octocat · 2026-01-15 08:00 UTC

主楼正文

---

## 💬 时间线 (0 条)
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Convert(tt.doc, tt.opt)
			if got != tt.want {
				t.Errorf("Convert() =\n%s\n期望:\n%s", got, tt.want)
			}
		})
	}
}

// TC08：装配层按 Document.Entries 输入顺序渲染，不重新排序（D-A3；
// 排序责任在 github.Fetch）。计数 N 与 Entries 长度一致。
func TestConvertTC08AssemblyOrder(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	doc := github.Document{
		Main: github.Main{
			Kind:      "issue",
			Number:    1,
			Title:     "Order check",
			Body:      "主楼",
			Author:    "octocat",
			CreatedAt: base,
			State:     "open",
			URL:       "https://github.com/octocat/hello-world/issues/1",
		},
		// 故意非时间序：latest(11:00) → reviewer(09:00) → middle(10:00)
		Entries: []github.Entry{
			{Kind: github.EntryComment, Author: "latest", At: base.Add(3 * time.Hour), Body: "latest body"},
			{Kind: github.EntryReview, Author: "reviewer", At: base.Add(time.Hour), Body: "review body", ReviewState: "APPROVED"},
			{Kind: github.EntryComment, Author: "middle", At: base.Add(2 * time.Hour), Body: "middle body"},
		},
	}

	got := Convert(doc, Options{})
	if !strings.Contains(got, "## 💬 时间线 (3 条)") {
		t.Errorf("时间线计数应与 Entries 长度一致:\n%s", got)
	}
	latest := strings.Index(got, "@latest")
	reviewer := strings.Index(got, "@reviewer")
	middle := strings.Index(got, "@middle")
	if latest < 0 || reviewer < 0 || middle < 0 {
		t.Fatalf("输出缺少测试条目:\n%s", got)
	}
	if !(latest < reviewer && reviewer < middle) {
		t.Errorf("装配层改变了 Entries 输入顺序:\n%s", got)
	}
}
