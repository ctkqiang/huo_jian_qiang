// Package target 负责把命令行里的 --Host 解析成可执行的目标描述。
//
// 支持两类目标：
//
//	http://  https://   → HTTP 凭据测试
//	mysql://            → MySQL 凭据测试
//
// 解析结果同时给出「机器要用的字段」（scheme / host / port / database）
// 和「人要看的字段」（展示用的地址），避免后续各包各自字符串切割。
package target

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Kind 目标类型。
type Kind int

const (
	// KindUnknown 无法识别的目标。
	KindUnknown Kind = iota
	// KindHTTP Web 登录表单 / API。
	KindHTTP
	// KindMySQL MySQL 服务。
	KindMySQL
)

func (k Kind) String() string {
	switch k {
	case KindHTTP:
		return "HTTP"
	case KindMySQL:
		return "MySQL"
	default:
		return "未知"
	}
}

// Target 解析后的目标。
type Target struct {
	Kind     Kind
	Scheme   string // http / https / mysql
	Host     string // 主机名或 IP，不含端口
	Port     int    // 端口，0 表示使用协议默认值
	Database string // MySQL 数据库名，可为空
	Path     string // HTTP 路径，不含查询串
	RawQuery string // HTTP 查询串，不含问号
	User     string // DSN 内嵌用户名（可为空）
	Password string // DSN 内嵌口令（可为空）
	Raw      string // 用户原始输入
}

// DefaultPort 各协议的默认端口。
func (t *Target) DefaultPort() int {
	switch t.Scheme {
	case "https":
		return 443
	case "mysql":
		return 3306
	default:
		return 80
	}
}

// EffectivePort 返回端口，未显式给出时用协议默认值。
func (t *Target) EffectivePort() int {
	if t.Port > 0 {
		return t.Port
	}
	return t.DefaultPort()
}

// Address 返回 host:port，供展示与日志使用。
func (t *Target) Address() string {
	return net.JoinHostPort(t.Host, strconv.Itoa(t.EffectivePort()))
}

// Endpoint 返回真正发请求用的完整 URL（HTTP 目标）。
func (t *Target) Endpoint() string {
	if t.Kind != KindHTTP {
		return t.Raw
	}
	scheme := t.Scheme
	if scheme == "" {
		scheme = "http"
	}
	u := &url.URL{
		Scheme:   scheme,
		Host:     t.Address(),
		Path:     t.Path,
		RawQuery: t.RawQuery,
	}
	return u.String()
}

// Parse 解析 --Host 输入。
//
// 支持的写法：
//
//	http://127.0.0.1/login.php
//	https://example.com:8443/admin
//	127.0.0.1/login.php            （缺省 scheme 按 http 处理）
//	mysql://127.0.0.1:3306
//	mysql://root:secret@tcp(192.168.1.10:3306)/app
//	mysql://localhost
func Parse(input string) (*Target, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return nil, fmt.Errorf("目标地址不能为空")
	}

	lower := strings.ToLower(raw)

	switch {
	case strings.HasPrefix(lower, "mysql://"):
		return parseMySQL(raw)
	case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		return parseHTTP(raw)
	case strings.Contains(lower, "://"):
		return nil, fmt.Errorf("不支持的协议: %s（仅支持 http:// https:// mysql://）", raw)
	default:
		// 无 scheme：按 http 处理，方便直接粘贴 host/path。
		return parseHTTP("http://" + raw)
	}
}

func parseHTTP(raw string) (*Target, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("解析目标地址失败: %w", err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("目标地址缺少主机名: %s", raw)
	}

	t := &Target{
		Kind:     KindHTTP,
		Scheme:   strings.ToLower(u.Scheme),
		Raw:      raw,
		Path:     u.Path,
		RawQuery: u.RawQuery,
	}

	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("目标地址缺少主机名: %s", raw)
	}
	t.Host = host

	if p := u.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port <= 0 || port > 65535 {
			return nil, fmt.Errorf("端口号不合法: %s", p)
		}
		t.Port = port
	}

	return t, nil
}

