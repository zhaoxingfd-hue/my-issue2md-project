package config

import (
	"testing"
)

// TestLoad 覆盖 tasks.md T1.4：
//   - 合法输入：位置参数 [url] → OutputFile 空；[url, out.md] → OutputFile 置位
//   - flags：-enable-reactions / -enable-user-links 默认 false，传入置 true
//   - TC-03 用法侧：缺 URL、未知 flag、多余位置参数 → 报错（中文提示断言非空即可）
//   - 宪法 3.2 + 决策记录 D-T1：Load 不读环境变量，Token 由 cli 层经 getenv 注入
//
// 签名按 plan.md §5：Load(args []string) (Config, error)。
// 红测依据 tasks.md §0.1：引用尚未实现的签名，编译失败即合法红灯。
func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		envToken string // 非空时预设 GITHUB_TOKEN，断言 Load 不读它
		want     Config
		wantErr  bool
	}{
		// ── 合法输入 ──
		{
			name: "url_only_output_defaults",
			args: []string{"https://github.com/golang/go/issues/1"},
			want: Config{
				URL:             "https://github.com/golang/go/issues/1",
				OutputFile:      "",
				EnableReactions: false,
				EnableUserLinks: false,
			},
		},
		{
			name: "url_and_output_file",
			args: []string{"https://github.com/golang/go/issues/1", "out.md"},
			want: Config{
				URL:        "https://github.com/golang/go/issues/1",
				OutputFile: "out.md",
			},
		},
		{
			name: "flags_enabled",
			args: []string{"-enable-reactions", "-enable-user-links", "https://github.com/golang/go/pull/2"},
			want: Config{
				URL:             "https://github.com/golang/go/pull/2",
				EnableReactions: true,
				EnableUserLinks: true,
			},
		},
		{
			// Token 必须保持空：即使进程环境存在 GITHUB_TOKEN，
			// Load 也不得读取（Token 注入归 cli 层，宪法 3.2）。
			name:     "no_env_side_effect",
			args:     []string{"https://github.com/golang/go/issues/1"},
			envToken: "secret-token-should-be-ignored",
			want: Config{
				URL: "https://github.com/golang/go/issues/1",
			},
		},

		// ── TC-03（用法侧）：报错即可，不锁定具体文案 ──
		{name: "TC03_missing_url", args: []string{}, wantErr: true},
		{name: "TC03_unknown_flag", args: []string{"-bogus", "https://github.com/golang/go/issues/1"}, wantErr: true},
		{name: "TC03_extra_positional", args: []string{"https://github.com/golang/go/issues/1", "out.md", "extra"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.envToken != "" {
				t.Setenv("GITHUB_TOKEN", tt.envToken)
			}

			got, err := Load(tt.args)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load(%v) 期望用法错误，实际成功: %+v", tt.args, got)
				}
				if err.Error() == "" {
					t.Fatalf("Load(%v) 错误提示不应为空", tt.args)
				}
				return
			}

			if err != nil {
				t.Fatalf("Load(%v) 意外错误: %v", tt.args, err)
			}
			if got != tt.want {
				t.Fatalf("Load(%v) = %+v，期望 %+v", tt.args, got, tt.want)
			}
		})
	}
}
