package parser

import (
	"errors"
	"strconv"
	"testing"
)

// TestParseURL 覆盖 spec §3.2 的 URL 识别契约：
//   - TC-01（spec §6）：三种合法 URL，Owner/Repo/Number/Kind 全字段断言
//   - TC-03 解析侧（tasks.md T1.2）：非法输入一律 errors.Is(err, ErrInvalidURL)
//
// 签名按 plan.md §5：ParseURL(rawURL string) (Target, error)。
// 红测依据 tasks.md §0.1：引用尚未实现的签名，编译失败即合法红灯。
func TestParseURL(t *testing.T) {
	tests := []struct {
		name       string
		rawURL     string
		want       Target
		wantErr    error // nil 表示期望成功；非 nil 表示期望错误链含该哨兵
		wantNumErr bool  // true 表示期望错误链保留 *strconv.NumError
	}{
		// ── TC-01：三种合法 URL（spec §3.2 表格形态）──
		{
			name:   "TC01_issue_url",
			rawURL: "https://github.com/golang/go/issues/1",
			want:   Target{Owner: "golang", Repo: "go", Number: 1, Kind: KindIssue},
		},
		{
			name:   "TC01_pull_url",
			rawURL: "https://github.com/golang/go/pull/2",
			want:   Target{Owner: "golang", Repo: "go", Number: 2, Kind: KindPullRequest},
		},
		{
			name:   "TC01_discussion_url",
			rawURL: "https://github.com/golang/go/discussions/3",
			want:   Target{Owner: "golang", Repo: "go", Number: 3, Kind: KindDiscussion},
		},

		// ── TC-03（解析侧）：全部返回 ErrInvalidURL（spec §3.2：不接受裸编号、
		//    api.github.com 形态或其他平台的 URL）──
		{name: "TC03_bare_number", rawURL: "123", wantErr: ErrInvalidURL},
		{name: "TC03_api_github_url", rawURL: "https://api.github.com/repos/golang/go/issues/1", wantErr: ErrInvalidURL},
		{name: "TC03_non_github_domain", rawURL: "https://gitlab.com/golang/go/issues/1", wantErr: ErrInvalidURL},
		{name: "TC03_missing_url", rawURL: "", wantErr: ErrInvalidURL},
		{name: "TC03_missing_number", rawURL: "https://github.com/golang/go/issues", wantErr: ErrInvalidURL},
		{name: "TC03_invalid_number", rawURL: "https://github.com/golang/go/issues/abc", wantErr: ErrInvalidURL, wantNumErr: true},
		{name: "TC03_number_overflow", rawURL: "https://github.com/golang/go/issues/999999999999999999999999999999", wantErr: ErrInvalidURL, wantNumErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseURL(tt.rawURL)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("ParseURL(%q) 期望错误 %v，实际成功: %+v", tt.rawURL, tt.wantErr, got)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ParseURL(%q) 错误链应含 %v，实际: %v", tt.rawURL, tt.wantErr, err)
				}
				if tt.wantNumErr {
					var numErr *strconv.NumError
					if !errors.As(err, &numErr) {
						t.Fatalf("ParseURL(%q) 错误链应保留 *strconv.NumError，实际: %v", tt.rawURL, err)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("ParseURL(%q) 意外错误: %v", tt.rawURL, err)
			}
			if got != tt.want {
				t.Fatalf("ParseURL(%q) = %+v，期望 %+v", tt.rawURL, got, tt.want)
			}
		})
	}
}
