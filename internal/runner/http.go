package runner

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/httpclient"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
	"github.com/ctkqiang/huo_jian_qiang/internal/target"
)

// abortAfterErrors 连续失败多少次且从未拿到过任何响应时判定目标不可达。
//
// 目标 80 端口没开时，正确的动作是马上停，而不是把 96k 个密码打完。
const abortAfterErrors = 5

// HTTP 执行 HTTP 凭据测试。
func HTTP(ctx context.Context, cfg *config.Config) (*Stats, error) {
	tgt, err := target.Parse(cfg.Host)
	if err != nil {
		return nil, err
	}
	if tgt.Kind != target.KindHTTP {
		return nil, fmt.Errorf("目标 %s 不是 HTTP 地址", cfg.Host)
	}

	users, passwords, err := loadDictionaries(cfg)
	if err != nil {
		return nil, err
	}

	baseURL := normalizeBaseURL(cfg.Host)

	stats := &Stats{}
	stats.Total = int64(len(users)) * int64(len(passwords))
	stats.Start()

	// runCtx 由两处触发取消：外部 Ctrl-C，以及「目标不可达」熔断。
	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	log := logger.DefaultLogger()
	log.Infof("目标类型: HTTP · 方法 %s · 并发 %d · 间隔 %d 秒 · 超时 %d 秒",
		cfg.Method, cfg.Threads, cfg.Delay, cfg.Timeout)
	log.Infof("测试矩阵: %d 用户 × %d 密码 = %d 次尝试", len(users), len(passwords), stats.Total)

	limiter := newLimiter(time.Duration(cfg.Delay) * time.Second)
	startProgress(runCtx, stats, progressInterval(cfg), log)

	var (
		reachable         atomic.Bool
		consecutiveErrors atomic.Int64
		hitMu             sync.Mutex
	)

	// throttle 限流/错误日志：现场更需要「发生了什么」而不是 96k 行重复噪声。
	throttle := newThrottler(map[string]int{"error": 5, "ratelimit": 3})

	jobs := make(chan Job)
	done := make(chan struct{})

	go func() {
		defer close(jobs)
		for _, user := range users {
			for _, pass := range passwords {
				select {
				case <-runCtx.Done():
					return
				case jobs <- Job{User: user, Password: pass}:
				}
			}
		}
	}()

	go func() {
		runWorkers(runCtx, cfg.Threads, jobs, func(workerCtx context.Context, job Job) {
			if !waitLimiter(limiter, workerCtx) {
				return
			}
			attemptHTTP(workerCtx, cfg, baseURL, job, stats, log, throttle,
				&reachable, &consecutiveErrors, &hitMu, runCancel)
		})
		close(done)
	}()

	select {
	case <-done:
	case <-runCtx.Done():
		<-done
	}

	breakTripped := ctx.Err() == nil && consecutiveErrors.Load() >= abortAfterErrors && !reachable.Load()

	snap := stats.Snapshot()
	stats.Cancelled.Store(ctx.Err() != nil)

	if breakTripped {
		return stats, fmt.Errorf("目标不可达: 连续 %d 次请求失败且未收到任何响应，已中止（检查地址、端口与网络）", snap.Errors)
	}
	if ctx.Err() != nil {
		stats.Cancelled.Store(true)
		return stats, ctx.Err()
	}

	return stats, nil
}

