// Package app 组装一次完整的运行流程。
//
// 抽成独立包的原因与 PwnCamera 相同：仓库要同时支持两条安装路径——
//
//	go install github.com/ctkqiang/huo_jian_qiang@latest           → huo_jian_qiang
//	go install github.com/ctkqiang/huo_jian_qiang/cmd/huojianqiang → huojianqiang
//
// 两份 main 只是薄壳，流程集中在这里，避免两条路径的行为逐渐走偏。
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
	"github.com/ctkqiang/huo_jian_qiang/internal/download"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
	"github.com/ctkqiang/huo_jian_qiang/internal/runner"
	"github.com/ctkqiang/huo_jian_qiang/internal/target"
	"github.com/ctkqiang/huo_jian_qiang/internal/ui"
	"github.com/ctkqiang/huo_jian_qiang/internal/warning"
)

// 退出码。脚本据此区分「命令写错了」与「目标跑挂了」。
const (
	ExitOK    = 0
	ExitError = 1
)

// 排版块宽度：跟随终端列数，夹在 44..64 之间。
// 太窄读不下，太宽扫视累；取不到终端尺寸时用默认值。
const (
	defaultBlockWidth = 56
	minBlockWidth     = 44
	maxBlockWidth     = 64
)

func blockWidth() int {
	w := logger.TerminalWidth()
	switch {
	case w <= 0:
		return defaultBlockWidth
	case w < minBlockWidth:
		return w
	case w > maxBlockWidth:
		return maxBlockWidth
	default:
		return w
	}
}

// printBanner 只在交互终端打印。纯文本框线，窄终端也不会折行错乱。
func printBanner() {
	width := blockWidth()
	log := logger.DefaultLogger()

	log.Raw("┌" + ui.Rule(width-2) + "┐")
	log.Raw(boxRow(width, constants.APPName+" HUOJIANGQIANG", ""))
	log.Raw(boxRow(width, "授权范围内的登录凭据批量测试工具", ""))
	log.Raw(boxRow(width, "版本", constants.DisplayVersion()))
	log.Raw("└" + ui.Rule(width-2) + "┘")
	log.Raw("")
}

// boxRow 渲染框内一行：左侧文案，右侧内容右对齐，整体撑满 width 列。
// 右侧过长（例如 go build 生成的伪版本号）时截断，绝不让框线溢出。
func boxRow(width int, left, right string) string {
	area := width - 4 // 左右各留一个边框 + 一个空格
	if area < 1 {
		area = 1
	}

	body := left
	if right != "" {
		// 左文案与右侧内容之间至少留一列，剩余宽度才是右值可用空间。
		maxRight := area - ui.DisplayWidth(left) - 1
		if maxRight < 4 {
			maxRight = 4
		}
		right = ui.Truncate(right, maxRight)

		gap := area - ui.DisplayWidth(left) - ui.DisplayWidth(right)
		if gap < 1 {
			gap = 1
		}
		body = left + strings.Repeat(" ", gap) + right
	}
	// 极窄终端下宁可截断文案，也不让框线错位。
	body = ui.Truncate(body, area)
	if pad := area - ui.DisplayWidth(body); pad > 0 {
		body += strings.Repeat(" ", pad)
	}
	return "│ " + body + " │"
}

// Run 是进程入口：解析参数 → 准备字典 → 执行 → 摘要。
// 返回值即退出码。
func Run(args []string) int {
	cfg, err := config.Parse(args, os.Stderr)
	if err != nil {
		logger.Errorf("%v", err)
		fmt.Fprintf(os.Stderr, "用法: %s help\n", config.ProgramName())
		return config.ExitCodeUsage
	}

	if cfg.ShowHelp {
		fmt.Print(config.Usage(config.ProgramName()))
		return ExitOK
	}
	if cfg.ShowVersion {
		printVersion(cfg)
		return ExitOK
	}

	// 合规护栏放在一切动作之前：宁可多拦一次，也不要等到发包之后。
	if err := warning.Guard(cfg.Host); err != nil {
		logger.Errorf("%v", err)
		return config.ExitCodeUsage
	}

	if logger.InteractiveOutput() {
		printBanner()
	}

	printConfig(cfg)

	if err := prepareDictionaries(cfg); err != nil {
		logger.Errorf("%v", err)
		return ExitError
	}

	ctx, cancel := runner.InterruptContext(context.Background())
	defer cancel()

	stats, err := run(ctx, cfg)
	printSummary(stats, err)

	switch {
	case err == nil:
		return ExitOK
	case ctx.Err() != nil || (stats != nil && stats.Cancelled.Load()):
		logger.Warnf("已按用户要求中止")
		return 130
	default:
		logger.Errorf("%v", err)
		return ExitError
	}
}

// run 按目标类型分发到对应引擎。
func run(ctx context.Context, cfg *config.Config) (*runner.Stats, error) {
	tgt, err := target.Parse(cfg.Host)
	if err != nil {
		return nil, err
	}

	switch tgt.Kind {
	case target.KindHTTP:
		return runner.HTTP(ctx, cfg)
	case target.KindMySQL:
		return runner.MySQL(ctx, cfg)
	default:
		return nil, fmt.Errorf("无法识别的目标: %s（支持 http:// https:// mysql://）", cfg.Host)
	}
}

