// Package runner 是凭据测试的执行引擎：调度 worker、限速、统计、收尾。
//
// 三个设计取舍：
//  1. worker 池而不是「每个组合一个 goroutine」——96k 密码 × 100 用户
//     是千万级任务，任务队列比 goroutine 堆积可控得多；
//  2. 全局速率限制而不是「每个 goroutine 自己 sleep」——限速的目的是
//     不把目标打挂，必须是全局限制，否则 t=10 d=1 实际是每秒 10 次；
//  3. Ctrl-C 可中断——跑一半停不下来的字典爆破在授权测试里很常见。
package runner

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
	"github.com/ctkqiang/huo_jian_qiang/internal/ui"
)

// Job 一次凭据尝试。
type Job struct {
	User     string
	Password string
}

// Stats 运行统计，热路径用原子计数，读取时快照。
type Stats struct {
	Total       int64
	Done        int64
	Hits        int64
	Failures    int64
	Errors      int64
	RateLimited int64
	Cancelled   atomic.Bool

	// startNano 用原子存储，避免进度协程与主线程同时读写 time.Time。
	startNano atomic.Int64
}

// Snapshot 是一次读取一致的统计结果。
type Snapshot struct {
	Total       int64
	Done        int64
	Hits        int64
	Failures    int64
	Errors      int64
	RateLimited int64
	Cancelled   bool
	Elapsed     time.Duration
	Rate        float64
}

// Start 记录起始时间。重复调用只有第一次生效。
func (s *Stats) Start() {
	s.startNano.CompareAndSwap(0, time.Now().UnixNano())
}

// Snapshot 返回当前统计快照。
func (s *Stats) Snapshot() Snapshot {
	var elapsed time.Duration
	if start := s.startNano.Load(); start != 0 {
		elapsed = time.Duration(time.Now().UnixNano() - start)
	}

	done := atomic.LoadInt64(&s.Done)

	rate := 0.0
	if elapsed > 0 {
		rate = float64(done) / elapsed.Seconds()
	}

	return Snapshot{
		Total:       atomic.LoadInt64(&s.Total),
		Done:        done,
		Hits:        atomic.LoadInt64(&s.Hits),
		Failures:    atomic.LoadInt64(&s.Failures),
		Errors:      atomic.LoadInt64(&s.Errors),
		RateLimited: atomic.LoadInt64(&s.RateLimited),
		Cancelled:   s.Cancelled.Load(),
		Elapsed:     elapsed,
		Rate:        rate,
	}
}

// String 生成一行摘要。
func (s Snapshot) String() string {
	line := fmt.Sprintf("尝试 %d/%d · 命中 %d · 失败 %d · 错误 %d · 耗时 %s · %.1f 次/秒",
		s.Done, s.Total, s.Hits, s.Failures, s.Errors,
		s.Elapsed.Round(time.Millisecond), s.Rate)
	if s.RateLimited > 0 {
		line += fmt.Sprintf(" · 限流 %d", s.RateLimited)
	}
	if s.Cancelled {
		line += " · 已中断"
	}
	return line
}

// LoadDictionary 读取字典文件。
//
// 规则：跳过空行与 # 注释，去掉行尾 \r（Windows 字典），单行上限 1 MiB。
func LoadDictionary(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1<<20)

	var lines []string
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读取字典失败: %w", err)
	}
	return lines, nil
}

// InterruptContext 返回一个响应 SIGINT/SIGTERM 的上下文。
//
// 第一次 Ctrl-C 触发取消（worker 尽快收手并打印摘要），第二次
// 直接恢复默认行为强制退出，避免「按了没反应」的卡死感。
func InterruptContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)

	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	go func() {
		defer signal.Stop(signals)
		<-signals
		cancel()
		// 第二次 Ctrl-C：不再等待，直接按「用户中止」退出。
		<-signals
		os.Exit(130)
	}()

	return ctx, cancel
}

// newLimiter 返回全局限速通道：每 interval 放行一次。
// interval <= 0 时返回 nil，调用方需要跳过等待。
func newLimiter(interval time.Duration) <-chan time.Time {
	if interval <= 0 {
		return nil
	}
	ticker := time.NewTicker(interval)
	return ticker.C
}

