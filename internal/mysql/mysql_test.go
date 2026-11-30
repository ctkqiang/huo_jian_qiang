package mysql

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestBuildDSN(t *testing.T) {
	dsn := buildDSN("root", "secret", Config{
		Host:     "127.0.0.1",
		Port:     3306,
		Database: "app",
		Timeout:  3 * time.Second,
	})

	for _, part := range []string{"root:secret", "tcp(127.0.0.1:3306)", "/app"} {
		if !strings.Contains(dsn, part) {
			t.Errorf("DSN 缺少 %q: %s", part, dsn)
		}
	}
}

func TestBuildDSNDefaultPort(t *testing.T) {
	dsn := buildDSN("root", "", Config{Host: "db.local"})
	if !strings.Contains(dsn, "tcp(db.local:3306)") {
		t.Errorf("默认端口未生效: %s", dsn)
	}
}

func TestBuildDSNRoundTrip(t *testing.T) {
	// 手写 DSN 在凭证含 @ : / ? 时会拼出错误的连接串；
	// 用驱动自己的 ParseDSN 回读，证明拼出来的串结构正确。
	cases := []struct {
		user, pass string
		host, port string
		db         string
	}{
		{"root", "secret", "127.0.0.1", "3306", "app"},
		{"us@er", "p:w/ss", "10.0.0.1", "3306", ""},
		{"u", "p@ss/word?x=1", "db.local", "3306", "d"},
	}

	for _, tc := range cases {
		dsn := buildDSN(tc.user, tc.pass, Config{
			Host:     tc.host,
			Port:     3306,
			Database: tc.db,
			Timeout:  time.Second,
		})

		parsed, err := mysql.ParseDSN(dsn)
		if err != nil {
			t.Errorf("ParseDSN(%q) 失败: %v", dsn, err)
			continue
		}
		if parsed.User != tc.user || parsed.Passwd != tc.pass {
			t.Errorf("凭证回读不符: got %q/%q, 期望 %q/%q", parsed.User, parsed.Passwd, tc.user, tc.pass)
		}
		if parsed.DBName != tc.db {
			t.Errorf("库名回读不符: %q, 期望 %q", parsed.DBName, tc.db)
		}
		if parsed.Addr != netJoinHostPort(tc.host, tc.port) {
			t.Errorf("地址回读不符: %q", parsed.Addr)
		}
	}
}

// netJoinHostPort 复刻 net.JoinHostPort，避免为断言再引一次包。
func netJoinHostPort(host, port string) string {
	return host + ":" + port
}

func TestIsAuthError(t *testing.T) {
	if !isAuthError(errors.New("Error 1045: Access denied for user")) {
		t.Error("1045 应判定为认证错误")
	}
	if !isAuthError(errors.New("access denied for user 'root'")) {
		t.Error("access denied 应判定为认证错误")
	}
	if isAuthError(nil) {
		t.Error("nil 不是错误")
	}
	if isAuthError(errors.New("connection refused")) {
		t.Error("connection refused 不是认证错误")
	}
}

func TestIsConnectionError(t *testing.T) {
	if !IsConnectionError(errors.New("dial tcp 10.0.0.1:3306: connect: connection refused")) {
		t.Error("connection refused 应判定为连接错误")
	}
	if !IsConnectionError(errors.New("Error 2003: Can't connect to MySQL server")) {
		t.Error("2003 应判定为连接错误")
	}
	if IsConnectionError(errors.New("Error 1045: Access denied")) {
		t.Error("认证错误不是连接错误")
	}
	if IsConnectionError(nil) {
		t.Error("nil 不是错误")
	}
}

func TestIsUnknownDatabase(t *testing.T) {
	if !isUnknownDatabase(errors.New("Error 1049: Unknown database 'app'")) {
		t.Error("1049 应判定为库不存在")
	}
	if isUnknownDatabase(errors.New("Error 1045: Access denied")) {
		t.Error("认证错误不是库不存在")
	}
}

func TestAttemptConnectRejectsEmptyHost(t *testing.T) {
	if _, err := AttemptConnectWithConfig("root", "x", Config{}); err == nil {
		t.Fatal("空主机应当报错")
	}
}

func TestAttemptConnectUnreachableHost(t *testing.T) {
	// 127.0.0.1 上的高位端口通常无人监听，且连接失败必须被归类为
	// 环境问题而不是「凭证无效」。
	ok, err := AttemptConnectWithConfig("root", "x", Config{
		Host:    "127.0.0.1",
		Port:    1,
		Timeout: 2 * time.Second,
	})
	if ok {
		t.Fatal("不应连接成功")
	}
	if err == nil {
		t.Fatal("环境问题必须返回错误，否则 runner 会把它当成凭证无效")
	}
	if !IsConnectionError(err) {
		t.Errorf("应被归类为连接错误: %v", err)
	}
}

func TestConfigAddress(t *testing.T) {
	if got := (Config{Host: "h", Port: 3307}).Address(); got != "h:3307" {
		t.Errorf("Address = %q", got)
	}
	if got := (Config{Host: "h"}).Address(); got != "h:3306" {
		t.Errorf("默认端口 Address = %q", got)
	}
}
