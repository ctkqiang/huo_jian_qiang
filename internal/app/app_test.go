package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
	"github.com/ctkqiang/huo_jian_qiang/internal/runner"
	"github.com/ctkqiang/huo_jian_qiang/internal/ui"
)

func TestSamePath(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "a.txt")

	if !samePath(abs, abs) {
		t.Error("相同路径应判定为一致")
	}
	if samePath(abs, filepath.Join(dir, "b.txt")) {
		t.Error("不同路径不应判定为一致")
	}

	rel, err := filepath.Rel(".", abs)
	if err != nil {
		t.Skipf("无法计算相对路径: %v", err)
	}
	if !samePath(rel, abs) {
		t.Errorf("相对/绝对写法应视为同一文件: %q vs %q", rel, abs)
	}
}

func TestRunWithoutArgsIsUsageError(t *testing.T) {
	if code := Run(nil); code != 2 {
		t.Errorf("退出码 = %d, 期望 2（缺 --Host）", code)
	}
}

func TestRunHelpAndVersionExitZero(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"help"}, {"--version"}, {"version"}} {
		if code := Run(args); code != 0 {
			t.Errorf("Run(%v) 退出码 = %d, 期望 0", args, code)
		}
	}
}

func TestRunRejectsUnknownPositional(t *testing.T) {
	if code := Run([]string{"-Host", "http://x", "bogus"}); code != 2 {
		t.Errorf("退出码 = %d, 期望 2", code)
	}
}

func TestRunBlocksGovCN(t *testing.T) {
	// 护栏必须在任何字典准备、任何网络请求之前生效。
	if code := Run([]string{"-Host", "https://portal.example.gov.cn/login"}); code != 2 {
		t.Errorf("退出码 = %d, 期望 2（gov.cn 拦截）", code)
	}
}

func TestExitCodesAreStable(t *testing.T) {
	// 脚本依赖这三个常量，改了就是破坏性变更。
	if ExitOK != 0 || ExitError != 1 {
		t.Errorf("退出码常量被改动: ok=%d err=%d", ExitOK, ExitError)
	}
}

// captureOutput 把默认日志记录器的输出临时接到缓冲区。
func captureOutput(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	log := logger.DefaultLogger()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stdout) })
	fn()
	return buf.String()
}

func TestBoxRowFitsBlockWidth(t *testing.T) {
	rows := [][2]string{
		{"火尖枪 HUOJIANGQIANG", ""},
		{"授权范围内的登录凭据批量测试工具", ""},
		{"版本", "v1.0.2-0.20260103165444-79bdf7188323+dirty"},
	}
	// 覆盖窄终端、默认宽度与宽终端：框线宽度必须始终等于 width，
	// 否则 banner 在真终端上会歪掉。
	for width := 20; width <= 80; width += 4 {
		for _, row := range rows {
			line := boxRow(width, row[0], row[1])
			if got := ui.DisplayWidth(line); got != width {
				t.Errorf("boxRow(%d, %q) 宽度 = %d", width, row[0], got)
			}
		}
	}
}

func TestSectionTitleFitsWidth(t *testing.T) {
	for _, width := range []int{30, 44, 56, 64} {
		got := ui.DisplayWidth(sectionTitle("运行参数", width))
		if got != width {
			t.Errorf("sectionTitle(运行参数, %d) 宽度 = %d", width, got)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want string
	}{
		{12 * time.Millisecond, "12ms"},
		{999 * time.Millisecond, "999ms"},
		{time.Second, "1s"},
		{1355 * time.Millisecond, "1.4s"},
		{3*time.Minute + 20*time.Second, "3m20s"},
	}
	for _, tt := range tests {
		if got := formatDuration(tt.in); got != tt.want {
			t.Errorf("formatDuration(%s) = %q, 期望 %q", tt.in, got, tt.want)
		}
	}
}

func TestPrintConfigAlignsValues(t *testing.T) {
	cfg := &config.Config{
		Host:          "https://example.com/login",
		UsersFile:     "downloads/data/users.txt",
		PasswordsFile: "downloads/data/rockyou.txt",
		RequestBody:   "username={user}&password={pass}",
		Method:        "POST",
		Threads:       10,
		Delay:         1,
		Timeout:       30,
		SuccessCodes:  []int{200, 302},
		FailMarker:    "用户名或密码错误",
	}

	out := captureOutput(t, func() { printConfig(cfg) })

	// 值列对齐是这次 UI 改造的核心：不同字数的中文标签，值必须落在同一列，
	// 因此每一行都必须是「两空格 + Label(定宽) + 值」。
	pairs := [][2]string{
		{"目标地址", cfg.Host},
		{"用户字典", cfg.UsersFile},
		{"密码字典", cfg.PasswordsFile},
		{"请求模板", cfg.RequestBody},
		{"请求方法", "POST"},
		{"并发/间隔", "10 线程 · 1 秒"},
		{"超时", "30 秒"},
		{"命中状态码", "200,302"},
		{"失败标记", cfg.FailMarker},
		{"结果输出", "仅日志"},
	}
	for _, pair := range pairs {
		want := "  " + ui.Label(pair[0]) + pair[1]
		if !strings.Contains(out, want) {
			t.Errorf("配置行未按定宽对齐: 期望包含 %q\n实际输出:\n%s", want, out)
		}
	}
}

func TestPrintSummaryReportsHits(t *testing.T) {
	stats := &runner.Stats{Total: 10, Done: 10, Hits: 2, Failures: 8}
	stats.Start()

	out := captureOutput(t, func() { printSummary(stats, nil) })

	for _, want := range []string{"收尾统计", "尝试", "10/10 (100.0%)", "命中", "共找到 2 组可用凭据"} {
		if !strings.Contains(out, want) {
			t.Errorf("摘要缺少 %q:\n%s", want, out)
		}
	}
}

func TestPrintSummaryErrorSkipsVerdict(t *testing.T) {
	stats := &runner.Stats{Total: 4, Done: 2, Failures: 2}
	stats.Start()

	out := captureOutput(t, func() { printSummary(stats, errTest) })

	if strings.Contains(out, "未发现可用凭据") || strings.Contains(out, "共找到") {
		t.Errorf("出错时不应打印结论:\n%s", out)
	}
}

// errTest 供 TestPrintSummaryErrorSkipsVerdict 使用。
var errTest = &testError{}

type testError struct{}

func (*testError) Error() string { return "boom" }
