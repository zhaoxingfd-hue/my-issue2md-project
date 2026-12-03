package converter

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/bigwhite/issue2md/internal/github"
)

// Convert 将获取层的 Document 装配为完整 GFM 文档（spec §5）：
// frontmatter → # 标题 → 归档来源引用行 → ## 📄 主楼 → 分隔线 → ## 💬 时间线 (N 条)。
// 纯函数，无 I/O、无时间感知（D-A2）；Entries 已由获取层按时间正序排好（D-A3），
// 装配层按输入顺序渲染，不再排序（TC-08）。
func Convert(doc github.Document, opt Options) string {
	var b strings.Builder
	b.WriteString(buildFrontmatter(doc.Main))
	b.WriteString("\n# " + doc.Main.Title + "\n")
	b.WriteString("\n> 归档自：[" + archiveSource(doc.Main) + "](" + doc.Main.URL + ") · " +
		userRef(opt, doc.Main.Author) + " · " + doc.Main.CreatedAt.Format("2006-01-02 15:04 MST") + "\n")
	b.WriteString("\n## 📄 主楼 — " + userRef(opt, doc.Main.Author) + " · " +
		doc.Main.CreatedAt.Format("2006-01-02 15:04 MST") + "\n")
	b.WriteString("\n" + doc.Main.Body + "\n")
	if line := reactionsLine(opt, doc.Main.Reactions); line != "" {
		b.WriteString("\n" + line + "\n")
	}
	b.WriteString("\n---\n")
	b.WriteString("\n## 💬 时间线 (" + strconv.Itoa(len(doc.Entries)) + " 条)\n")
	for _, e := range doc.Entries {
		b.WriteString("\n" + renderEntry(e, opt))
	}
	return b.String()
}

// archiveSource 从 Main.URL 提取归档行的 owner/repo#n 显示形态（tasks.md T3.3；
// 编号取 Main.Number——GitHub 中 Issue/PR/Discussion html_url 末段即编号）。
// URL 解析失败或路径不含 owner/repo 时显式退回原始 URL（宪法 3.1：错误显式处理，
// Convert 无错误返回值，不 panic）。
func archiveSource(m github.Main) string {
	u, err := url.Parse(m.URL)
	if err != nil {
		return m.URL
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) < 2 {
		return m.URL
	}
	return segs[0] + "/" + segs[1] + "#" + strconv.Itoa(m.Number)
}
