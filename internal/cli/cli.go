package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/bigwhite/issue2md/internal/config"
	"github.com/bigwhite/issue2md/internal/converter"
	"github.com/bigwhite/issue2md/internal/github"
	"github.com/bigwhite/issue2md/internal/parser"
)

// errorExitCode 输出用户面向的错误并返回既定退出码；诊断输出本身失败时，
// 按输出错误返回 3，不静默丢弃 stderr 的写入错误（宪法 3.1）。
func errorExitCode(stderr io.Writer, code int, format string, args ...any) int {
	if _, err := fmt.Fprintf(stderr, format, args...); err != nil {
		return 3
	}
	return code
}

// Run 编排完整 CLI 流程并返回进程退出码（spec §4.2：0 成功 / 1 用法 / 2 API / 3 写文件）。
// stdout、stderr、getenv、client 全部显式注入（宪法 3.2；决策记录 D-T1）：
//   - client == nil：经 getenv("GITHUB_TOKEN") 构造生产客户端（main.go 传 nil）；
//   - client != nil：直接使用（测试经 httptest 注入真实 HTTP 依赖，宪法 2.3）。
//
// 用户面向的错误信息为中文；诊断日志经 slog 走 stderr（spec §4.2），
// 默认 Info 级别下 Debug 诊断静默，成功运行 stderr 为空。
func Run(args []string, stdout, stderr io.Writer, getenv func(string) string, client *github.Client) int {
	logger := slog.New(slog.NewTextHandler(stderr, nil))

	cfg, err := config.Load(args)
	if err != nil {
		return errorExitCode(stderr, 1, "用法错误: %v\n", err)
	}

	target, err := parser.ParseURL(cfg.URL)
	if err != nil {
		return errorExitCode(stderr, 1, "用法错误: %v\n", err)
	}
	label := fmt.Sprintf("%s/%s#%d", target.Owner, target.Repo, target.Number)
	logger.Debug("目标解析完成", "target", label)

	if client == nil {
		client, err = github.NewClient(getenv("GITHUB_TOKEN"), "", nil)
		if err != nil {
			return errorExitCode(stderr, 2, "构造 GitHub 客户端失败: %v\n", err)
		}
	}

	// 前置校验 output_file（fail-fast，先于任何 API 请求，plan.md §6.3）。
	// 目录目标必然写失败，在此拦截；其余"不可写"形态留待写文件阶段，仍归退出码 3。
	if cfg.OutputFile != "" {
		if info, statErr := os.Stat(cfg.OutputFile); statErr == nil && info.IsDir() {
			return errorExitCode(stderr, 3, "输出目标 %s 是已存在的目录\n", cfg.OutputFile)
		}
	}

	doc, err := client.Fetch(context.Background(), target)
	if err != nil {
		hint := "GitHub API 请求失败"
		switch {
		case errors.Is(err, github.ErrNotFound):
			hint = "目标不存在，请检查 URL"
		case errors.Is(err, github.ErrRateLimited):
			hint = "GitHub API 限流"
		}
		return errorExitCode(stderr, 2, "获取失败（%s）: %v\n", hint, err)
	}
	logger.Debug("获取完成", "target", label, "entries", len(doc.Entries))

	out := converter.Convert(doc, converter.Options{
		EnableReactions: cfg.EnableReactions,
		EnableUserLinks: cfg.EnableUserLinks,
	})

	if cfg.OutputFile == "" {
		// stdout 场景最后一次性 Write，失败不产生半成品概念（plan.md §6.3）。
		if _, err := io.WriteString(stdout, out); err != nil {
			return errorExitCode(stderr, 3, "写入 stdout 失败: %v\n", err)
		}
		return 0
	}

	if err := writeFileAtomic(cfg.OutputFile, out); err != nil {
		return errorExitCode(stderr, 3, "写入输出文件失败: %v\n", err)
	}
	logger.Debug("输出完成", "file", cfg.OutputFile)
	return 0
}
