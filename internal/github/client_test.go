package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bigwhite/issue2md/internal/parser"
)

// TestClientDo 覆盖 tasks.md T2.3 的客户端传输层契约。
// 私有方法签名由本红测固定：do(ctx, target, path, out)。
// 所有请求都经过真实 httptest.Server，不使用 mock（宪法 2.3）。
func TestClientDo(t *testing.T) {
	const requestPath = "/repos/octocat/hello-world/issues/4"

	tests := []struct {
		name          string
		token         string
		status        int
		body          string
		wantAuth      string
		wantDecoded   string
		wantErr       bool
		wantErrIs     error
		wantMessage   string
		wantTarget    string
		wantJSONError bool
	}{
		{
			name:        "TC06_token_authorization",
			token:       "secret-token",
			status:      http.StatusOK,
			body:        `{"message":"ok"}`,
			wantAuth:    "Bearer secret-token",
			wantDecoded: "ok",
		},
		{
			name:        "TC06_empty_token_no_authorization",
			status:      http.StatusOK,
			body:        `{"message":"ok"}`,
			wantAuth:    "",
			wantDecoded: "ok",
		},
		{
			name:        "TC04_not_found",
			status:      http.StatusNotFound,
			body:        `{"message":"Not Found"}`,
			wantErr:     true,
			wantErrIs:   ErrNotFound,
			wantMessage: "Not Found",
			wantTarget:  "octocat/hello-world#4",
		},
		{
			name:        "TC05_rate_limited_403",
			status:      http.StatusForbidden,
			body:        `{"message":"API rate limit exceeded"}`,
			wantErr:     true,
			wantErrIs:   ErrRateLimited,
			wantMessage: "API rate limit exceeded",
		},
		{
			name:        "TC05_rate_limited_429",
			status:      http.StatusTooManyRequests,
			body:        `{"message":"secondary rate limit"}`,
			wantErr:     true,
			wantErrIs:   ErrRateLimited,
			wantMessage: "secondary rate limit",
		},
		{
			name:        "other_non_2xx",
			status:      http.StatusInternalServerError,
			body:        `{"message":"server exploded"}`,
			wantErr:     true,
			wantMessage: "server exploded",
		},
		{
			name:          "invalid_json_response",
			status:        http.StatusOK,
			body:          `{"message": }`,
			wantErr:       true,
			wantJSONError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet {
					t.Errorf("请求方法 = %s，期望 GET", r.Method)
				}
				if r.URL.Path != requestPath {
					t.Errorf("请求路径 = %q，期望 %q", r.URL.Path, requestPath)
				}
				if got := r.Header.Get("Authorization"); got != tt.wantAuth {
					t.Errorf("Authorization = %q，期望 %q", got, tt.wantAuth)
				}

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.status)
				if _, err := w.Write([]byte(tt.body)); err != nil {
					t.Errorf("写入测试响应: %v", err)
				}
			}))
			defer server.Close()

			client, err := NewClient(tt.token, server.URL, nil)
			if err != nil {
				t.Fatalf("NewClient() 意外错误: %v", err)
			}

			target := parser.Target{
				Owner:  "octocat",
				Repo:   "hello-world",
				Number: 4,
				Kind:   parser.KindIssue,
			}
			var payload struct {
				Message string `json:"message"`
			}
			err = client.do(context.Background(), target, requestPath, &payload)

			if got := requests.Load(); got != 1 {
				t.Errorf("请求数 = %d，期望 1（fail-fast，不重试）", got)
			}

			if tt.wantErr {
				if err == nil {
					t.Fatal("do() 期望错误，实际成功")
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Errorf("do() 错误链应含 %v，实际: %v", tt.wantErrIs, err)
				}
				if tt.wantMessage != "" && !strings.Contains(err.Error(), tt.wantMessage) {
					t.Errorf("do() 错误应透传 %q，实际: %v", tt.wantMessage, err)
				}
				if tt.wantTarget != "" && !strings.Contains(err.Error(), tt.wantTarget) {
					t.Errorf("do() 错误应含目标 %q，实际: %v", tt.wantTarget, err)
				}
				if tt.wantJSONError {
					var syntaxErr *json.SyntaxError
					if !errors.As(err, &syntaxErr) {
						t.Errorf("do() 错误链应保留 *json.SyntaxError，实际: %v", err)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("do() 意外错误: %v", err)
			}
			if payload.Message != tt.wantDecoded {
				t.Errorf("解码 message = %q，期望 %q", payload.Message, tt.wantDecoded)
			}
		})
	}
}
