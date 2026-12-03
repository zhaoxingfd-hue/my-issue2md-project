package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// Config 汇总一次运行所需的全部输入（宪法 3.2：显式注入，无全局变量）。
type Config struct {
	URL             string // 必填：GitHub Issue/PR/Discussion 的 https URL（spec §3.2）
	OutputFile      string // 位置参数 2；为空表示输出到 stdout
	Token           string // 仅由 cli 层经 getenv("GITHUB_TOKEN") 注入（D-T1）；Load 不读环境变量；空 = 匿名
	EnableReactions bool   // -enable-reactions（spec §3.6）
	EnableUserLinks bool   // -enable-user-links（spec §3.6）
}

// Load 解析命令行参数为 Config（plan.md §5）。
//
//   - flag.ContinueOnError：任何解析失败只返回错误，退出码统一由 cli 层裁决
//     （spec §4.2）。flag 包自身的 stderr 输出被丢弃——错误经返回值携出，
//     由 cli 层打印到注入的 stderr（internal/cli 是唯一感知 stderr 的内部包，
//     plan.md §3.1；宪法 3.2）。
//   - 禁止提供 --token flag（spec §3.1，防密钥进入 shell 历史）；Token 由
//     cli 层经 getenv 注入（决策记录 D-T1），Load 不读任何环境变量。
//   - 位置参数恰为 <github-url> [output-file]；URL 的合法性由 parser 校验，
//     本层不做 URL 语义检查。
func Load(args []string) (Config, error) {
	fs := flag.NewFlagSet("issue2md", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // 用法与解析错误由返回值携出，stderr 输出归 cli 层
	enableReactions := fs.Bool("enable-reactions", false, "渲染各条目的 Reactions 统计行")
	enableUserLinks := fs.Bool("enable-user-links", false, "将用户名渲染为 GitHub 链接")

	if err := fs.Parse(args); err != nil {
		return Config{}, fmt.Errorf("解析命令行参数: %w", err)
	}

	rest := fs.Args()
	switch {
	case len(rest) == 0:
		return Config{}, errors.New("缺少必填的 GitHub URL 参数")
	case len(rest) > 2:
		return Config{}, errors.New("位置参数过多（最多 2 个：<github-url> [output-file]）")
	}

	cfg := Config{
		URL:             rest[0],
		EnableReactions: *enableReactions,
		EnableUserLinks: *enableUserLinks,
	}
	if len(rest) == 2 {
		cfg.OutputFile = rest[1]
	}
	return cfg, nil
}
