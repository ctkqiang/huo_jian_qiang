// Package logger 提供带颜色、可被 NO_COLOR 关闭的行式日志。
//
// 设计约束（与 PwnCamera 一致）：
//   - 非 TTY（管道 / 重定向）自动去色，脚本拿到的是纯文本；
//   - NO_COLOR=1 关闭颜色，CLICOLOR_FORCE=1 / FORCE_COLOR=1 强制上色；
//   - 所有写操作持锁，goroutine 并发调用不会把行打散；
//   - ERROR / FATAL 走 stderr，其余走 stdout，符合 POSIX 约定，
//     `huojianqiang ... > run.log` 时错误仍会显示在终端上；
//   - INFO 不带级别标签：默认级别的行最多，每行顶一个 [信息]
//     只会把警告和命中挤出视野，级别靠颜色与其余标签区分。
package logger

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
)

// LogLevel 日志级别。
type LogLevel int

// 级别枚举。DEBUG 最低，HIGHLIGHT 不受 minLevel 过滤。
const (
	DEBUG LogLevel = iota
	INFO
	WARN
	ERROR
	FATAL
	HIGHLIGHT
)

var levelStrings = map[LogLevel]string{
	DEBUG:     "调试",
	INFO:      "信息",
	WARN:      "警告",
	ERROR:     "错误",
	FATAL:     "致命",
	HIGHLIGHT: "重点",
}

// levelTags 需要打印级别标签的级别。INFO 不在其中。
var levelTags = map[LogLevel]string{
	DEBUG:     "[调试]",
	WARN:      "[警告]",
	ERROR:     "[错误]",
	FATAL:     "[致命]",
	HIGHLIGHT: "[重点]",
}

var levelColors = map[LogLevel]string{
	DEBUG:     constants.ColorCyan,
	INFO:      constants.ColorGreen,
	WARN:      constants.ColorYellow,
	ERROR:     constants.ColorRed,
	FATAL:     constants.ColorMagenta,
	HIGHLIGHT: constants.ColorBold + constants.ColorWhite,
}

// clearLineSequence 把光标移回行首并擦掉整行，用于原地刷新进度。
const clearLineSequence = "\r\033[K"

// Logger 日志记录器。
type Logger struct {
	mu          sync.Mutex
	minLevel    LogLevel
	output      io.Writer // 普通行与排版行
	errOutput   io.Writer // ERROR / FATAL
	errFixed    bool      // errOutput 是否由调用方显式指定
	showTime    bool
	callerInfo  bool
	colors      bool
	interactive bool
	timeFormat  string

	// progressActive 表示最后一行是原地刷新的进度行。
	// 后续写普通行之前要先把它擦掉，否则会留下半截残影。
	progressActive bool
}

// Config 构造 Logger 所需参数。
type Config struct {
	MinLevel   LogLevel
	Output     io.Writer // 为空时用 os.Stdout
	ErrOutput  io.Writer // 为空时跟随 Output（显式给了 Output）或 os.Stderr
	ShowTime   bool
	CallerInfo bool
	Colors     bool // 是否尝试上色，仍受 NO_COLOR 与 TTY 约束
	TimeFormat string
}

// New 创建一个新的日志记录器。
func New(cfg Config) *Logger {
	explicitOutput := cfg.Output != nil
	if cfg.Output == nil {
		cfg.Output = os.Stdout
	}
	if cfg.TimeFormat == "" {
		cfg.TimeFormat = "15:04:05"
	}

	errFixed := cfg.ErrOutput != nil
	if !errFixed {
		if explicitOutput {
			cfg.ErrOutput = cfg.Output
		} else {
			cfg.ErrOutput = os.Stderr
		}
	}

	interactive := writerIsTerminal(cfg.Output)
	colors := cfg.Colors && interactive && ColorAllowed()

	return &Logger{
		minLevel:    cfg.MinLevel,
		output:      cfg.Output,
		errOutput:   cfg.ErrOutput,
		errFixed:    errFixed,
		showTime:    cfg.ShowTime,
		callerInfo:  cfg.CallerInfo,
		colors:      colors,
		interactive: interactive,
		timeFormat:  cfg.TimeFormat,
	}
}

// Default 使用合理的默认值创建日志记录器：stdout 出普通行、stderr 出错误、
// 交互终端上色、带时间戳。
func Default() *Logger {
	return New(Config{
		MinLevel:   INFO,
		Output:     os.Stdout,
		ShowTime:   true,
		TimeFormat: "15:04:05",
		Colors:     true,
	})
}

