package runner

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
	"github.com/ctkqiang/huo_jian_qiang/internal/mysql"
	"github.com/ctkqiang/huo_jian_qiang/internal/target"
)

// abortAfterMySQLErrors 连续网络层失败多少次后中止。
const abortAfterMySQLErrors = 3

// MySQL 执行 MySQL 凭据测试。
//
// 与 HTTP 路径共用 worker 池、全局限速、进度与统计，差别只在
// 「一次尝试做了什么」——这里是一次数据库握手。
func MySQL(ctx context.Context, cfg *config.Config) (*Stats, error) {
	tgt, err := target.Parse(cfg.Host)
	if err != nil {
		return nil, err
	}
	if tgt.Kind != target.KindMySQL {
		return nil, fmt.Errorf("目标 %s 不是 MySQL 地址（需要 mysql:// 前缀）", cfg.Host)
	}

	users, passwords, err := loadDictionaries(cfg)
	if err != nil {
		return nil, err
	}

	// DSN 里内嵌的凭证当作第一组候选，省得用户为了验证一组已知凭证
	// 再手写一个字典文件。
	users = prependUnique(users, tgt.User)
	passwords = prependUnique(passwords, tgt.Password)

	dbCfg := mysql.Config{
		Host:     tgt.Host,
		Port:     tgt.EffectivePort(),
		Database: tgt.Database,
		Timeout:  5 * time.Second,
	}
	if cfg.Timeout > 0 && time.Duration(cfg.Timeout)*time.Second < dbCfg.Timeout {
		dbCfg.Timeout = time.Duration(cfg.Timeout) * time.Second
	}

	stats := &Stats{}
	stats.Total = int64(len(users)) * int64(len(passwords))
	stats.Start()

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	log := logger.DefaultLogger()
	log.Infof("目标类型: MySQL · %s · 数据库 %s · 并发 %d · 间隔 %d 秒",
		dbCfg.Address(), display(dbCfg.Database), cfg.Threads, cfg.Delay)
	log.Infof("测试矩阵: %d 用户 × %d 密码 = %d 次尝试", len(users), len(passwords), stats.Total)

	limiter := newLimiter(time.Duration(cfg.Delay) * time.Second)
	startProgress(runCtx, stats, progressInterval(cfg), log)

	var (
		reachable         atomic.Bool
		consecutiveErrors atomic.Int64
		hitMu             sync.Mutex
	)
	throttle := newThrottler(map[string]int{"error": 5})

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
			attemptMySQL(workerCtx, dbCfg, job, stats, log, throttle,
				&reachable, &consecutiveErrors, &hitMu, cfg, runCancel)
		})
		close(done)
	}()

	select {
	case <-done:
	case <-runCtx.Done():
		<-done
	}

	breakTripped := ctx.Err() == nil && consecutiveErrors.Load() >= abortAfterMySQLErrors && !reachable.Load()
	snap := stats.Snapshot()

	if breakTripped {
		return stats, fmt.Errorf("MySQL 不可达: 连续 %d 次连接失败，已中止（检查主机、端口与防火墙）", snap.Errors)
	}
	if ctx.Err() != nil {
		stats.Cancelled.Store(true)
		return stats, ctx.Err()
	}

	return stats, nil
}

// attemptMySQL 执行一次数据库握手并落账。
func attemptMySQL(
	ctx context.Context,
	dbCfg mysql.Config,
	job Job,
	stats *Stats,
	log *logger.Logger,
	throttle *throttler,
	reachable *atomic.Bool,
	consecutiveErrors *atomic.Int64,
	hitMu *sync.Mutex,
	cfg *config.Config,
	abort context.CancelFunc,
) {
	if ctx.Err() != nil {
		return
	}

	success, err := mysql.AttemptConnectWithConfig(job.User, job.Password, dbCfg)

	if err != nil {
		atomic.AddInt64(&stats.Errors, 1)
		atomic.AddInt64(&stats.Done, 1)

		if mysql.IsConnectionError(err) {
			if consecutiveErrors.Add(1) >= abortAfterMySQLErrors && !reachable.Load() {
				if throttle.allow("unreachable") {
					log.Errorf("MySQL 不可达，正在中止: %v", err)
				}
				abort()
			} else if throttle.allow("error") {
				log.Warnf("连接失败: %v", err)
			}
			return
		}

		if throttle.allow("error") {
			log.Warnf("连接异常: %v", err)
		}
		return
	}

	// 走到这里说明握手成功，目标一定可达。
	reachable.Store(true)
	consecutiveErrors.Store(0)

	if success {
		atomic.AddInt64(&stats.Hits, 1)
		line := fmt.Sprintf("%s:%s", job.User, job.Password)
		log.Highlightf("[命中] MySQL 凭据有效 · %s", line)
		if cfg.Output != "" {
			hitMu.Lock()
			if err := recordHit(cfg.Output, line); err != nil {
				log.Warnf("写入 %s 失败: %v", cfg.Output, err)
			}
			hitMu.Unlock()
		}
	} else {
		atomic.AddInt64(&stats.Failures, 1)
		if cfg.Verbose {
			log.Infof("失败 · %s:%s", job.User, job.Password)
		}
	}

	atomic.AddInt64(&stats.Done, 1)
}

// prependUnique 把 value 放到列表头部（不存在时），返回新切片。
func prependUnique(list []string, value string) []string {
	if strings.TrimSpace(value) == "" {
		return list
	}
	for _, item := range list {
		if item == value {
			return list
		}
	}
	return append([]string{value}, list...)
}

// display 给空值一个可读占位。
func display(value string) string {
	if strings.TrimSpace(value) == "" {
		return "(默认)"
	}
	return value
}
