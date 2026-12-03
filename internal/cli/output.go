package cli

import (
	"fmt"
	"os"
	"path/filepath"
)

// writeFileAtomic 原子写文件（spec §3.5，TC-15/TC-16 机制层）：先写目标
// 同目录临时文件，再 os.Rename 到位——目标要么保持原样、要么完整替换，
// 任何失败都不残留临时文件、不产生半成品。stdout 场景不经本函数
// （cli.go 直接一次性 Write，plan.md §6.3）。错误一律 %w 包装且含路径（宪法 3.1）。
func writeFileAtomic(path, data string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".issue2md-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件（目标 %s）: %w", path, err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.WriteString(data); err != nil {
		_ = tmp.Close() // 清理尽力而为，原始错误优先返回
		_ = os.Remove(tmpName)
		return fmt.Errorf("写入临时文件 %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("关闭临时文件 %s: %w", tmpName, err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName) // TC-15：rename 失败必须清理临时文件，不留半成品
		return fmt.Errorf("原子写入目标 %s: %w", path, err)
	}
	return nil
}