// ColorAllowed 依据 NO_COLOR / FORCE_COLOR 判定是否允许输出 ANSI 序列。
//
// 规则遵循 no-color.org：NO_COLOR 只要被设置（哪怕空值）就关闭；
// CLICOLOR_FORCE / FORCE_COLOR 非空且不为 0 时覆盖 TTY 判定。
func ColorAllowed() bool {
	if os.Getenv(constants.EnvNoColor) != "" {
		return false
	}
	for _, key := range []string{"CLICOLOR_FORCE", "FORCE_COLOR"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" && v != "0" {
			return true
		}
	}
	return true
}

// writerIsTerminal 判断写入目标是否是交互终端。
func writerIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return isTerminal(f)
}

// InteractiveOutput 报告 stdout 是否为交互终端。
func InteractiveOutput() bool {
	return isTerminal(os.Stdout)
}

// Interactive 报告该 logger 的输出是否挂在交互终端上。
// banner、原地进度这类「只对人有意义」的渲染据此开关。
func (l *Logger) Interactive() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.interactive
}

// Colors 报告当前是否会带上颜色，供排版代码决定是否插入 ANSI 序列。
func (l *Logger) Colors() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.colors
}

// Debug 记录调试消息。
func (l *Logger) Debug(format string, v ...any) { l.log(DEBUG, format, v...) }

// Debugf 是 Debug 的格式化别名，与包级函数同名，方便持有 *Logger 时调用。
func (l *Logger) Debugf(format string, v ...any) { l.log(DEBUG, format, v...) }

// Info 记录信息消息。
func (l *Logger) Info(format string, v ...any) { l.log(INFO, format, v...) }

// Infof 是 Info 的格式化别名。
func (l *Logger) Infof(format string, v ...any) { l.log(INFO, format, v...) }

// Highlight 记录高亮醒目的消息（成功凭据等）。
func (l *Logger) Highlight(format string, v ...any) { l.log(HIGHLIGHT, format, v...) }

// Highlightf 是 Highlight 的格式化别名。
func (l *Logger) Highlightf(format string, v ...any) { l.log(HIGHLIGHT, format, v...) }

// Warn 记录警告消息。
func (l *Logger) Warn(format string, v ...any) { l.log(WARN, format, v...) }

// Warnf 是 Warn 的格式化别名。
func (l *Logger) Warnf(format string, v ...any) { l.log(WARN, format, v...) }

// Error 记录错误消息，写入 stderr。
func (l *Logger) Error(format string, v ...any) { l.log(ERROR, format, v...) }

// Errorf 是 Error 的格式化别名。
func (l *Logger) Errorf(format string, v ...any) { l.log(ERROR, format, v...) }

// Fatal 记录致命消息（stderr）并退出，退出码 1。
func (l *Logger) Fatal(format string, v ...any) {
	l.log(FATAL, format, v...)
	os.Exit(1)
}

// Fatalf 是 Fatal 的格式化别名。
func (l *Logger) Fatalf(format string, v ...any) { l.Fatal(format, v...) }

// Raw 输出排版行：不带时间、级别标签与任何前缀，用于 banner、
// 配置块、收尾块。内容按字面输出，路径里的 % 不会被当成格式化动词。
func (l *Logger) Raw(message string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearProgressLocked()
	fmt.Fprint(l.output, message+"\n")
}

// Rawf 是 Raw 的格式化版本，只应传入调用方自己控制的格式串。
func (l *Logger) Rawf(format string, v ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearProgressLocked()
	fmt.Fprintf(l.output, format+"\n", v...)
}

// Progress 原地刷新一行进度。
//
// 交互终端只占最后一行，普通日志进来时会先把它擦掉；非交互终端
// 退化成普通信息行，管道里也能按间隔拿到进度快照。
func (l *Logger) Progress(format string, v ...any) {
	message := fmt.Sprintf(format, v...)

	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.interactive {
		l.emit(INFO, message)
		return
	}
	l.clearProgressLocked()
	fmt.Fprint(l.output, message)
	l.progressActive = true
}

// EndProgress 擦掉原地进度行，让后续输出从行首开始。
// 收尾摘要之前必须调用一次，否则摘要第一行会叠在进度行上。
func (l *Logger) EndProgress() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clearProgressLocked()
}

