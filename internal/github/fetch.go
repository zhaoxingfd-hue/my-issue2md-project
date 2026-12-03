package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/bigwhite/issue2md/internal/parser"
)

type apiUser struct {
	Login string `json:"login"`
}

type apiLabel struct {
	Name string `json:"name"`
}

type apiMetadata struct {
	Number        int                        `json:"number"`
	Title         string                     `json:"title"`
	Body          string                     `json:"body"`
	User          apiUser                    `json:"user"`
	CreatedAt     time.Time                  `json:"created_at"`
	State         string                     `json:"state"`
	Labels        []apiLabel                 `json:"labels"`
	HTMLURL       string                     `json:"html_url"`
	Reactions     apiReactions               `json:"reactions"`
	Merged        bool                       `json:"merged"`
	PullRequest   map[string]json.RawMessage `json:"pull_request"`
	AnswerHTMLURL string                     `json:"answer_html_url"`
}

type apiComment struct {
	ID        int64        `json:"id"`
	ParentID  *int64       `json:"parent_id"`
	Body      string       `json:"body"`
	User      apiUser      `json:"user"`
	CreatedAt time.Time    `json:"created_at"`
	DiffHunk  string       `json:"diff_hunk"`
	Reactions apiReactions `json:"reactions"`
}

type apiReview struct {
	Body        string    `json:"body"`
	User        apiUser   `json:"user"`
	SubmittedAt time.Time `json:"submitted_at"`
	State       string    `json:"state"`
}

type apiReactions struct {
	PlusOne  int `json:"+1"`
	MinusOne int `json:"-1"`
	Laugh    int `json:"laugh"`
	Hooray   int `json:"hooray"`
	Confused int `json:"confused"`
	Heart    int `json:"heart"`
	Rocket   int `json:"rocket"`
	Eyes     int `json:"eyes"`
}

// Fetch 按目标类型串行拉取元数据与全部时间线条目（spec §3.3）。
func (c *Client) Fetch(ctx context.Context, target parser.Target) (Document, error) {
	var (
		doc Document
		err error
	)
	switch target.Kind {
	case parser.KindIssue:
		doc, err = c.fetchIssue(ctx, target)
	case parser.KindPullRequest:
		doc, err = c.fetchPull(ctx, target)
	case parser.KindDiscussion:
		doc, err = c.fetchDiscussion(ctx, target)
	default:
		return Document{}, fmt.Errorf("未知 GitHub 目标类型 %q", target.Kind)
	}
	if err != nil {
		return Document{}, fmt.Errorf("获取 GitHub 内容 %s: %w", targetLabel(target), err)
	}
	return doc, nil
}

func (c *Client) fetchIssue(ctx context.Context, target parser.Target) (Document, error) {
	var metadata apiMetadata
	if err := c.do(ctx, target, repoPath(target)+fmt.Sprintf("/issues/%d", target.Number), &metadata); err != nil {
		return Document{}, fmt.Errorf("获取 Issue 元数据: %w", err)
	}

	// TC-02：Issue URL 实际指向 PR 时复用已取得的 Issue 元数据，
	// 仅追加 PR 的行内评论与 Review，不重复请求 pulls 元数据（plan.md §6.1）。
	if len(metadata.PullRequest) > 0 {
		return c.fetchPullDocument(ctx, target, metadata)
	}

	var comments []apiComment
	if err := c.getPaged(ctx, target, repoPath(target)+fmt.Sprintf("/issues/%d/comments", target.Number), &comments); err != nil {
		return Document{}, fmt.Errorf("获取 Issue 评论: %w", err)
	}
	return Document{
		Main:    metadata.toMain(parser.KindIssue),
		Entries: assembleEntries(commentsToEntries(comments, EntryComment), nil, nil),
	}, nil
}

func (c *Client) fetchPull(ctx context.Context, target parser.Target) (Document, error) {
	var metadata apiMetadata
	if err := c.do(ctx, target, repoPath(target)+fmt.Sprintf("/pulls/%d", target.Number), &metadata); err != nil {
		return Document{}, fmt.Errorf("获取 PR 元数据: %w", err)
	}
	return c.fetchPullDocument(ctx, target, metadata)
}

func (c *Client) fetchPullDocument(ctx context.Context, target parser.Target, metadata apiMetadata) (Document, error) {
	var comments []apiComment
	if err := c.getPaged(ctx, target, repoPath(target)+fmt.Sprintf("/issues/%d/comments", target.Number), &comments); err != nil {
		return Document{}, fmt.Errorf("获取 PR 时间线评论: %w", err)
	}
	var inline []apiComment
	if err := c.getPaged(ctx, target, repoPath(target)+fmt.Sprintf("/pulls/%d/comments", target.Number), &inline); err != nil {
		return Document{}, fmt.Errorf("获取 PR 行内评论: %w", err)
	}
	var reviews []apiReview
	if err := c.getPaged(ctx, target, repoPath(target)+fmt.Sprintf("/pulls/%d/reviews", target.Number), &reviews); err != nil {
		return Document{}, fmt.Errorf("获取 PR Review: %w", err)
	}

	return Document{
		Main: metadata.toMain(parser.KindPullRequest),
		Entries: assembleEntries(
			commentsToEntries(comments, EntryComment),
			commentsToEntries(inline, EntryInline),
			reviewsToEntries(reviews),
		),
	}, nil
}