// prepareDictionaries 保证字典就位：缺什么补什么，已有的绝不覆盖。
func prepareDictionaries(cfg *config.Config) error {
	dl := download.New(cfg.DataDir)

	usersPath := filepath.Join(cfg.DataDir, "data", constants.UsersSeedFile)
	if samePath(cfg.UsersFile, usersPath) {
		if _, err := dl.EnsureUsersFile(usersPath); err != nil {
			return fmt.Errorf("准备用户字典失败: %w", err)
		}
	}

	passwordsPath := filepath.Join(cfg.DataDir, "data", constants.PasswordSeedFile)
	if samePath(cfg.PasswordsFile, passwordsPath) {
		if cfg.NoDownload {
			if info, err := os.Stat(passwordsPath); err != nil || info.Size() == 0 {
				return fmt.Errorf("密码字典不存在: %s（--no-download 已禁止联网下载）", passwordsPath)
			}
			return nil
		}
		if _, err := dl.EnsureWordlist(constants.PasswordList, passwordsPath, cfg.RefreshWordlist); err != nil {
			return fmt.Errorf("准备密码字典失败: %w（可用 -p 指定本地字典，或 --no-download 关闭联网下载）", err)
		}
	}

	return nil
}

// printConfig 把生效参数摆到台面上——爆破类工具最怕的就是
// 「以为在打 A，其实在打 B」。用 Raw 输出：面板不带时间戳与级别前缀，
// 值列才能对齐，回滚时也一眼能扫完。
func printConfig(cfg *config.Config) {
	log := logger.DefaultLogger()
	width := blockWidth()

	rows := [][2]string{
		{"目标地址", cfg.Host},
		{"用户字典", cfg.UsersFile},
		{"密码字典", cfg.PasswordsFile},
		{"请求模板", cfg.RequestBody},
		{"请求方法", cfg.Method},
		{"并发/间隔", fmt.Sprintf("%d 线程 · %d 秒", cfg.Threads, cfg.Delay)},
		{"超时", fmt.Sprintf("%d 秒", cfg.Timeout)},
	}
	if codes := successCodes(cfg); codes != "" {
		rows = append(rows, [2]string{"命中状态码", codes})
	}
	if cfg.FailMarker != "" {
		rows = append(rows, [2]string{"失败标记", cfg.FailMarker})
	}
	if cfg.Output != "" {
		rows = append(rows, [2]string{"结果输出", cfg.Output})
	} else {
		rows = append(rows, [2]string{"结果输出", "仅日志"})
	}

	log.Raw(sectionTitle("运行参数", width))
	for _, row := range rows {
		log.Raw("  " + ui.Label(row[0]) + row[1])
	}
	log.Raw(ui.Rule(width))
	log.Raw("")
}

// sectionTitle 生成「标题 ─────」小节头。
func sectionTitle(title string, width int) string {
	pad := width - ui.DisplayWidth(title)
	if pad < 1 {
		pad = 1
	}
	return title + " " + ui.Rule(pad-1)
}

// successCodes 拼接命中的状态码列表，空切片返回空串。
func successCodes(cfg *config.Config) string {
	if len(cfg.SuccessCodes) == 0 {
		return ""
	}
	codes := make([]string, 0, len(cfg.SuccessCodes))
	for _, code := range cfg.SuccessCodes {
		codes = append(codes, fmt.Sprintf("%d", code))
	}
	return strings.Join(codes, ",")
}

// printSummary 收尾摘要：左侧键名对齐，命中永远另起高亮行，方便回滚翻找。
func printSummary(stats *runner.Stats, err error) {
	if stats == nil {
		return
	}
	snap := stats.Snapshot()
	log := logger.DefaultLogger()
	width := blockWidth()

	percent := 0.0
	if snap.Total > 0 {
		percent = float64(snap.Done) / float64(snap.Total) * 100
	}

	rows := [][2]string{
		{"尝试", fmt.Sprintf("%d/%d (%.1f%%)", snap.Done, snap.Total, percent)},
		{"命中", fmt.Sprintf("%d", snap.Hits)},
		{"失败", fmt.Sprintf("%d", snap.Failures)},
		{"错误", fmt.Sprintf("%d", snap.Errors)},
	}
	if snap.RateLimited > 0 {
		rows = append(rows, [2]string{"限流", fmt.Sprintf("%d", snap.RateLimited)})
	}
	rows = append(rows,
		[2]string{"耗时", formatDuration(snap.Elapsed)},
		[2]string{"速率", fmt.Sprintf("%.1f 次/秒", snap.Rate)},
	)
	if snap.Cancelled {
		rows = append(rows, [2]string{"状态", "已中断"})
	}

	log.Raw("")
	log.Raw(sectionTitle("收尾统计", width))
	for _, row := range rows {
		log.Raw("  " + ui.Label(row[0]) + row[1])
	}
	log.Raw(ui.Rule(width))

	// 出错时由 Run 统一打印错误，这里只负责「跑完了」的结论，避免重复。
	if err != nil {
		return
	}
	if snap.Hits > 0 {
		log.Highlightf("共找到 %d 组可用凭据", snap.Hits)
	} else {
		log.Infof("未发现可用凭据")
	}
}

// formatDuration 把耗时压成好读的形式：毫秒、秒（保留一位小数）、分秒。
func formatDuration(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", d.Milliseconds())
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	default:
		return d.Round(time.Second).String()
	}
}

// printVersion 输出机器可读的版本信息。
func printVersion(cfg *config.Config) {
	fmt.Printf("%s %s\n", constants.APPName, constants.DisplayVersion())
	fmt.Printf("模块: %s\n", constants.Repository)
	fmt.Printf("平台: %s/%s · %s\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	if cfg != nil {
		fmt.Printf("数据目录: %s\n", cfg.DataDir)
	}
}

// samePath 比较两个路径是否指向同一文件（容错相对/绝对写法差异）。
func samePath(a, b string) bool {
	if a == b {
		return true
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}
