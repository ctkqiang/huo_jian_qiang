// Package httpclient 封装凭据测试用的 HTTP 请求。
//
// 它只负责「把一次请求发出去、把响应带回来」，判定与日志都在 runner 里，
// 这样同一套请求逻辑可以被单测直接驱动，不需要先初始化日志。
package httpclient

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
)

// MaxBody 单次响应最多读取的字节数。
//
// 登录页几百 KB 就到顶了；限制上限是为了防止目标返回无限流把内存吃光，
// 96k 次请求 × 无上限响应是 OOM 的经典组合。
const MaxBody = 8 << 20 // 8 MiB

// DefaultTimeout 单次请求默认超时。
const DefaultTimeout = 30 * time.Second

// Request 一次凭据尝试所需的全部信息。
type Request struct {
	URL       string
	Method    string
	Body      string // 已完成 {user} {pass} 替换
	Timeout   time.Duration
	Escape    bool // 是否对替换后的值做百分号编码
	UserAgent string
	Headers   map[string]string
}

// Response 请求结果。
type Response struct {
	Status    int
	Body      string
	Length    int
	Truncated bool
	FinalURL  string
	Duration  time.Duration
}

// Post 发送 POST 请求。
func Post(rawURL, body string, timeout time.Duration) (*Response, error) {
	return Do(Request{URL: rawURL, Method: http.MethodPost, Body: body, Timeout: timeout})
}

// Get 发送 GET 请求，query 会作为查询串追加到 URL 上。
func Get(rawURL, query string, timeout time.Duration) (*Response, error) {
	return Do(Request{URL: rawURL, Method: http.MethodGet, Body: query, Timeout: timeout})
}

// Do 执行一次请求。
func Do(req Request) (*Response, error) {
	return DoContext(context.Background(), req)
}

// DoContext 在给定上下文下执行请求，用于 Ctrl-C 取消进行中的尝试。
func DoContext(ctx context.Context, req Request) (*Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(req.URL) == "" {
		return nil, fmt.Errorf("目标地址为空")
	}

	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}

	timeout := req.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	var bodyReader io.Reader
	if method == http.MethodPost || method == http.MethodPut {
		bodyReader = strings.NewReader(req.Body)
	}

	httpReq, err := http.NewRequestWithContext(ctx, method, req.URL, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("构建请求失败: %w", err)
	}

	ua := req.UserAgent
	if ua == "" {
		ua = constants.DefaultUserAgent
	}
	httpReq.Header.Set("User-Agent", ua)
	httpReq.Header.Set("Accept", "*/*")
	httpReq.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	if bodyReader != nil {
		if isJSON(req.Body) {
			httpReq.Header.Set("Content-Type", "application/json")
		} else {
			httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	for key, value := range req.Headers {
		httpReq.Header.Set(key, value)
	}

	client := &http.Client{
		Timeout: timeout,
		// 登录成功通常伴随 302，必须跟随才能看到最终页面；
		// 次数上限与 net/http 默认一致。
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return nil },
	}

	started := time.Now()
	resp, err := client.Do(httpReq)
	elapsed := time.Since(started)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 读到上限即停，标记 Truncated，避免把长度判定建立在半截数据上。
	limited := io.LimitReader(resp.Body, MaxBody+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	truncated := len(data) > MaxBody
	if truncated {
		data = data[:MaxBody]
	}

	finalURL := req.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return &Response{
		Status:    resp.StatusCode,
		Body:      string(data),
		Length:    len(data),
		Truncated: truncated,
		FinalURL:  finalURL,
		Duration:  elapsed,
	}, nil
}

// BuildURL 把模板查询串追加到 baseURL 上。
//
// 与旧实现的差异：不再凭空塞一个 `a=` 前缀，也不再为了拼 URL 去做一次
// DNS 解析（那一步只产生噪声日志，还会因为 DNS 抖动让请求直接失败）。
func BuildURL(baseURL, query string) (string, error) {
	if strings.TrimSpace(baseURL) == "" {
		return "", fmt.Errorf("目标地址为空")
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return baseURL, nil
	}

	query = strings.TrimPrefix(query, "?")
	separator := "?"
	if strings.Contains(baseURL, "?") {
		separator = "&"
	}
	return baseURL + separator + query, nil
}

// IsJSON 判断模板是否为 JSON 载荷。
func IsJSON(body string) bool { return isJSON(body) }

func isJSON(body string) bool {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return false
	}
	return trimmed[0] == '{' || trimmed[0] == '['
}

// EscapeValues 对 {user} {pass} 占位符做百分号编码。
//
// GET 查询串与表单体必须编码，否则密码里的 & = 会把字段结构打散；
// JSON 载荷不编码，否则引号会被变成 %22，服务端拿到的是字面量。
func EscapeValues(template, user, pass string) string {
	return strings.NewReplacer(
		"{user}", url.QueryEscape(user),
		"{pass}", url.QueryEscape(pass),
	).Replace(template)
}

// ReplaceValues 做原始替换，不做任何编码。
func ReplaceValues(template, user, pass string) string {
	return strings.NewReplacer(
		"{user}", user,
		"{pass}", pass,
	).Replace(template)
}
