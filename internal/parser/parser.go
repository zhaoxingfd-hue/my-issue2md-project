package parser

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Kind 标识目标内容类型；取值与输出 frontmatter 的 type 字段同值（plan.md §4）。
type Kind string

const (
	KindIssue       Kind = "issue"
	KindPullRequest Kind = "pull_request"
	KindDiscussion  Kind = "discussion"
)

// Target 是一次转换的目标（spec §3.2 URL 解析产物）。
type Target struct {
	Owner  string
	Repo   string
	Number int
	Kind   Kind
}

// ErrInvalidURL 表示输入不符合 spec §3.2 的三种合法 URL 形态
// （裸编号、api.github.com、非 GitHub 域名等）。
var ErrInvalidURL = errors.New("invalid github url")

// ParseURL 按 spec §3.2 解析三种合法 URL 形态。路径即类型来源，
// 不做探测式识别；纯函数，无 I/O（plan.md §5）。
//
// 合法形态（host 严格为 github.com，scheme 严格为 https）：
//
//	https://github.com/{owner}/{repo}/issues/{n}       → KindIssue
//	https://github.com/{owner}/{repo}/pull/{n}         → KindPullRequest
//	https://github.com/{owner}/{repo}/discussions/{n}  → KindDiscussion
//
// 其余一切输入返回包装 ErrInvalidURL 的错误（错误一律 %w 包装，宪法 3.1）。
func ParseURL(rawURL string) (Target, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return Target{}, fmt.Errorf("%w: 解析 %q 失败: %w", ErrInvalidURL, rawURL, err)
	}

	if u.Scheme != "https" || u.Host != "github.com" {
		return Target{}, fmt.Errorf("%w: 仅接受 https://github.com 形态，得到 %q", ErrInvalidURL, rawURL)
	}

	// 路径需恰为 /{owner}/{repo}/{类型段}/{编号} 四段；Trim 后容忍末尾斜杠。
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) != 4 || segs[0] == "" || segs[1] == "" {
		return Target{}, fmt.Errorf("%w: 路径需为 /{owner}/{repo}/{issues|pull|discussions}/{n}，得到 %q", ErrInvalidURL, rawURL)
	}

	var kind Kind
	switch segs[2] {
	case "issues":
		kind = KindIssue
	case "pull":
		kind = KindPullRequest
	case "discussions":
		kind = KindDiscussion
	default:
		return Target{}, fmt.Errorf("%w: 未知的类型段 %q，得到 %q", ErrInvalidURL, segs[2], rawURL)
	}

	number, err := strconv.Atoi(segs[3])
	if err != nil {
		return Target{}, fmt.Errorf("%w: 非法编号 %q，得到 %q: %w", ErrInvalidURL, segs[3], rawURL, err)
	}

	return Target{Owner: segs[0], Repo: segs[1], Number: number, Kind: kind}, nil
}