// parseMySQL 同时接受两种写法：
//
//	mysql://host:port/db                       —— 字典驱动，不带凭证
//	mysql://user:pass@tcp(host:port)/db         —— go-sql-driver DSN 风格
//
// DSN 里内嵌的凭证会被保留，运行时作为第一组候选追加进字典。
func parseMySQL(raw string) (*Target, error) {
	rest := raw[len("mysql://"):]

	t := &Target{Kind: KindMySQL, Scheme: "mysql", Raw: raw}

	// 先摘出 tcp(...) 段，剩下的按 URL 解析。
	if idx := strings.Index(rest, "tcp("); idx >= 0 {
		end := strings.Index(rest[idx:], ")")
		if end < 0 {
			return nil, fmt.Errorf("MySQL 地址缺少右括号: %s", raw)
		}
		inner := rest[idx+len("tcp(") : idx+end]

		host, port, err := splitHostPort(inner, 3306)
		if err != nil {
			return nil, err
		}
		t.Host, t.Port = host, port

		// tcp(...) 之前的 user:pass@ 属于凭证，之后的 /db 属于库名。
		head := rest[:idx]
		if at := strings.LastIndex(head, "@"); at >= 0 {
			cred := head[:at]
			if colon := strings.Index(cred, ":"); colon >= 0 {
				t.User = cred[:colon]
				t.Password = cred[colon+1:]
			} else {
				t.User = cred
			}
		}
		if slash := strings.Index(rest[idx+end+1:], "/"); slash >= 0 {
			t.Database = strings.TrimPrefix(rest[idx+end+1+slash:], "/")
			if q := strings.IndexAny(t.Database, "?#"); q >= 0 {
				t.Database = t.Database[:q]
			}
		}
		return t, nil
	}

	// 简化写法 mysql://host[:port][/db]
	u, err := url.Parse("mysql://" + rest)
	if err != nil {
		return nil, fmt.Errorf("解析 MySQL 地址失败: %w", err)
	}

	host, port, err := splitHostPort(u.Hostname(), 3306)
	if err != nil {
		return nil, err
	}
	if u.Port() != "" {
		p, err := strconv.Atoi(u.Port())
		if err != nil || p <= 0 || p > 65535 {
			return nil, fmt.Errorf("端口号不合法: %s", u.Port())
		}
		port = p
	}

	t.Host, t.Port = host, port
	t.User = u.User.Username()
	t.Password, _ = u.User.Password()
	t.Database = strings.TrimPrefix(u.Path, "/")
	if q := strings.IndexAny(t.Database, "?#"); q >= 0 {
		t.Database = t.Database[:q]
	}

	if t.Host == "" {
		return nil, fmt.Errorf("MySQL 地址缺少主机名: %s", raw)
	}
	return t, nil
}

func splitHostPort(value string, defaultPort int) (string, int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", 0, fmt.Errorf("MySQL 地址缺少主机名")
	}

	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		// 没有端口，整体当主机名。
		return value, defaultPort, nil
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return "", 0, fmt.Errorf("端口号不合法: %s", portText)
	}
	return host, port, nil
}

// Resolve 解析目标主机名，返回找到的 IPv4 / IPv6 地址。
//
// 用于开跑前把「我要打的是哪台机器」摆到台面上，避免域名解析被
// 劫持或配错 hosts 后打错目标。解析失败不视为错误，只返回空串。
func (t *Target) Resolve(timeout time.Duration) (ipv4, ipv6 string) {
	if t == nil || t.Host == "" {
		return "", ""
	}
	if ip := net.ParseIP(t.Host); ip != nil {
		if ip.To4() != nil {
			return ip.String(), ""
		}
		return "", ip.String()
	}

	if timeout <= 0 {
		timeout = 3 * time.Second
	}

	resolver := net.Resolver{}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	addresses, err := resolver.LookupIPAddr(ctx, t.Host)
	if err != nil {
		return "", ""
	}

	for _, addr := range addresses {
		if addr.IP.To4() != nil {
			if ipv4 == "" {
				ipv4 = addr.IP.String()
			}
		} else if ipv6 == "" {
			ipv6 = addr.IP.String()
		}
	}
	return ipv4, ipv6
}