func (c *Client) fetchDiscussion(ctx context.Context, target parser.Target) (Document, error) {
	var metadata apiMetadata
	if err := c.do(ctx, target, repoPath(target)+fmt.Sprintf("/discussions/%d", target.Number), &metadata); err != nil {
		return Document{}, fmt.Errorf("获取 Discussion 元数据: %w", err)
	}
	var comments []apiComment
	if err := c.getPaged(ctx, target, repoPath(target)+fmt.Sprintf("/discussions/%d/comments", target.Number), &comments); err != nil {
		return Document{}, fmt.Errorf("获取 Discussion 评论: %w", err)
	}
	answerID, err := answerCommentID(metadata.AnswerHTMLURL)
	if err != nil {
		return Document{}, fmt.Errorf("解析 Discussion 答案: %w", err)
	}

	// S1：评论与回复由同一列表平铺返回；先建完整父作者索引，再组装条目。
	authors := make(map[int64]string, len(comments))
	for _, comment := range comments {
		authors[comment.ID] = comment.User.Login
	}
	entries := make([]Entry, 0, len(comments))
	for _, comment := range comments {
		kind := EntryComment
		replyTo := ""
		if comment.ParentID != nil {
			kind = EntryReply
			replyTo = authors[*comment.ParentID]
		}
		entry := comment.toEntry(kind)
		entry.ReplyTo = replyTo
		entry.IsAnswer = answerID != 0 && comment.ID == answerID
		entries = append(entries, entry)
	}

	return Document{
		Main:    metadata.toMain(parser.KindDiscussion),
		Entries: assembleEntries(entries, nil, nil),
	}, nil
}

func (m apiMetadata) toMain(kind parser.Kind) Main {
	var labels []string
	if m.Labels != nil {
		labels = make([]string, 0, len(m.Labels))
		for _, label := range m.Labels {
			labels = append(labels, label.Name)
		}
	}
	state := m.State
	if kind == parser.KindPullRequest && m.Merged {
		state = "merged"
	}
	return Main{
		Kind:      kind,
		Number:    m.Number,
		Title:     m.Title,
		Body:      m.Body,
		Author:    m.User.Login,
		CreatedAt: m.CreatedAt,
		State:     state,
		Labels:    labels,
		URL:       m.HTMLURL,
		Reactions: m.Reactions.toReactions(),
	}
}

func (c apiComment) toEntry(kind EntryKind) Entry {
	return Entry{
		Kind:      kind,
		Author:    c.User.Login,
		At:        c.CreatedAt,
		Body:      c.Body,
		DiffHunk:  c.DiffHunk,
		Reactions: c.Reactions.toReactions(),
	}
}

func commentsToEntries(comments []apiComment, kind EntryKind) []Entry {
	entries := make([]Entry, 0, len(comments))
	for _, comment := range comments {
		entries = append(entries, comment.toEntry(kind))
	}
	return entries
}

func reviewsToEntries(reviews []apiReview) []Entry {
	entries := make([]Entry, 0, len(reviews))
	for _, review := range reviews {
		entries = append(entries, Entry{
			Kind:        EntryReview,
			Author:      review.User.Login,
			At:          review.SubmittedAt,
			Body:        review.Body,
			ReviewState: review.State,
		})
	}
	return entries
}

func (r apiReactions) toReactions() []Reaction {
	all := [...]Reaction{
		{Slug: "+1", Count: r.PlusOne},
		{Slug: "-1", Count: r.MinusOne},
		{Slug: "laugh", Count: r.Laugh},
		{Slug: "hooray", Count: r.Hooray},
		{Slug: "confused", Count: r.Confused},
		{Slug: "heart", Count: r.Heart},
		{Slug: "rocket", Count: r.Rocket},
		{Slug: "eyes", Count: r.Eyes},
	}
	var reactions []Reaction
	for _, reaction := range all {
		if reaction.Count != 0 {
			reactions = append(reactions, reaction)
		}
	}
	return reactions
}

func answerCommentID(rawURL string) (int64, error) {
	if rawURL == "" {
		return 0, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, fmt.Errorf("解析 answer_html_url %q: %w", rawURL, err)
	}
	const prefix = "discussioncomment-"
	if !strings.HasPrefix(u.Fragment, prefix) {
		return 0, fmt.Errorf("answer_html_url %q 缺少 %s<id> 锚点", rawURL, prefix)
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(u.Fragment, prefix), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("解析答案评论 ID %q: %w", u.Fragment, err)
	}
	return id, nil
}

func repoPath(target parser.Target) string {
	return fmt.Sprintf("/repos/%s/%s", url.PathEscape(target.Owner), url.PathEscape(target.Repo))
}
