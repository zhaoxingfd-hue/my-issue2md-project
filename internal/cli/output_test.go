package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestWriteFileAtomic 覆盖 tasks.md T4.1 / spec §3.5 的原子输出契约
// （TC-15/TC-16 机制层）。任何失败：目标不创建、已有目标不被破坏、
// 同目录临时文件不残留——"output_file 不产生半成品"。
func TestCleanupTemp(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(t *testing.T) (*os.File, string)
		wantErr bool
	}{
		{
			name: "already_closed_and_removed",
			setup: func(t *testing.T) (*os.File, string) {
				tmp, err := os.CreateTemp(t.TempDir(), "cleanup-*.tmp")
				if err != nil {
					t.Fatalf("创建临时文件: %v", err)
				}
				name := tmp.Name()
				if err := tmp.Close(); err != nil {
					t.Fatalf("关闭临时文件: %v", err)
				}
				if err := os.Remove(name); err != nil {
					t.Fatalf("删除临时文件: %v", err)
				}
				return tmp, name
			},
		},
		{
			name: "remove_failure_is_returned",
			setup: func(t *testing.T) (*os.File, string) {
				tmp, err := os.CreateTemp(t.TempDir(), "cleanup-*.tmp")
				if err != nil {
					t.Fatalf("创建临时文件: %v", err)
				}
				name := tmp.Name()
				if err := tmp.Close(); err != nil {
					t.Fatalf("关闭临时文件: %v", err)
				}
				if err := os.Remove(name); err != nil {
					t.Fatalf("删除临时文件: %v", err)
				}
				if err := os.Mkdir(name, 0o755); err != nil {
					t.Fatalf("创建占位目录: %v", err)
				}
				if err := os.WriteFile(filepath.Join(name, "blocker"), []byte("x"), 0o600); err != nil {
					t.Fatalf("写入占位文件: %v", err)
				}
				return tmp, name
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmp, name := tt.setup(t)
			err := cleanupTemp(tmp, name)
			if tt.wantErr && err == nil {
				t.Fatal("cleanupTemp() 应返回清理错误，实际 nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("cleanupTemp() 意外错误: %v", err)
			}
			if tt.wantErr && !strings.Contains(err.Error(), name) {
				t.Errorf("清理错误应包含路径 %q，实际: %v", name, err)
			}
		})
	}
}

func TestWriteFileAtomic(t *testing.T) {
	tests := []struct {
		name string
		// setup 准备环境并返回目标路径
		setup           func(t *testing.T) string
		data            string
		wantErr         bool
		errContainsPath bool                            // 错误信息须含目标路径（TC-16 依据）
		check           func(t *testing.T, path string) // 通用断言之外的补充检查
	}{
		{
			name: "normal_write_creates_target_with_full_content",
			setup: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "out.md")
			},
			data:    "# 归档\n\n正文内容\n",
			wantErr: false,
		},
		{
			name: "TC16_existing_directory_target_errors_with_path",
			setup: func(t *testing.T) string {
				base := t.TempDir()
				target := filepath.Join(base, "occupied")
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatalf("准备目标目录: %v", err)
				}
				return target
			},
			data:            "内容",
			wantErr:         true,
			errContainsPath: true,
			// TC-15 机制：目标被目录占用时 rename 必然失败，实现必须清理
			// 已创建的临时文件——父目录除目标目录外不得有任何残留。
			check: func(t *testing.T, path string) {
				entries, err := os.ReadDir(filepath.Dir(path))
				if err != nil {
					t.Fatalf("读取父目录: %v", err)
				}
				if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
					t.Errorf("失败后父目录残留临时文件: %v", entries)
				}
			},
		},
		{
			name: "TC15_illegal_target_path_leaves_no_residue",
			setup: func(t *testing.T) string {
				// 父目录不存在 = 跨平台的"非法目标路径"：创建临时文件必然失败。
				return filepath.Join(t.TempDir(), "missing-subdir", "out.md")
			},
			data:    "内容",
			wantErr: true,
			check: func(t *testing.T, path string) {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("目标路径不应被创建，Stat err = %v", err)
				}
				// 全树扫描兜底：临时文件与目标同目录，目录未建立即无残留；
				// 任何落到测试根下的文件都是实现缺陷。
				base := filepath.Dir(filepath.Dir(path))
				var found []string
				if err := filepath.Walk(base, func(p string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					if !info.IsDir() {
						found = append(found, p)
					}
					return nil
				}); err != nil {
					t.Fatalf("扫描残留文件: %v", err)
				}
				if len(found) != 0 {
					t.Errorf("测试根目录下残留文件: %v", found)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := tt.setup(t)
			err := writeFileAtomic(path, tt.data)

			if tt.wantErr && err == nil {
				t.Fatal("writeFileAtomic() 应返回错误，实际 nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("writeFileAtomic() 意外错误: %v", err)
			}
			if tt.errContainsPath {
				if !strings.Contains(err.Error(), path) {
					t.Errorf("错误信息应含目标路径 %q，实际: %v", path, err)
				}
			}

			if !tt.wantErr {
				got, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("读取目标文件: %v", err)
				}
				if string(got) != tt.data {
					t.Errorf("目标内容 = %q，期望 %q", got, tt.data)
				}
			}
			if tt.check != nil {
				tt.check(t, path)
			}
		})
	}
}
