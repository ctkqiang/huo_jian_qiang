package httpclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBuildURL(t *testing.T) {
	tests := []struct {
		base  string
		query string
		want  string
	}{
		{"http://x/login", "", "http://x/login"},
		{"http://x/login", "a=1", "http://x/login?a=1"},
		{"http://x/login?a=1", "b=2", "http://x/login?a=1&b=2"},
		{"http://x/login", "?a=1", "http://x/login?a=1"},
	}
	for _, tt := range tests {
		got, err := BuildURL(tt.base, tt.query)
		if err != nil {
			t.Fatalf("BuildURL(%q, %q) 报错: %v", tt.base, tt.query, err)
		}
		if got != tt.want {
			t.Errorf("BuildURL(%q, %q) = %q, 期望 %q", tt.base, tt.query, got, tt.want)
		}
	}
}

func TestBuildURLEmptyBase(t *testing.T) {
	if _, err := BuildURL("", "a=1"); err == nil {
		t.Fatal("空 base 应当报错")
	}
}

func TestEscapeValues(t *testing.T) {
	got := EscapeValues("u={user}&p={pass}", "ad min", "p&ss=w0rd")
	want := "u=ad+min&p=p%26ss%3Dw0rd"
	if got != want {
		t.Errorf("EscapeValues = %q, 期望 %q", got, want)
	}
}

func TestReplaceValues(t *testing.T) {
	// 原始替换不做任何转义：JSON 载荷里的引号必须原样保留。
	got := ReplaceValues(`{"u":"{user}","p":"{pass}"}`, `a"b`, "c")
	want := `{"u":"a"b","p":"c"}`
	if got != want {
		t.Errorf("ReplaceValues = %q, 期望 %q", got, want)
	}
}

func TestIsJSON(t *testing.T) {
	tests := []struct {
		body string
		want bool
	}{
		{`{"a":1}`, true},
		{`  [{"a":1}]`, true},
		{"username={user}", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := IsJSON(tt.body); got != tt.want {
			t.Errorf("IsJSON(%q) = %v, 期望 %v", tt.body, got, tt.want)
		}
	}
}

func TestDoPost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("方法 = %s", r.Method)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q", ct)
		}
		body := make([]byte, 1024)
		n, _ := r.Body.Read(body)
		if !strings.Contains(string(body[:n]), "username=admin") {
			t.Errorf("请求体不符: %s", body[:n])
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("welcome"))
	}))
	defer server.Close()

	resp, err := Post(server.URL, "username=admin&password=x", 5*time.Second)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if resp.Status != http.StatusOK {
		t.Errorf("Status = %d", resp.Status)
	}
	if resp.Body != "welcome" {
		t.Errorf("Body = %q", resp.Body)
	}
	if resp.Length != len("welcome") {
		t.Errorf("Length = %d", resp.Length)
	}
	if resp.Truncated {
		t.Error("不应被截断")
	}
}

func TestDoJSONContentType(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("Content-Type = %q", ct)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	resp, err := Post(server.URL, `{"username":"a"}`, 5*time.Second)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if resp.Status != http.StatusUnauthorized {
		t.Errorf("Status = %d", resp.Status)
	}
}

func TestDoGetAppendsQuery(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("username"); got != "admin" {
			t.Errorf("username = %q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	base, _ := BuildURL(server.URL+"/login", "username=admin&password=x")
	resp, err := Get(base, "", 5*time.Second)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if resp.Status != http.StatusOK {
		t.Errorf("Status = %d", resp.Status)
	}
}

func TestDoTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
	}))
	defer server.Close()

	if _, err := Get(server.URL, "", 50*time.Millisecond); err == nil {
		t.Fatal("超时应当报错")
	}
}

func TestDoEmptyURL(t *testing.T) {
	if _, err := Do(Request{URL: "", Method: "GET"}); err == nil {
		t.Fatal("空 URL 应当报错")
	}
}

func TestDoContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := DoContext(ctx, Request{URL: "http://127.0.0.1:1/", Method: "GET"}); err == nil {
		t.Fatal("已取消的上下文应当报错")
	}
}

func TestDoFollowsRedirect(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard", http.StatusFound)
	})
	mux.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	resp, err := Post(server.URL+"/login", "a=b", 5*time.Second)
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if resp.Status != http.StatusOK {
		t.Errorf("跟随重定向后 Status = %d, 期望 200", resp.Status)
	}
	if !strings.HasSuffix(resp.FinalURL, "/dashboard") {
		t.Errorf("FinalURL = %q", resp.FinalURL)
	}
}
