package converter

import (
	"strconv"
	"strings"
	"time"

	"github.com/bigwhite/issue2md/internal/github"
)

// buildFrontmatter 渲染 YAML frontmatter（spec §3.5）。手工构造，不引 yaml 库
// （宪法 1.2，plan.md §6.2）；字符串字段一律 strconv.Quote，保证标题中的
// 引号/换行不破坏 YAML 可解析性（TC-17）。labels 仅非 nil 时输出（Discussion 无标签）。
func buildFrontmatter(m github.Main) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + strconv.Quote(m.Title) + "\n")
	b.WriteString("type: " + string(m.Kind) + "\n")
	b.WriteString("number: " + strconv.Itoa(m.Number) + "\n")
	b.WriteString("author: " + strconv.Quote(m.Author) + "\n")
	b.WriteString("created_at: " + m.CreatedAt.Format(time.RFC3339) + "\n")
	b.WriteString("state: " + m.State + "\n")
	b.WriteString("url: " + strconv.Quote(m.URL) + "\n")
	if m.Labels != nil {
		b.WriteString("labels: [")
		for i, label := range m.Labels {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(strconv.Quote(label))
		}
		b.WriteString("]\n")
	}
	b.WriteString("---\n")
	return b.String()
}
