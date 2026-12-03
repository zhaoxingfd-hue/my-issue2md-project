package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bigwhite/issue2md/internal/parser"
)

type fetchRequestLog struct {
	mu     sync.Mutex
	counts map[string]int
}

func newFetchRequestLog() *fetchRequestLog {
	return &fetchRequestLog{counts: make(map[string]int)}
}

func (l *fetchRequestLog) add(path string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.counts[path]++
}

func (l *fetchRequestLog) snapshot() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make(map[string]int, len(l.counts))
	for path, count := range l.counts {
		result[path] = count
	}
	return result
}

func assertFetchRequests(t *testing.T, log *fetchRequestLog, want map[string]int) {
	t.Helper()
	if got := log.snapshot(); !reflect.DeepEqual(got, want) {
		t.Errorf("实际端点请求 = %v，期望 %v", got, want)
	}
}

// newFetchTestServer 返回只服务于预制响应的真实 HTTP 测试服务器。
// 每个列表端点都必须携带 per_page=100；未登记的端点视为测试失败。
func newFetchTestServer(t *testing.T, responses map[string]string) (string, *fetchRequestLog) {
	t.Helper()
	log := newFetchRequestLog()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Path)
		if r.Method != http.MethodGet {
			t.Errorf("请求方法 = %s，期望 GET", r.Method)
		}
		if strings.HasSuffix(r.URL.Path, "/comments") || strings.HasSuffix(r.URL.Path, "/reviews") {
			if got := r.URL.Query().Get("per_page"); got != "100" {
				t.Errorf("%s 的 per_page = %q，期望 100", r.URL.Path, got)
			}
		}

		body, ok := responses[r.URL.Path]
		if !ok {
			t.Errorf("请求了未登记的端点: %s", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			if _, err := w.Write([]byte(`{"message":"unexpected endpoint"}`)); err != nil {
				t.Errorf("写入错误响应: %v", err)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("写入测试响应: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, log
}

func TestFetchEndpointMatrix(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	discussionBase := time.Date(2026, time.March, 1, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name      string
		target    parser.Target
		responses map[string]string
		want      Document
	}{
		{
			name:   "issue_endpoints",
			target: parser.Target{Owner: "octocat", Repo: "hello-world", Number: 1, Kind: parser.KindIssue},
			responses: map[string]string{
				"/repos/octocat/hello-world/issues/1": `{
					"number":1,"title":"Issue title","body":"Issue body",
					"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z",
					"state":"open","labels":[{"name":"bug"},{"name":"help-wanted"}],
					"html_url":"https://github.com/octocat/hello-world/issues/1",
					"reactions":{"total_count":4,"+1":3,"hooray":1}
				}`,
				"/repos/octocat/hello-world/issues/1/comments": `[
					{"id":10,"user":{"login":"hubot"},"created_at":"2026-01-15T09:30:00Z","body":"Issue comment"}
				]`,
			},
			want: Document{
				Main: Main{
					Kind: parser.KindIssue, Number: 1, Title: "Issue title", Body: "Issue body",
					Author: "octocat", CreatedAt: base, State: "open", Labels: []string{"bug", "help-wanted"},
					URL:       "https://github.com/octocat/hello-world/issues/1",
					Reactions: []Reaction{{Slug: "+1", Count: 3}, {Slug: "hooray", Count: 1}}, // T1.6b（D-T3.2/D-T3.3）
				},
				Entries: []Entry{
					{Kind: EntryComment, Author: "hubot", At: base.Add(90 * time.Minute), Body: "Issue comment"},
				},
			},
		},
		{
			name:   "pull_request_endpoints",
			target: parser.Target{Owner: "octocat", Repo: "hello-world", Number: 2, Kind: parser.KindPullRequest},
			responses: map[string]string{
				"/repos/octocat/hello-world/pulls/2": `{
					"number":2,"title":"PR title","body":"PR body",
					"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z",
					"state":"closed","merged":true,"labels":[{"name":"bug"}],
					"html_url":"https://github.com/octocat/hello-world/pull/2"
				}`,
				"/repos/octocat/hello-world/issues/2/comments": `[
					{"id":20,"user":{"login":"hubot"},"created_at":"2026-01-15T09:00:00Z","body":"Timeline comment"}
				]`,
				"/repos/octocat/hello-world/pulls/2/comments": `[
					{"id":21,"user":{"login":"bob"},"created_at":"2026-01-15T10:00:00Z","body":"Inline comment","diff_hunk":"@@ -1 +1 @@\n-old\n+new"}
				]`,
				"/repos/octocat/hello-world/pulls/2/reviews": `[
					{"id":22,"user":{"login":"approver"},"submitted_at":"2026-01-15T10:30:00Z","body":"","state":"APPROVED"},
					{"id":23,"user":{"login":"alice"},"submitted_at":"2026-01-15T11:00:00Z","body":"Needs tests","state":"CHANGES_REQUESTED"}
				]`,
			},
			want: Document{
				Main: Main{
					Kind: parser.KindPullRequest, Number: 2, Title: "PR title", Body: "PR body",
					Author: "octocat", CreatedAt: base, State: "merged", Labels: []string{"bug"},
					URL: "https://github.com/octocat/hello-world/pull/2",
				},
				Entries: []Entry{
					{Kind: EntryComment, Author: "hubot", At: base.Add(time.Hour), Body: "Timeline comment"},
					{Kind: EntryInline, Author: "bob", At: base.Add(2 * time.Hour), Body: "Inline comment", DiffHunk: "@@ -1 +1 @@\n-old\n+new"},
					{Kind: EntryReview, Author: "alice", At: base.Add(3 * time.Hour), Body: "Needs tests", ReviewState: "CHANGES_REQUESTED"},
				},
			},
		},
		{
			name:   "discussion_endpoints_with_reply_and_answer",
			target: parser.Target{Owner: "octocat", Repo: "hello-world", Number: 3, Kind: parser.KindDiscussion},
			responses: map[string]string{
				"/repos/octocat/hello-world/discussions/3": `{
					"number":3,"title":"Discussion title","body":"Discussion body",
					"user":{"login":"octocat"},"created_at":"2026-03-01T10:00:00Z","state":"open",
					"html_url":"https://github.com/octocat/hello-world/discussions/3",
					"answer_html_url":"https://github.com/octocat/hello-world/discussions/3#discussioncomment-102",
					"answer_chosen_at":"2026-03-01T11:00:00Z"
				}`,
				"/repos/octocat/hello-world/discussions/3/comments": `[
					{"id":101,"parent_id":null,"user":{"login":"alice"},"created_at":"2026-03-01T10:00:00Z","body":"Parent comment"},
					{"id":102,"parent_id":101,"user":{"login":"bob"},"created_at":"2026-03-01T10:30:00Z","body":"Accepted reply"}
				]`,
			},
			want: Document{
				Main: Main{
					Kind: parser.KindDiscussion, Number: 3, Title: "Discussion title", Body: "Discussion body",
					Author: "octocat", CreatedAt: discussionBase, State: "open",
					URL: "https://github.com/octocat/hello-world/discussions/3",
				},
				Entries: []Entry{
					{Kind: EntryComment, Author: "alice", At: discussionBase, Body: "Parent comment"},
					{Kind: EntryReply, Author: "bob", At: discussionBase.Add(30 * time.Minute), Body: "Accepted reply", ReplyTo: "alice", IsAnswer: true},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			serverURL, log := newFetchTestServer(t, tt.responses)
			client, err := NewClient("", serverURL, nil)
			if err != nil {
				t.Fatalf("NewClient() 意外错误: %v", err)
			}

			got, err := client.Fetch(context.Background(), tt.target)
			if err != nil {
				t.Fatalf("Fetch() 意外错误: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Fetch() =\n%+v\n期望:\n%+v", got, tt.want)
			}

			wantRequests := make(map[string]int, len(tt.responses))
			for path := range tt.responses {
				wantRequests[path] = 1
			}
			assertFetchRequests(t, log, wantRequests)
		})
	}
}

func TestFetchTC02IssueToPullRequest(t *testing.T) {
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	responses := map[string]string{
		"/repos/octocat/hello-world/issues/4": `{
			"number":4,"title":"Actually a PR","body":"PR body",
			"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z","state":"open",
			"html_url":"https://github.com/octocat/hello-world/pull/4",
			"pull_request":{"url":"https://api.github.com/repos/octocat/hello-world/pulls/4"}
		}`,
		"/repos/octocat/hello-world/issues/4/comments": `[
			{"id":40,"user":{"login":"hubot"},"created_at":"2026-01-15T09:00:00Z","body":"Timeline comment"}
		]`,
		"/repos/octocat/hello-world/pulls/4/comments": `[
			{"id":41,"user":{"login":"bob"},"created_at":"2026-01-15T10:00:00Z","body":"Inline comment","diff_hunk":"@@ -2 +2 @@\n-old\n+new"}
		]`,
		"/repos/octocat/hello-world/pulls/4/reviews": `[
			{"id":42,"user":{"login":"alice"},"submitted_at":"2026-01-15T11:00:00Z","body":"Looks good","state":"APPROVED"}
		]`,
	}
	serverURL, log := newFetchTestServer(t, responses)
	client, err := NewClient("", serverURL, nil)
	if err != nil {
		t.Fatalf("NewClient() 意外错误: %v", err)
	}

	got, err := client.Fetch(context.Background(), parser.Target{
		Owner: "octocat", Repo: "hello-world", Number: 4, Kind: parser.KindIssue,
	})
	if err != nil {
		t.Fatalf("Fetch() 意外错误: %v", err)
	}
	want := Document{
		Main: Main{
			Kind: parser.KindPullRequest, Number: 4, Title: "Actually a PR", Body: "PR body",
			Author: "octocat", CreatedAt: base, State: "open",
			URL: "https://github.com/octocat/hello-world/pull/4",
		},
		Entries: []Entry{
			{Kind: EntryComment, Author: "hubot", At: base.Add(time.Hour), Body: "Timeline comment"},
			{Kind: EntryInline, Author: "bob", At: base.Add(2 * time.Hour), Body: "Inline comment", DiffHunk: "@@ -2 +2 @@\n-old\n+new"},
			{Kind: EntryReview, Author: "alice", At: base.Add(3 * time.Hour), Body: "Looks good", ReviewState: "APPROVED"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TC02 Fetch() =\n%+v\n期望:\n%+v", got, want)
	}

	// TC02 复用 Issue 元数据，仅追加 PR 行内评论和 Review（plan.md §6.1）。
	wantRequests := map[string]int{
		"/repos/octocat/hello-world/issues/4":          1,
		"/repos/octocat/hello-world/issues/4/comments": 1,
		"/repos/octocat/hello-world/pulls/4/comments":  1,
		"/repos/octocat/hello-world/pulls/4/reviews":   1,
	}
	assertFetchRequests(t, log, wantRequests)
}

func TestFetchTC02IssueToMergedPullRequest(t *testing.T) {
	responses := map[string]string{
		"/repos/octocat/hello-world/issues/5": `{
			"number":5,"title":"Merged PR","body":"PR body",
			"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z","state":"closed",
			"html_url":"https://github.com/octocat/hello-world/pull/5",
			"pull_request":{"merged_at":"2026-01-15T12:00:00Z"}
		}`,
		"/repos/octocat/hello-world/issues/5/comments": `[]`,
		"/repos/octocat/hello-world/pulls/5/comments":  `[]`,
		"/repos/octocat/hello-world/pulls/5/reviews":   `[]`,
	}
	serverURL, _ := newFetchTestServer(t, responses)
	client, err := NewClient("", serverURL, nil)
	if err != nil {
		t.Fatalf("NewClient() 意外错误: %v", err)
	}

	doc, err := client.Fetch(context.Background(), parser.Target{
		Owner: "octocat", Repo: "hello-world", Number: 5, Kind: parser.KindIssue,
	})
	if err != nil {
		t.Fatalf("Fetch() 意外错误: %v", err)
	}
	if doc.Main.State != "merged" {
		t.Errorf("Issue URL 指向已合并 PR 时 state = %q，期望 merged", doc.Main.State)
	}
}

func TestFetchTC07Pagination(t *testing.T) {
	const (
		metadataPath = "/repos/octocat/hello-world/issues/7"
		commentsPath = "/repos/octocat/hello-world/issues/7/comments"
	)
	base := time.Date(2026, time.January, 15, 8, 0, 0, 0, time.UTC)
	log := newFetchRequestLog()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Path)
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case metadataPath:
			if _, err := w.Write([]byte(`{
				"number":7,"title":"Paged issue","body":"Issue body",
				"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z","state":"open"
			}`)); err != nil {
				t.Errorf("写入元数据响应: %v", err)
			}
		case commentsPath:
			if got := r.URL.Query().Get("per_page"); got != "100" {
				t.Errorf("per_page = %q，期望 100", got)
			}
			switch r.URL.Query().Get("page") {
			case "", "1":
				// next 故意省略 per_page，客户端追页时仍必须补回 100。
				nextURL := fmt.Sprintf("http://%s%s?page=2", r.Host, commentsPath)
				w.Header().Set("Link", fmt.Sprintf("<%s>; rel=\"next\"", nextURL))
				if _, err := w.Write([]byte(`[
					{"id":70,"user":{"login":"first"},"created_at":"2026-01-15T09:00:00Z","body":"Page one"}
				]`)); err != nil {
					t.Errorf("写入第一页: %v", err)
				}
			case "2":
				if _, err := w.Write([]byte(`[
					{"id":71,"user":{"login":"second"},"created_at":"2026-01-15T10:00:00Z","body":"Page two"}
				]`)); err != nil {
					t.Errorf("写入第二页: %v", err)
				}
			default:
				t.Errorf("未知评论页码: %q", r.URL.Query().Get("page"))
				w.WriteHeader(http.StatusBadRequest)
			}
		default:
			t.Errorf("请求了未登记的端点: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client, err := NewClient("", server.URL, nil)
	if err != nil {
		t.Fatalf("NewClient() 意外错误: %v", err)
	}
	got, err := client.Fetch(context.Background(), parser.Target{
		Owner: "octocat", Repo: "hello-world", Number: 7, Kind: parser.KindIssue,
	})
	if err != nil {
		t.Fatalf("Fetch() 意外错误: %v", err)
	}
	want := Document{
		Main: Main{
			Kind: parser.KindIssue, Number: 7, Title: "Paged issue", Body: "Issue body",
			Author: "octocat", CreatedAt: base, State: "open",
		},
		Entries: []Entry{
			{Kind: EntryComment, Author: "first", At: base.Add(time.Hour), Body: "Page one"},
			{Kind: EntryComment, Author: "second", At: base.Add(2 * time.Hour), Body: "Page two"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TC07 Fetch() =\n%+v\n期望:\n%+v", got, want)
	}
	assertFetchRequests(t, log, map[string]int{metadataPath: 1, commentsPath: 2})
}

func TestFetchContextCancellation(t *testing.T) {
	log := newFetchRequestLog()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r.URL.Path)
		if _, err := w.Write([]byte(`{}`)); err != nil {
			t.Errorf("写入响应: %v", err)
		}
	}))
	defer server.Close()

	client, err := NewClient("", server.URL, nil)
	if err != nil {
		t.Fatalf("NewClient() 意外错误: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = client.Fetch(ctx, parser.Target{
		Owner: "octocat", Repo: "hello-world", Number: 8, Kind: parser.KindIssue,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Fetch() 错误链应含 context.Canceled，实际: %v", err)
	}
	assertFetchRequests(t, log, map[string]int{})
}
