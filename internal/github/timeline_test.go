package github

import (
	"reflect"
	"testing"
	"time"
)

// TestAssembleEntries 覆盖 tasks.md T2.4 的统一时间线组装契约。
// 纯函数签名由本红测固定：assembleEntries(comments, inline, reviews []Entry) []Entry。
// S1 已验证 Discussion 回复平铺在 comments 中，因此不设置独立的 replies 输入。
func TestAssembleEntries(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		comments []Entry
		inline   []Entry
		reviews  []Entry
		want     []Entry
	}{
		{
			name: "TC08_mixed_sources_chronological",
			comments: []Entry{
				{Kind: EntryComment, Author: "carol", At: base.Add(3 * time.Minute), Body: "later comment"},
				{Kind: EntryComment, Author: "erin", At: base.Add(2 * time.Minute), Body: "earlier comment"},
			},
			inline: []Entry{
				{Kind: EntryInline, Author: "bob", At: base.Add(time.Minute), Body: "inline", DiffHunk: "@@ -1 +1 @@\n-old\n+new"},
			},
			reviews: []Entry{
				{Kind: EntryReview, Author: "alice", At: base.Add(90 * time.Second), Body: "needs changes", ReviewState: "CHANGES_REQUESTED"},
			},
			want: []Entry{
				{Kind: EntryInline, Author: "bob", At: base.Add(time.Minute), Body: "inline", DiffHunk: "@@ -1 +1 @@\n-old\n+new"},
				{Kind: EntryReview, Author: "alice", At: base.Add(90 * time.Second), Body: "needs changes", ReviewState: "CHANGES_REQUESTED"},
				{Kind: EntryComment, Author: "erin", At: base.Add(2 * time.Minute), Body: "earlier comment"},
				{Kind: EntryComment, Author: "carol", At: base.Add(3 * time.Minute), Body: "later comment"},
			},
		},
		{
			name: "TC08_same_instant_stable_across_timezones",
			comments: []Entry{
				{Kind: EntryComment, Author: "first", At: base, Body: "first"},
				{Kind: EntryComment, Author: "second", At: base.In(time.FixedZone("UTC+8", 8*60*60)), Body: "same instant"},
				{Kind: EntryComment, Author: "third", At: base.Add(time.Minute), Body: "later"},
			},
			want: []Entry{
				{Kind: EntryComment, Author: "first", At: base, Body: "first"},
				{Kind: EntryComment, Author: "second", At: base.In(time.FixedZone("UTC+8", 8*60*60)), Body: "same instant"},
				{Kind: EntryComment, Author: "third", At: base.Add(time.Minute), Body: "later"},
			},
		},
		{
			name: "TC08_review_without_body_omitted",
			reviews: []Entry{
				{Kind: EntryReview, Author: "approver", At: base, Body: "", ReviewState: "APPROVED"},
				{Kind: EntryReview, Author: "reviewer", At: base.Add(time.Minute), Body: "review body", ReviewState: "COMMENTED"},
			},
			want: []Entry{
				{Kind: EntryReview, Author: "reviewer", At: base.Add(time.Minute), Body: "review body", ReviewState: "COMMENTED"},
			},
		},
		{
			name: "TC09_inline_diff_hunk_preserved",
			inline: []Entry{
				{Kind: EntryInline, Author: "bob", At: base, Body: "inline body", DiffHunk: "@@ -10,2 +10,2 @@\n-old\n+new"},
			},
			want: []Entry{
				{Kind: EntryInline, Author: "bob", At: base, Body: "inline body", DiffHunk: "@@ -10,2 +10,2 @@\n-old\n+new"},
			},
		},
		{
			name: "TC10_review_state_preserved",
			reviews: []Entry{
				{Kind: EntryReview, Author: "alice", At: base, Body: "approved with notes", ReviewState: "APPROVED"},
			},
			want: []Entry{
				{Kind: EntryReview, Author: "alice", At: base, Body: "approved with notes", ReviewState: "APPROVED"},
			},
		},
		{
			name: "TC10_reply_parent_author_preserved",
			comments: []Entry{
				{Kind: EntryReply, Author: "bob", At: base.Add(time.Minute), Body: "reply", ReplyTo: "alice"},
				{Kind: EntryComment, Author: "alice", At: base, Body: "parent"},
			},
			want: []Entry{
				{Kind: EntryComment, Author: "alice", At: base, Body: "parent"},
				{Kind: EntryReply, Author: "bob", At: base.Add(time.Minute), Body: "reply", ReplyTo: "alice"},
			},
		},
		{
			name: "TC11_answer_flag_preserved",
			comments: []Entry{
				{Kind: EntryComment, Author: "alice", At: base, Body: "parent"},
				{Kind: EntryReply, Author: "bob", At: base.Add(time.Minute), Body: "accepted answer", ReplyTo: "alice", IsAnswer: true},
			},
			want: []Entry{
				{Kind: EntryComment, Author: "alice", At: base, Body: "parent"},
				{Kind: EntryReply, Author: "bob", At: base.Add(time.Minute), Body: "accepted answer", ReplyTo: "alice", IsAnswer: true},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := assembleEntries(tt.comments, tt.inline, tt.reviews)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("assembleEntries() =\n%+v\n期望:\n%+v", got, tt.want)
			}
		})
	}
}
