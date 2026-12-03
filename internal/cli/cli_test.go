package cli

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bigwhite/issue2md/internal/github"
)

// 端到端测试的固定 GitHub 目标与预制 API 响应。html_url 取 github.com 生产
// 形态（归档行来源），端点地址指向 httptest 后端——零网络（宪法 2.3）。
const (
	e2eURL      = "https://github.com/octocat/hello-world/issues/1"
	e2eMetadata = `{
		"number":1,"title":"E2E 标题","body":"主楼内容",
		"user":{"login":"octocat"},"created_at":"2026-01-15T08:00:00Z","state":"open",
		"html_url":"https://github.com/octocat/hello-world/issues/1"
	}`
	e2eComments = `[
		{"id":10,"user":{"login":"hubot"},"created_at":"2026-01-15T09:30:00Z","body":"端到端评论"}
	]`
)

// noEnv 是无环境变量的 getenv 注入（生产路径下 client==nil 时由 Run 读取
// GITHUB_TOKEN；本测试经注入 client 走 httptest 后端，见 TC06 用例说明）。
func noEnv(string) string { return "" }

type failingWriter struct {
	err error
}

func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func TestRunDiagnosticWriteFailure(t *testing.T) {
	var stdout bytes.Buffer
	stderr := failingWriter{err: errors.New("stderr unavailable")}
	if code := Run(nil, &stdout, stderr, noEnv, nil); code != 3 {
		t.Errorf("诊断输出失败时退出码 = %d，期望 3", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("诊断输出失败时 stdout 应为空，实际: %q", stdout.String())
	}
}

// newE2EBackend 返回注入用 *github.Client 与请求计数器。
// 计数器用于 TC-16 的"前置校验先于任何 API 请求"（fail-fast）断言。
func newE2EBackend(t *testing.T, token string, handler http.HandlerFunc) (*github.Client, *int32) {
	t.Helper()
	var requests int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := github.NewClient(token, server.URL, nil)
	if err != nil {
		t.Fatalf("构造注入客户端: %v", err)
	}
	return client, &requests
}

// e2eGoodHandler 服务完整的 Issue 元数据与评论（单页）。
func e2eGoodHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/repos/octocat/hello-world/issues/1":
		_, _ = w.Write([]byte(e2eMetadata))
	case "/repos/octocat/hello-world/issues/1/comments":
		_, _ = w.Write([]byte(e2eComments))
	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"unexpected endpoint"}`))
	}
}

// assertDocumentFragments 断言转换产物覆盖管线各环节的关键形态：
// frontmatter / 标题 / 归档行 / 主楼标题 / 时间线标题 / 条目正文。
func assertDocumentFragments(t *testing.T, content string) {
	t.Helper()
	for _, fragment := range []string{
		`title: "E2E 标题"`,
		"# E2E 标题",
		"> 归档自：[octocat/hello-world#1](https://github.com/octocat/hello-world/issues/1)",
		"## 📄 主楼 — @octocat · 2026-01-15 08:00 UTC",
		"## 💬 时间线 (1 条)",
		"端到端评论",
	} {
		if !strings.Contains(content, fragment) {
			t.Errorf("输出缺少关键片段 %q", fragment)
		}
	}
}

// usageVerify 是 TC-03 用法错误的公共断言：stdout 零字节、
// stderr 含中文用法提示（spec §4.2 退出码表）。
func usageVerify(t *testing.T, stdout, stderr string) {
	t.Helper()
	if stdout != "" {
		t.Errorf("用法错误时 stdout 应为零字节，实际: %q", stdout)
	}
	if !strings.Contains(stderr, "用法") {
		t.Errorf("stderr 应含中文用法提示，实际: %s", stderr)
	}
}

// TestRun 覆盖 tasks.md T4.3 的 CLI 编排端到端契约（D-T1 五参数注入，
// API 侧经 httptest 客户端注入，零网络）。退出码契约见 spec §4.2：
// 0 成功 / 1 用法 / 2 API / 3 写文件。
func TestRun(t *testing.T) {
	tests := []struct {
		name     string
		wantCode int
		// setup 准备参数与环境，返回注入参数与结果断言（verify 可为 nil）
		setup func(t *testing.T) (args []string, getenv func(string) string, client *github.Client, verify func(t *testing.T, stdout, stderr string))
	}{
		{
			name:     "TC03_bare_number",
			wantCode: 1,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				return []string{"123"}, noEnv, nil, usageVerify
			},
		},
		{
			name:     "TC03_non_github_url",
			wantCode: 1,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				return []string{"https://gitlab.com/golang/go/issues/1"}, noEnv, nil, usageVerify
			},
		},
		{
			name:     "TC03_missing_url",
			wantCode: 1,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				return []string{}, noEnv, nil, usageVerify
			},
		},
		{
			name:     "TC03_unknown_flag",
			wantCode: 1,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				return []string{"-unknown-flag", e2eURL}, noEnv, nil, usageVerify
			},
		},
		{
			name:     "TC14_stdout_output",
			wantCode: 0,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				client, _ := newE2EBackend(t, "", e2eGoodHandler)
				return []string{e2eURL}, noEnv, client, func(t *testing.T, stdout, stderr string) {
					assertDocumentFragments(t, stdout)
					if stderr != "" {
						t.Errorf("成功运行 stderr 应为空（spec §4.2），实际: %s", stderr)
					}
				}
			},
		},
		{
			name:     "TC14_file_output",
			wantCode: 0,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				client, _ := newE2EBackend(t, "", e2eGoodHandler)
				outfile := filepath.Join(t.TempDir(), "out.md")
				return []string{e2eURL, outfile}, noEnv, client, func(t *testing.T, stdout, _ string) {
					if stdout != "" {
						t.Errorf("指定 output_file 时 stdout 应为零字节，实际: %q", stdout)
					}
					data, err := os.ReadFile(outfile)
					if err != nil {
						t.Fatalf("读取输出文件: %v", err)
					}
					assertDocumentFragments(t, string(data))
				}
			},
		},
		{
			name:     "TC15_page2_failure_atomicity",
			wantCode: 2,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				handler := func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					switch {
					case r.URL.Path == "/repos/octocat/hello-world/issues/1":
						_, _ = w.Write([]byte(e2eMetadata))
					case r.URL.Path == "/repos/octocat/hello-world/issues/1/comments" && r.URL.Query().Get("page") == "2":
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte(`{"message":"second page exploded"}`))
					case r.URL.Path == "/repos/octocat/hello-world/issues/1/comments":
						next := fmt.Sprintf("http://%s%s?page=2", r.Host, r.URL.Path)
						w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next"`, next))
						_, _ = w.Write([]byte(e2eComments))
					default:
						w.WriteHeader(http.StatusNotFound)
						_, _ = w.Write([]byte(`{"message":"unexpected endpoint"}`))
					}
				}
				client, _ := newE2EBackend(t, "", handler)
				outfile := filepath.Join(t.TempDir(), "out.md")
				return []string{e2eURL, outfile}, noEnv, client, func(t *testing.T, stdout, stderr string) {
					if stdout != "" {
						t.Errorf("API 失败时 stdout 应为零字节，实际: %q", stdout)
					}
					if _, err := os.Stat(outfile); !os.IsNotExist(err) {
						t.Errorf("output_file 不应被创建，Stat err = %v", err)
					}
					if stderr == "" {
						t.Error("API 失败时 stderr 应有透传信息")
					}
				}
			},
		},
		{
			name:     "TC16_dir_target_fail_fast",
			wantCode: 3,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				client, requests := newE2EBackend(t, "", e2eGoodHandler)
				target := filepath.Join(t.TempDir(), "occupied")
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatalf("准备目标目录: %v", err)
				}
				return []string{e2eURL, target}, noEnv, client, func(t *testing.T, stdout, stderr string) {
					if !strings.Contains(stderr, target) {
						t.Errorf("stderr 应含目标路径 %q，实际: %s", target, stderr)
					}
					// plan.md §6.3 / T4.4：output_file 前置校验先于任何 API 请求。
					if got := atomic.LoadInt32(requests); got != 0 {
						t.Errorf("前置校验应先于任何 API 请求（fail-fast），实际请求数 = %d", got)
					}
				}
			},
		},
		{
			name:     "TC04_not_found_passthrough",
			wantCode: 2,
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				handler := func(w http.ResponseWriter, _ *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusNotFound)
					_, _ = w.Write([]byte(`{"message":"Not Found"}`))
				}
				client, _ := newE2EBackend(t, "", handler)
				return []string{e2eURL}, noEnv, client, func(t *testing.T, stdout, stderr string) {
					if stdout != "" {
						t.Errorf("API 失败时 stdout 应为零字节，实际: %q", stdout)
					}
					// spec §4.2：透传 GitHub message + owner/repo#n + HTTP 状态码。
					for _, fragment := range []string{"Not Found", "octocat/hello-world#1", "404"} {
						if !strings.Contains(stderr, fragment) {
							t.Errorf("stderr 应透传 %q，实际: %s", fragment, stderr)
						}
					}
				}
			},
		},
		{
			name:     "TC06_token_header_end_to_end",
			wantCode: 0,
			// D-T1：client==nil 的生产路径硬编码 api.github.com，零网络约束下
			// 不可注入；故本用例注入携带 token 的客户端，端到端复核"token 非空
			// → 请求头携带 Bearer"贯穿 Run→Fetch 全链（构造装配线归 T4.4）。
			setup: func(t *testing.T) ([]string, func(string) string, *github.Client, func(*testing.T, string, string)) {
				const token = "e2e-secret-token"
				handler := func(w http.ResponseWriter, r *http.Request) {
					if got := r.Header.Get("Authorization"); got != "Bearer "+token {
						t.Errorf("Authorization 头 = %q，期望 %q", got, "Bearer "+token)
					}
					e2eGoodHandler(w, r)
				}
				client, _ := newE2EBackend(t, token, handler)
				getenv := func(key string) string {
					if key == "GITHUB_TOKEN" {
						return token
					}
					return ""
				}
				return []string{e2eURL}, getenv, client, nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args, getenv, client, verify := tt.setup(t)
			var stdout, stderr bytes.Buffer
			code := Run(args, &stdout, &stderr, getenv, client)
			if code != tt.wantCode {
				t.Fatalf("Run() 退出码 = %d，期望 %d\nstderr: %s", code, tt.wantCode, stderr.String())
			}
			if verify != nil {
				verify(t, stdout.String(), stderr.String())
			}
		})
	}
}