// waitLimiter 等待下一个放行时机，被取消时返回 false。
func waitLimiter(limiter <-chan time.Time, ctx context.Context) bool {
	if limiter == nil {
		return ctx.Err() == nil
	}
	select {
	case <-limiter:
		return true
	case <-ctx.Done():
		return false
	}
}

// runWorkers 启动 threads 个 worker 消费 jobs，全部退出后返回。
func runWorkers(ctx context.Context, threads int, jobs <-chan Job, handle func(context.Context, Job)) {
	if threads < 1 {
		threads = 1
	}

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				handle(ctx, job)
			}
		}()
	}
	wg.Wait()
}

// startProgress 启动进度行，interval 为 0 表示不打印。
//
// 交互终端上原地刷新（带进度条与预计剩余），一行看完不刷屏；
// 非交互终端（管道 / 日志）退化成普通信息行，间隔与格式保持一致。
func startProgress(ctx context.Context, stats *Stats, interval time.Duration, out *logger.Logger) {
	if interval <= 0 {
		return
	}
	interactive := out.Interactive()
	width := logger.TerminalWidth()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				snap := stats.Snapshot()
				if snap.Done == 0 || snap.Done >= snap.Total {
					continue
				}
				out.Progress("%s", progressLine(snap, interactive, width))
			}
		}
	}()
}

// progressLine 渲染一行进度：进度条只在交互终端出现，
// 文本部分两种终端一致，便于脚本 grep。
func progressLine(snap Snapshot, interactive bool, termWidth int) string {
	percent := 0.0
	if snap.Total > 0 {
		percent = float64(snap.Done) / float64(snap.Total) * 100
	}

	tail := fmt.Sprintf("%d/%d (%.1f%%) · 命中 %d · %.1f 次/秒",
		snap.Done, snap.Total, percent, snap.Hits, snap.Rate)
	eta := etaString(snap)
	if eta != "" {
		tail += " · 剩余 " + eta
	}

	if !interactive {
		return "[进度] " + tail
	}

	// 个别伪终端（CI 里的 script、部分 IDE 终端）报告 0 列，回落到 80。
	if termWidth <= 0 {
		termWidth = 80
	}
	const prefix = "[进度] "

	// 进度条吃完终端剩余宽度，夹在 8..30 列之间。
	// 放不下时先砍「剩余时间」，再砍进度条——计数与速率永远保留。
	barWidth := termWidth - ui.DisplayWidth(prefix) - ui.DisplayWidth(tail) - 4
	if barWidth < 8 && eta != "" {
		tail = fmt.Sprintf("%d/%d (%.1f%%) · 命中 %d · %.1f 次/秒",
			snap.Done, snap.Total, percent, snap.Hits, snap.Rate)
		barWidth = termWidth - ui.DisplayWidth(prefix) - ui.DisplayWidth(tail) - 4
	}
	if barWidth < 8 {
		return prefix + tail
	}
	if barWidth > 30 {
		barWidth = 30
	}

	fraction := 0.0
	if snap.Total > 0 {
		fraction = float64(snap.Done) / float64(snap.Total)
	}
	return prefix + ui.Bar(fraction, barWidth) + " " + tail
}

// etaString 按当前速率估算剩余时间；速率未知或已跑完时返回空串。
func etaString(snap Snapshot) string {
	if snap.Rate <= 0 || snap.Done >= snap.Total {
		return ""
	}
	remaining := float64(snap.Total-snap.Done) / snap.Rate
	if remaining < 1 {
		return "1 秒内"
	}
	return time.Duration(remaining * float64(time.Second)).Round(time.Second).String()
}

// progressInterval 决定进度行间隔：交互终端 10 秒一次，否则关闭。
func progressInterval(cfg *config.Config) time.Duration {
	if !cfg.Progress {
		return 0
	}
	return 10 * time.Second
}

// shortDuration 把请求耗时压成可读形式；亚毫秒不要显示成 0s。
func shortDuration(d time.Duration) string {
	if d < time.Millisecond {
		return "<1ms"
	}
	return d.Round(time.Millisecond).String()
}

// recordHit 把命中的凭据追加写入 --out 指定的文件。
func recordHit(path, line string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = file.WriteString(line + "\n")
	return err
}