// attemptHTTP 执行一次尝试并落账。
func attemptHTTP(
	ctx context.Context,
	cfg *config.Config,
	baseURL string,
	job Job,
	stats *Stats,
	log *logger.Logger,
	throttle *throttler,
	reachable *atomic.Bool,
	consecutiveErrors *atomic.Int64,
	hitMu *sync.Mutex,
	abort context.CancelFunc,
) {
	body := render(cfg, job)

	var (
		resp *httpclient.Response
		err  error
	)

	request := httpclient.Request{
		Timeout: time.Duration(cfg.Timeout) * time.Second,
	}

	if cfg.Method == "GET" {
		request.URL, err = httpclient.BuildURL(baseURL, body)
		request.Method = "GET"
	} else {
		request.URL = baseURL
		request.Method = "POST"
		request.Body = body
	}
	if err != nil {
		atomic.AddInt64(&stats.Errors, 1)
		atomic.AddInt64(&stats.Done, 1)
		if throttle.allow("error") {
			log.Errorf("构建请求失败: %v", err)
		}
		return
	}

	resp, err = httpclient.DoContext(ctx, request)
	if err != nil {
		// 上下文取消不是错误：worker 正常收尾。
		if ctx.Err() != nil {
			return
		}
		atomic.AddInt64(&stats.Errors, 1)
		atomic.AddInt64(&stats.Done, 1)
		if consecutiveErrors.Add(1) >= abortAfterErrors && !reachable.Load() {
			if throttle.allow("unreachable") {
				log.Errorf("目标不可达，正在中止: %v", err)
			}
			abort()
		} else if throttle.allow("error") {
			log.Warnf("请求失败: %v", err)
		}
		return
	}

	// 拿到任何响应都说明目标是活的。
	reachable.Store(true)
	consecutiveErrors.Store(0)

	hit := isSuccess(cfg, resp)

	switch {
	case hit:
		atomic.AddInt64(&stats.Hits, 1)
		line := fmt.Sprintf("%s:%s", job.User, job.Password)
		log.Highlightf("[命中] %s · 状态码 %d · 长度 %d · 耗时 %s",
			line, resp.Status, resp.Length, shortDuration(resp.Duration))
		if cfg.Output != "" {
			hitMu.Lock()
			if err := recordHit(cfg.Output, line); err != nil {
				log.Warnf("写入 %s 失败: %v", cfg.Output, err)
			}
			hitMu.Unlock()
		}
	case resp.Status == 429:
		atomic.AddInt64(&stats.RateLimited, 1)
		atomic.AddInt64(&stats.Failures, 1)
		if throttle.allow("ratelimit") {
			log.Warnf("收到 429，请求被限流，建议增大 -d 或减小 -t")
		}
	default:
		atomic.AddInt64(&stats.Failures, 1)
	}

	if cfg.Verbose {
		verdict := "失败"
		if hit {
			verdict = "命中"
		}
		log.Infof("%s · 状态码=%d 长度=%d 耗时=%s | %s",
			verdict, resp.Status, resp.Length,
			shortDuration(resp.Duration), body)
	}

	atomic.AddInt64(&stats.Done, 1)
}

// isSuccess 判定一次响应是否为命中。
//
// fail-marker 优先于状态码：登录页常常用 200 + 「用户名或密码错误」
// 提示失败，只看状态码会把每一次尝试都判成命中。
func isSuccess(cfg *config.Config, resp *httpclient.Response) bool {
	if resp == nil {
		return false
	}
	if cfg.FailMarker != "" && strings.Contains(resp.Body, cfg.FailMarker) {
		return false
	}
	for _, code := range cfg.SuccessCodes {
		if code == resp.Status {
			return true
		}
	}
	return false
}

// render 完成 {user} {pass} 替换，并按载荷类型决定是否百分号编码。
func render(cfg *config.Config, job Job) string {
	escape := cfg.Method == "GET" || !httpclient.IsJSON(cfg.RequestBody)
	if escape {
		return httpclient.EscapeValues(cfg.RequestBody, job.User, job.Password)
	}
	return httpclient.ReplaceValues(cfg.RequestBody, job.User, job.Password)
}

// normalizeBaseURL 补全缺失的 scheme，保留原始 path/query。
func normalizeBaseURL(host string) string {
	lower := strings.ToLower(host)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return host
	}
	return "http://" + host
}

// loadDictionaries 读取用户与密码字典，做基础可用性检查。
func loadDictionaries(cfg *config.Config) ([]string, []string, error) {
	users, err := LoadDictionary(cfg.UsersFile)
	if err != nil {
		return nil, nil, fmt.Errorf("读取用户字典 %s 失败: %w", cfg.UsersFile, err)
	}
	if len(users) == 0 {
		return nil, nil, fmt.Errorf("用户字典 %s 为空", cfg.UsersFile)
	}

	passwords, err := LoadDictionary(cfg.PasswordsFile)
	if err != nil {
		return nil, nil, fmt.Errorf("读取密码字典 %s 失败: %w", cfg.PasswordsFile, err)
	}
	if len(passwords) == 0 {
		return nil, nil, fmt.Errorf("密码字典 %s 为空", cfg.PasswordsFile)
	}

	return users, passwords, nil
}

// throttler 按 key 限制日志出现次数，超过后静默计数。
type throttler struct {
	mu     sync.Mutex
	limit  map[string]int
	counts map[string]int
}

func newThrottler(limit map[string]int) *throttler {
	counts := make(map[string]int, len(limit))
	return &throttler{limit: limit, counts: counts}
}

// allow 返回该 key 是否还允许打印一次。
func (t *throttler) allow(key string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	// 没登记的 key 用默认上限 1，避免调用漏写导致刷屏。
	limit, ok := t.limit[key]
	if !ok {
		limit = 1
	}
	if t.counts[key] >= limit {
		return false
	}
	t.counts[key]++
	return true
}
