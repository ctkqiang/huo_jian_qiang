package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/config"
	"github.com/ctkqiang/huo_jian_qiang/internal/httpclient"
	"github.com/ctkqiang/huo_jian_qiang/internal/ui"
)

func TestLoadDictionary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "list.txt")

	content := "admin\r\nroot\n\n# 这是注释\n  guest  \nuser\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	got, err := LoadDictionary(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}

	want := []string{"admin", "root", "  guest  ", "user"}
	if len(got) != len(want) {
		t.Fatalf("行数 = %d, 期望 %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("第 %d 行 = %q, 期望 %q", i, got[i], want[i])
		}
	}
}

func TestLoadDictionaryMissingFile(t *testing.T) {
	if _, err := LoadDictionary(filepath.Join(t.TempDir(), "nope.txt")); err == nil {
		t.Fatal("缺失文件应当报错")
	}
}

func TestStatsSnapshot(t *testing.T) {
	stats := &Stats{}
	stats.Total = 100
	stats.Start()

	atomic.AddInt64(&stats.Done, 40)
	atomic.AddInt64(&stats.Hits, 2)
	atomic.AddInt64(&stats.Failures, 37)
	atomic.AddInt64(&stats.Errors, 1)
	atomic.AddInt64(&stats.RateLimited, 1)

	// 起止时间的分辨率是微秒级，不等一下算不出速率。
	time.Sleep(20 * time.Millisecond)

	snap := stats.Snapshot()
	if snap.Done != 40 || snap.Hits != 2 || snap.Failures != 37 || snap.Errors != 1 {
		t.Errorf("快照不符: %+v", snap)
	}
	if snap.Total != 100 {
		t.Errorf("Total = %d", snap.Total)
	}
	if !strings.Contains(snap.String(), "命中 2") {
		t.Errorf("摘要缺少命中数: %s", snap.String())
	}
	if snap.Rate <= 0 {
		t.Errorf("速率应大于 0: %f", snap.Rate)
	}
	if snap.Elapsed < 10*time.Millisecond {
		t.Errorf("耗时异常: %s", snap.Elapsed)
	}
}

func TestThrottler(t *testing.T) {
	th := newThrottler(map[string]int{"error": 2})

	if !th.allow("error") || !th.allow("error") {
		t.Fatal("前两次应放行")
	}
	if th.allow("error") {
		t.Error("超过上限后应静默")
	}

	// 未登记的 key 默认只放行一次。
	if !th.allow("unknown") {
		t.Fatal("未登记 key 首次应放行")
	}
	if th.allow("unknown") {
		t.Error("未登记 key 第二次应静默")
	}
}

