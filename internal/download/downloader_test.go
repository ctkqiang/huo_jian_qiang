package download

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNewUsesDefaultDataDir(t *testing.T) {
	d := New("")
	if d.DataDir == "" {
		t.Fatal("DataDir 不应为空")
	}
	if d.Client == nil {
		t.Fatal("Client 不应为 nil")
	}
}

func TestDataFile(t *testing.T) {
	d := New("dicts")
	got := d.DataFile("users.txt")
	want := filepath.Join("dicts", "data", "users.txt")
	if got != want {
		t.Errorf("DataFile = %q, 期望 %q", got, want)
	}
}

func TestDownloadFileSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.txt":
			w.Write([]byte("alpha\nbeta\n"))
		case "/ok":
			w.Write([]byte("no suffix"))
		case "/empty.txt":
			w.WriteHeader(http.StatusOK)
		case "/missing.txt":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("not found"))
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	t.Run("正常下载", func(t *testing.T) {
		path, err := New(t.TempDir()).DownloadFile(server.URL + "/ok.txt")
		if err != nil {
			t.Fatalf("下载失败: %v", err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("读取失败: %v", err)
		}
		if string(data) != "alpha\nbeta\n" {
			t.Errorf("内容不符: %q", data)
		}
		if filepath.Ext(path) != ".txt" {
			t.Errorf("文件名缺少 .txt: %q", path)
		}
	})

	t.Run("404 必须报错", func(t *testing.T) {
		// 旧实现在这里返回 nil，404 页面会被当成字典读进内存。
		if _, err := New(t.TempDir()).DownloadFile(server.URL + "/missing.txt"); err == nil {
			t.Fatal("404 应当报错")
		}
	})

	t.Run("空文件必须报错", func(t *testing.T) {
		if _, err := New(t.TempDir()).DownloadFile(server.URL + "/empty.txt"); err == nil {
			t.Fatal("空文件应当报错")
		}
	})

	t.Run("非 .txt 自动补后缀", func(t *testing.T) {
		path, err := New(t.TempDir()).DownloadFile(server.URL + "/ok")
		if err != nil {
			t.Fatalf("下载失败: %v", err)
		}
		if filepath.Ext(path) != ".txt" {
			t.Errorf("后缀未补齐: %q", path)
		}
	})

	t.Run("连接失败", func(t *testing.T) {
		if _, err := New(t.TempDir()).DownloadFile("http://127.0.0.1:1/nope.txt"); err == nil {
			t.Fatal("连接失败应当报错")
		}
	})
}

func TestEnsureWordlistSkipsExisting(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write([]byte("password\n"))
	}))
	defer server.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "data", "rockyou.txt")

	if _, err := New(dir).EnsureWordlist(server.URL+"/rockyou.txt", dest, false); err != nil {
		t.Fatalf("首次下载失败: %v", err)
	}
	if _, err := New(dir).EnsureWordlist(server.URL+"/rockyou.txt", dest, false); err != nil {
		t.Fatalf("二次调用失败: %v", err)
	}

	if got := hits.Load(); got != 1 {
		t.Errorf("已存在时不应重复下载，实际请求 %d 次", got)
	}

	// refresh 强制重下。
	if _, err := New(dir).EnsureWordlist(server.URL+"/rockyou.txt", dest, true); err != nil {
		t.Fatalf("refresh 下载失败: %v", err)
	}
	if got := hits.Load(); got != 2 {
		t.Errorf("refresh 应当重新下载，实际请求 %d 次", got)
	}
}

func TestEnsureUsersFileDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data", "users.txt")

	if err := WriteUsersFile(path); err != nil {
		t.Fatalf("写入失败: %v", err)
	}
	custom := []byte("my-own-user\n")
	if err := os.WriteFile(path, custom, 0o644); err != nil {
		t.Fatalf("写入自定义内容失败: %v", err)
	}

	if _, err := New(dir).EnsureUsersFile(path); err != nil {
		t.Fatalf("EnsureUsersFile 失败: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}
	if !bytes.Equal(got, custom) {
		t.Error("EnsureUsersFile 覆盖了用户已有的字典")
	}
}

func TestWriteUsersFileContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "users.txt")
	if err := WriteUsersFile(path); err != nil {
		t.Fatalf("写入失败: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取失败: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != len(UserSeed) {
		t.Errorf("行数 = %d, 期望 %d", len(lines), len(UserSeed))
	}

	seen := make(map[string]bool, len(lines))
	for _, line := range lines {
		if line == "" {
			t.Error("存在空行")
		}
		if seen[line] {
			t.Errorf("存在重复用户名: %s", line)
		}
		seen[line] = true
	}
	for _, required := range []string{"admin", "root"} {
		if !seen[required] {
			t.Errorf("缺少常用用户名: %s", required)
		}
	}
}

func TestCreateUsersTxtLegacyPath(t *testing.T) {
	dir := t.TempDir()
	if err := CreateUsersTxt(dir); err != nil {
		t.Fatalf("失败: %v", err)
	}
	path := filepath.Join(dir, "downloads", "data", "users.txt")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("未生成 %s: %v", path, err)
	}
}

func TestRemoteName(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{"https://example.com/dict/rockyou.txt", "rockyou.txt"},
		{"https://example.com/dict/rockyou", "rockyou.txt"},
		{"https://example.com/dict/rockyou.txt?token=abc", "rockyou.txt"},
	}
	for _, tt := range tests {
		if got := remoteName(tt.url); got != tt.want {
			t.Errorf("remoteName(%q) = %q, 期望 %q", tt.url, got, tt.want)
		}
	}
}

func TestDownloadWritesAtomically(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("one\ntwo\n"))
	}))
	defer server.Close()

	dir := t.TempDir()
	path, err := New(dir).DownloadFile(server.URL + "/list.txt")
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}

	// 不应留下 .part 临时文件。
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("列目录失败: %v", err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".part-") {
			t.Errorf("残留临时文件: %s", entry.Name())
		}
	}
}