// clearProgressLocked 需在持锁状态下调用。
func (l *Logger) clearProgressLocked() {
	if !l.progressActive {
		return
	}
	l.progressActive = false
	fmt.Fprint(l.output, clearLineSequence)
}

func (l *Logger) log(level LogLevel, format string, v ...any) {
	// HIGHLIGHT 是「结果行」，不受级别阈值限制。
	if level < l.minLevel && level != HIGHLIGHT {
		return
	}
	message := fmt.Sprintf(format, v...)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(level, message)
}

// emit 写一行日志，调用方需已持锁。
func (l *Logger) emit(level LogLevel, message string) {
	l.clearProgressLocked()

	var b strings.Builder

	if l.showTime {
		b.WriteString(time.Now().Format(l.timeFormat))
		b.WriteString(" ")
	}

	if tag, ok := levelTags[level]; ok {
		if l.colors {
			b.WriteString(levelColors[level])
			b.WriteString(tag)
			b.WriteString(constants.ColorReset)
		} else {
			b.WriteString(tag)
		}
		b.WriteString(" ")
	}

	if l.callerInfo && (level == DEBUG || level == ERROR || level == FATAL) {
		if pc, file, line, ok := runtime.Caller(3); ok {
			fn := runtime.FuncForPC(pc).Name()
			parts := strings.Split(file, "/")
			b.WriteString(fmt.Sprintf("(%s:%d %s) ", parts[len(parts)-1], line, fn))
		}
	}

	if level == HIGHLIGHT && l.colors {
		b.WriteString(constants.ColorBold)
		b.WriteString(message)
		b.WriteString(constants.ColorReset)
	} else {
		b.WriteString(message)
	}

	b.WriteString("\n")

	target := l.output
	if level == ERROR || level == FATAL {
		target = l.errOutput
	}
	fmt.Fprint(target, b.String())
}

// SetLevel 修改最低日志级别。
func (l *Logger) SetLevel(level LogLevel) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.minLevel = level
}

// SetOutput 修改输出写入器。
//
// 未显式指定 ErrOutput 时错误流跟随新输出，方便测试把两股流一起捕获；
// 交互状态与颜色按新目标重新判定，进度行状态一并复位。
func (l *Logger) SetOutput(w io.Writer) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.output = w
	if !l.errFixed {
		l.errOutput = w
	}
	l.interactive = writerIsTerminal(w)
	l.colors = l.colors && l.interactive && ColorAllowed()
	l.progressActive = false
}

// DisableColors 关闭颜色输出。
func (l *Logger) DisableColors() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.colors = false
}

// EnableColors 开启颜色输出（仍受 TTY 判定约束）。
func (l *Logger) EnableColors() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.colors = ColorAllowed() && writerIsTerminal(l.output)
}

// 默认实例。
var defaultLogger = Default()

// 全局辅助函数。
func Debugf(format string, v ...any)     { defaultLogger.Debug(format, v...) }
func Infof(format string, v ...any)      { defaultLogger.Info(format, v...) }
func Warnf(format string, v ...any)      { defaultLogger.Warn(format, v...) }
func Errorf(format string, v ...any)     { defaultLogger.Error(format, v...) }
func Fatalf(format string, v ...any)     { defaultLogger.Fatal(format, v...) }
func Highlightf(format string, v ...any) { defaultLogger.Highlight(format, v...) }

// Raw 输出排版行到默认实例。
func Raw(message string) { defaultLogger.Raw(message) }

// Default 返回全局默认实例，供需要直接持有 *Logger 的包使用。
func DefaultLogger() *Logger { return defaultLogger }

// InitDefault 重新初始化全局日志记录器。
func InitDefault(minLevel LogLevel) {
	defaultLogger = New(Config{
		MinLevel:   minLevel,
		Output:     os.Stdout,
		ShowTime:   true,
		TimeFormat: "15:04:05",
		Colors:     true,
	})
}

// StringToLevel 把命令行/环境变量里的字符串转成 LogLevel，未知值回落 INFO。
func StringToLevel(level string) LogLevel {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "DEBUG":
		return DEBUG
	case "HIGHLIGHT":
		return HIGHLIGHT
	case "WARN", "WARNING":
		return WARN
	case "ERROR":
		return ERROR
	case "FATAL":
		return FATAL
	default:
		return INFO
	}
}
