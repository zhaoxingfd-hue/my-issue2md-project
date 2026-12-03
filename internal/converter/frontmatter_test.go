package converter

import (
	"testing"
	"time"

	"github.com/bigwhite/issue2md/internal/github"
)

// TestBuildFrontmatter 覆盖 tasks.md T3.1 / spec §3.5 的 YAML frontmatter 契约。
// 签名固定为 buildFrontmatter(m github.Main) string；字段顺序与空白均纳入断言。
func TestBuildFrontmatter(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		main github.Main
		want string
	}{
		{
			name: "TC17_issue_all_fields",
			main: github.Main{
				Kind:      "issue",
				Number:    42,
				Title:     "Issue title",
				Author:    "octocat",
				CreatedAt: base,
				State:     "open",
				URL:       "https://github.com/octocat/hello-world/issues/42",
				Labels:    []string{"bug", "help-wanted"},
			},
			want: `---
title: "Issue title"
type: issue
number: 42
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/42"
labels: ["bug", "help-wanted"]
---
`,
		},
		{
			name: "TC17_discussion_nil_labels_omitted",
			main: github.Main{
				Kind:      "discussion",
				Number:    3,
				Title:     "Discussion title",
				Author:    "alice",
				CreatedAt: time.Date(2026, time.March, 1, 10, 0, 0, 0, time.UTC),
				State:     "open",
				URL:       "https://github.com/octocat/hello-world/discussions/3",
				Labels:    nil,
			},
			want: `---
title: "Discussion title"
type: discussion
number: 3
author: "alice"
created_at: 2026-03-01T10:00:00Z
state: open
url: "https://github.com/octocat/hello-world/discussions/3"
---
`,
		},
		{
			name: "TC17_pull_request_merged_empty_non_nil_labels",
			main: github.Main{
				Kind:      "pull_request",
				Number:    7,
				Title:     "Merged PR",
				Author:    "bob",
				CreatedAt: base,
				State:     "merged",
				URL:       "https://github.com/octocat/hello-world/pull/7",
				Labels:    []string{},
			},
			want: `---
title: "Merged PR"
type: pull_request
number: 7
author: "bob"
created_at: 2026-01-15T08:00:00Z
state: merged
url: "https://github.com/octocat/hello-world/pull/7"
labels: []
---
`,
		},
		{
			name: "TC17_title_quotes_and_newline_escaped",
			main: github.Main{
				Kind:      "issue",
				Number:    8,
				Title:     "first line\nsecond \"quoted\" line",
				Author:    "octocat",
				CreatedAt: base,
				State:     "open",
				URL:       "https://github.com/octocat/hello-world/issues/8",
			},
			want: `---
title: "first line\nsecond \"quoted\" line"
type: issue
number: 8
author: "octocat"
created_at: 2026-01-15T08:00:00Z
state: open
url: "https://github.com/octocat/hello-world/issues/8"
---
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := buildFrontmatter(tt.main)
			if got != tt.want {
				t.Errorf("buildFrontmatter() =\n%s\n期望:\n%s", got, tt.want)
			}
		})
	}
}