func TestRender(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		template string
		user     string
		pass     string
		want     string
	}{
		{
			name:     "GET 查询串必须编码",
			method:   "GET",
			template: "username={user}&password={pass}",
			user:     "admin",
			pass:     "p&ss=w0rd",
			want:     "username=admin&password=p%26ss%3Dw0rd",
		},
		{
			name:     "表单体必须编码",
			method:   "POST",
			template: "username={user}&password={pass}",
			user:     "a b",
			pass:     "x",
			want:     "username=a+b&password=x",
		},
		{
			name:     "JSON 载荷不编码",
			method:   "POST",
			template: `{"username":"{user}","password":"{pass}"}`,
			user:     "ad\"min",
			pass:     "x",
			want:     `{"username":"ad"min","password":"x"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{Method: tt.method, RequestBody: tt.template}
			got := render(cfg, Job{User: tt.user, Password: tt.pass})
			if got != tt.want {
				t.Errorf("render = %q, 期望 %q", got, tt.want)
			}
		})
	}
}

func TestIsSuccess(t *testing.T) {
	ok := &httpclient.Response{Status: 200, Body: "welcome"}
	badPage := &httpclient.Response{Status: 200, Body: "用户名或密码错误"}
	notFound := &httpclient.Response{Status: 404, Body: "nope"}

	base := &config.Config{SuccessCodes: []int{200}}

	if !isSuccess(base, ok) {
		t.Error("200 应判定为命中")
	}
	if isSuccess(base, notFound) {
		t.Error("404 不应判定为命中")
	}

	withMarker := &config.Config{SuccessCodes: []int{200}, FailMarker: "错误"}
	if !isSuccess(withMarker, ok) {
		t.Error("无失败标记的 200 应命中")
	}
	if isSuccess(withMarker, badPage) {
		t.Error("带失败标记的 200 应判定为失败")
	}
}

func TestHTTPHitsExactlyOneCredential(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		// 只有 admin/secret 这一组是有效凭据。
		if r.Form.Get("username") == "admin" && r.Form.Get("password") == "secret" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("<html>dashboard</html>"))
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("用户名或密码错误"))
	}))
	defer server.Close()

	dir := t.TempDir()
	users := filepath.Join(dir, "users.txt")
	passes := filepath.Join(dir, "passes.txt")
	writeLines(t, users, []string{"admin", "root"})
	writeLines(t, passes, []string{"wrong", "secret"})

	cfg := mustParse(t, []string{
		"-Host", server.URL + "/login",
		"-m", "POST",
		"-u", users,
		"-p", passes,
		"-a", "username={user}&password={pass}",
		"--fail-marker", "错误",
		"--no-progress",
	})

	stats, err := HTTP(context.Background(), cfg)
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}

	snap := stats.Snapshot()
	if snap.Total != 4 {
		t.Errorf("Total = %d, 期望 4", snap.Total)
	}
	if snap.Hits != 1 {
		t.Errorf("Hits = %d, 期望 1", snap.Hits)
	}
	if snap.Failures != 3 {
		t.Errorf("Failures = %d, 期望 3", snap.Failures)
	}
	if snap.Done != 4 {
		t.Errorf("Done = %d, 期望 4", snap.Done)
	}
}

func TestHTTPWithoutMarkerCountsAll200(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	dir := t.TempDir()
	users := filepath.Join(dir, "users.txt")
	passes := filepath.Join(dir, "passes.txt")
	writeLines(t, users, []string{"admin"})
	writeLines(t, passes, []string{"a", "b", "c"})

	cfg := mustParse(t, []string{
		"-Host", server.URL,
		"-u", users,
		"-p", passes,
		"--no-progress",
	})

	stats, err := HTTP(context.Background(), cfg)
	if err != nil {
		t.Fatalf("执行失败: %v", err)
	}
	if snap := stats.Snapshot(); snap.Hits != 3 {
		t.Errorf("Hits = %d, 期望 3", snap.Hits)
	}
}

func TestHTTPWritesHitsToFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	dir := t.TempDir()
	users := filepath.Join(dir, "users.txt")
	passes := filepath.Join(dir, "passes.txt")
	out := filepath.Join(dir, "hits.txt")
	writeLines(t, users, []string{"admin"})
	writeLines(t, passes, []string{"pw1", "pw2"})

	cfg := mustParse(t, []string{
		"-Host", server.URL,
		"-u", users,
		"-p", passes,
		"--out", out,
		"--no-progress",
	})

	if _, err := HTTP(context.Background(), cfg); err != nil {
		t.Fatalf("执行失败: %v", err)
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("读取命中文件失败: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("命中行数 = %d, 期望 2: %q", len(lines), data)
	}
	if lines[0] != "admin:pw1" || lines[1] != "admin:pw2" {
		t.Errorf("命中内容不符: %q", lines)
	}

	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("stat 失败: %v", err)
	}
	// Windows 不实现 Unix 权限位，os.OpenFile 的 0600 会被忽略，
	// Mode().Perm() 恒为 0666，这条断言只在类 Unix 上有意义。
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("命中文件权限 = %o, 期望 600", info.Mode().Perm())
	}
}

func TestHTTPAbortsWhenUnreachable(t *testing.T) {
	// 起一个立刻关闭的服务，端口随后必然拒绝连接。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close()

	dir := t.TempDir()
	users := filepath.Join(dir, "users.txt")
	passes := filepath.Join(dir, "passes.txt")
	writeLines(t, users, []string{"admin", "root", "guest"})
	writeLines(t, passes, []string{"a", "b", "c", "d", "e", "f"})

	cfg := mustParse(t, []string{
		"-Host", url,
		"-u", users,
		"-p", passes,
		"-t", "2",
		"--timeout", "2",
		"--no-progress",
	})

	start := time.Now()
	stats, err := HTTP(context.Background(), cfg)
	if err == nil {
		t.Fatal("不可达目标应当返回错误")
	}
	if !strings.Contains(err.Error(), "不可达") {
		t.Errorf("错误信息应说明目标不可达: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 30*time.Second {
		t.Errorf("熔断过慢: %s", elapsed)
	}
	if stats == nil {
		t.Fatal("即使失败也应返回统计")
	}
}

func TestHTTPRejectsMySQLTarget(t *testing.T) {
	cfg := mustParse(t, []string{"-Host", "mysql://127.0.0.1:3306"})
	_, err := HTTP(context.Background(), cfg)
	if err == nil {
		t.Fatal("MySQL 目标不应被 HTTP 引擎接受")
	}
	if !strings.Contains(err.Error(), "不是 HTTP") {
		t.Errorf("错误信息应说明目标类型不符: %v", err)
	}
}

func TestMySQLRejectsHTTPTarget(t *testing.T) {
	cfg := mustParse(t, []string{"-Host", "http://127.0.0.1/"})
	_, err := MySQL(context.Background(), cfg)
	if err == nil {
		t.Fatal("HTTP 目标不应被 MySQL 引擎接受")
	}
	if !strings.Contains(err.Error(), "不是 MySQL") {
		t.Errorf("错误信息应说明目标类型不符: %v", err)
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"example.com/x", "http://example.com/x"},
		{"https://example.com/x", "https://example.com/x"},
		{"http://example.com", "http://example.com"},
	}
	for _, tt := range tests {
		if got := normalizeBaseURL(tt.in); got != tt.want {
			t.Errorf("normalizeBaseURL(%q) = %q, 期望 %q", tt.in, got, tt.want)
		}
	}
}

func TestProgressLineNonInteractive(t *testing.T) {
	snap := Snapshot{Total: 100, Done: 25, Hits: 1, Rate: 10}

	line := progressLine(snap, false, 0)
	if !strings.Contains(line, "[进度] 25/100 (25.0%)") {
		t.Errorf("进度文本不完整: %q", line)
	}
	if !strings.Contains(line, "命中 1") || !strings.Contains(line, "10.0 次/秒") {
		t.Errorf("进度缺少计数或速率: %q", line)
	}
	if strings.Contains(line, "█") || strings.Contains(line, "░") {
		t.Errorf("非交互终端不应输出进度条: %q", line)
	}
	if !strings.Contains(line, "剩余") {
		t.Errorf("有剩余任务时应给出预计时间: %q", line)
	}
}

func TestProgressLineInteractiveFitsWidth(t *testing.T) {
	snap := Snapshot{Total: 1000, Done: 250, Hits: 3, Rate: 42.5}

	for _, width := range []int{0, 60, 80, 120} {
		line := progressLine(snap, true, width)
		limit := width
		if limit <= 0 {
			limit = 80
		}
		if got := ui.DisplayWidth(line); got > limit {
			t.Errorf("width=%d 时进度行 %d 列，超出终端: %q", width, got, line)
		}
		// 窄终端允许丢掉进度条保可读性，宽终端必须画出来。
		if width >= 80 && !strings.Contains(line, "█") {
			t.Errorf("width=%d 时应输出进度条: %q", width, line)
		}
	}
}

func TestProgressLineOmitsETAWhenDone(t *testing.T) {
	snap := Snapshot{Total: 10, Done: 10, Rate: 5}
	if line := progressLine(snap, false, 0); strings.Contains(line, "剩余") {
		t.Errorf("已跑完不应显示剩余时间: %q", line)
	}
}

func TestETAString(t *testing.T) {
	if got := etaString(Snapshot{Total: 10, Done: 5, Rate: 0}); got != "" {
		t.Errorf("速率为 0 时应返回空串, 实际 %q", got)
	}
	if got := etaString(Snapshot{Total: 10, Done: 10, Rate: 5}); got != "" {
		t.Errorf("已完成时应返回空串, 实际 %q", got)
	}
	if got := etaString(Snapshot{Total: 100, Done: 25, Rate: 10}); got != "8s" {
		t.Errorf("ETA = %q, 期望 8s", got)
	}
	if got := etaString(Snapshot{Total: 100, Done: 99, Rate: 100}); got != "1 秒内" {
		t.Errorf("不足 1 秒时 ETA = %q", got)
	}
}

// ---------------------------------------------------------------- helpers

func writeLines(t *testing.T, path string, lines []string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("写入 %s 失败: %v", path, err)
	}
}

func mustParse(t *testing.T, args []string) *config.Config {
	t.Helper()
	cfg, err := config.Parse(args, nil)
	if err != nil {
		t.Fatalf("参数解析失败: %v", err)
	}
	return cfg
}
