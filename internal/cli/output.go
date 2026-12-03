package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// writeFileAtomic 原子写文件（spec §3.5，TC-15/TC-16 机制层）：先写目标
// 同目录临时文件，再 os.Rename 到位——目标要么保持原样、要么完整替换，
// 任何失败都不残留临时文件、不产生半成品。stdout 场景不经本函数
// （cli.go 直接一次性 Write，plan.md §6.3）。错误一律 %w 包装且含路径（宪法 3.1）。
func writeFileAtomic(path, data string) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".issue2md-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件（目标 %s）: %w", path, err)
	}
	tmpName := tmp.Name()
	defer func() {
		if err == nil {
			return
		}
		if cleanupErr := cleanupTemp(tmp, tmpName); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()

	if _, err := tmp.WriteString(data); err != nil {
		return fmt.Errorf("写入临时文件 %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件 %s: %w", tmpName, err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("原子写入目标 %s: %w", path, err)
	}
	return nil
}

// cleanupTemp 关闭并删除临时文件。已经关闭或删除属于预期状态；其余清理
// 错误均包装后返回，由调用方与原始错误合并，避免静默留下临时文件。
func cleanupTemp(tmp *os.File, name string) error {
	var errs []error
	if err := tmp.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		errs = append(errs, fmt.Errorf("关闭临时文件 %s: %w", name, err))
	}
	if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		errs = append(errs, fmt.Errorf("清理临时文件 %s: %w", name, err))
	}
	return errors.Join(errs...)
}
