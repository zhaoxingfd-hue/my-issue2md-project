// Package main 是 issue2md CLI 的进程入口。仅一行式装配，禁止业务逻辑
// （spec §4.1）；全部流程编排与退出码契约在 internal/cli.Run
// （plan.md §5 + 决策记录 D-T1：client 传 nil，由 Run 经 getenv 构造生产客户端）。
package main

import (
	"os"

	"github.com/bigwhite/issue2md/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil))
}
