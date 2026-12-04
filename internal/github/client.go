package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"github.com/bigwhite/issue2md/internal/parser"
)

const defaultBaseURL = "https://api.github.com"

var (
	ErrNotFound    = errors.New("not found")
	ErrRateLimited = errors.New("rate limited")
)

// Client 是 GitHub REST API 客户端。所有依赖均保存在私有字段中，
// 由 NewClient 显式注入（宪法 3.2）。
type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

// NewClient 构造客户端。baseURL 为空时使用 GitHub 生产地址；
// hc 为空时使用单请求 30 秒超时的客户端（spec §3.3）。
func NewClient(token, baseURL string, hc *http.Client) (*Client, error) {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("解析 GitHub API 地址 %q: %w", baseURL, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("GitHub API 地址必须是包含 host 的 HTTP(S) URL")
	}
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: hc,
	}, nil
}

// do 执行一个 GET 请求并将成功响应解码到 out。
// target 用于给错误附加 owner/repo#n 上下文（spec §4.2）。
func (c *Client) do(ctx context.Context, target parser.Target, path string, out any) error {
	body, _, err := c.request(ctx, target, path)
	if err != nil {
		return fmt.Errorf("执行 GitHub API 请求: %w", err)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解码 GitHub API 响应 %s: %w", targetLabel(target), err)
	}
	return nil
}

// getPaged 从 path 开始按 Link: rel="next" 串行追页，将各页数组追加到 out。
// out 必须是非 nil 的切片指针；每页显式设置 per_page=100（spec §3.3）。
func (c *Client) getPaged(ctx context.Context, target parser.Target, path string, out any) error {
	value := reflect.ValueOf(out)
	if value.Kind() != reflect.Pointer || value.IsNil() || value.Elem().Kind() != reflect.Slice {
		return errors.New("分页输出必须是非 nil 的切片指针")
	}
	result := value.Elem()

	for next := path; next != ""; {
		pageURL, err := withPerPage(next)
		if err != nil {
			return fmt.Errorf("构造 GitHub API 分页地址: %w", err)
		}
		body, header, err := c.request(ctx, target, pageURL)
		if err != nil {
			return fmt.Errorf("获取 GitHub API 分页 %s: %w", targetLabel(target), err)
		}

		page := reflect.New(result.Type())
		if err := json.Unmarshal(body, page.Interface()); err != nil {
			return fmt.Errorf("解码 GitHub API 分页 %s: %w", targetLabel(target), err)
		}
		result.Set(reflect.AppendSlice(result, page.Elem()))
		next = parseNextLink(header.Get("Link"))
	}
	return nil
}

// request 执行传输与 HTTP 状态处理，成功时返回响应体和响应头。
// 命名 err 用于显式处理响应体 Close 错误，同时保留已有错误链。
func (c *Client) request(ctx context.Context, target parser.Target, path string) (body []byte, header http.Header, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.requestURL(path), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("创建 GitHub API 请求 %s: %w", targetLabel(target), err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("请求 GitHub API %s: %w", targetLabel(target), err)
	}
	header = resp.Header
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			wrapped := fmt.Errorf("关闭 GitHub API 响应 %s: %w", targetLabel(target), closeErr)
			if err == nil {
				err = wrapped
			} else {
				err = errors.Join(err, wrapped)
			}
		}
	}()

	body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, header, fmt.Errorf("读取 GitHub API 响应 %s: %w", targetLabel(target), err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return body, header, newAPIError(target, resp.StatusCode, body)
	}
	return body, header, nil
}

func (c *Client) requestURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return c.baseURL + "/" + strings.TrimLeft(path, "/")
}

func newAPIError(target parser.Target, status int, body []byte) error {
	var payload struct {
		Message string `json:"message"`
	}
	message := strings.TrimSpace(string(body))
	if err := json.Unmarshal(body, &payload); err == nil && payload.Message != "" {
		message = payload.Message
	}
	if message == "" {
		message = http.StatusText(status)
	}
	detail := fmt.Sprintf("GitHub API %s 返回 HTTP %d: %s", targetLabel(target), status, message)

	switch status {
	case http.StatusNotFound:
		return fmt.Errorf("%s: %w", detail, ErrNotFound)
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("%s: %w", detail, ErrRateLimited)
	default:
		return errors.New(detail)
	}
}

func withPerPage(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("解析分页 URL %q: %w", rawURL, err)
	}
	query := u.Query()
	query.Set("per_page", "100")
	u.RawQuery = query.Encode()
	return u.String(), nil
}

func parseNextLink(header string) string {
	for _, part := range strings.Split(header, ",") {
		segments := strings.Split(part, ";")
		if len(segments) < 2 {
			continue
		}
		link := strings.TrimSpace(segments[0])
		if len(link) < 2 || link[0] != '<' || link[len(link)-1] != '>' {
			continue
		}
		for _, parameter := range segments[1:] {
			parameter = strings.TrimSpace(parameter)
			if parameter == `rel="next"` || parameter == "rel=next" {
				return link[1 : len(link)-1]
			}
		}
	}
	return ""
}

func targetLabel(target parser.Target) string {
	return fmt.Sprintf("%s/%s#%d", target.Owner, target.Repo, target.Number)
}
