// Package warning 承载合规护栏。
//
// 只做一件事：在开跑之前拦住明显高风险的目标，给出可执行的提示，
// 然后退出。护栏不是授权证明——真正的授权仍然要由使用者自己确认。
package warning

import (
	"fmt"
	"strings"
)

// GovCNNotice 对 .gov.cn 目标的强制提示文案。
const GovCNNotice = "根据中国网络安全法规，禁止对 .gov.cn 域名进行未经授权的扫描或测试。请立即停止操作并确认已获得合法授权。"

// IsGovCN 判断目标是否落在 .gov.cn 网段。
//
// 只看主机名，不看路径：https://evil.com/x.gov.cn 不是政府站点，
// 拦它属于误伤；而 a.b.example.gov.cn 是，必须拦。
func IsGovCN(input string) bool {
	host := hostOf(input)
	if host == "" {
		return false
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	return host == "gov.cn" || strings.HasSuffix(host, ".gov.cn")
}

// hostOf 从用户输入里取出主机名。
//
// 带 scheme 的交给 url 解析，不带 scheme 的按「第一个 / ? # 之前」切，
// 这样 http://a.gov.cn 与 a.gov.cn/path 两种写法都能取对。
func hostOf(input string) string {
	value := strings.TrimSpace(input)
	if value == "" {
		return ""
	}

	if idx := strings.Index(value, "://"); idx >= 0 {
		rest := value[idx+3:]
		if end := strings.IndexAny(rest, "/?#"); end >= 0 {
			rest = rest[:end]
		}
		// user:pass@host 这种写法要把凭证摘掉。
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}
		// host:port 去端口；[v6]:port 同样处理。
		if strings.HasPrefix(rest, "[") {
			if close := strings.Index(rest, "]"); close > 0 {
				return rest[:close+1]
			}
			return rest
		}
		if colon := strings.LastIndex(rest, ":"); colon > 0 {
			return rest[:colon]
		}
		return rest
	}

	rest := value
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		rest = rest[:end]
	}
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		rest = rest[at+1:]
	}
	if strings.HasPrefix(rest, "[") {
		if close := strings.Index(rest, "]"); close > 0 {
			return rest[:close+1]
		}
		return rest
	}
	if colon := strings.LastIndex(rest, ":"); colon > 0 {
		return rest[:colon]
	}
	return rest
}

// Guard 对高风险目标返回错误，其余返回 nil。
//
// 返回的 error 已经是完整文案，调用方直接打印即可。
func Guard(target string) error {
	if IsGovCN(target) {
		return fmt.Errorf("%s", GovCNNotice)
	}
	return nil
}

// DisplayWarning 保留的历史入口，语义与 Guard 一致：
// 返回 (提示文案, 错误)。非高风险目标返回 ("", nil)。
func DisplayWarning(target string) (string, error) {
	if IsGovCN(target) {
		return GovCNNotice, fmt.Errorf("%s", GovCNNotice)
	}
	return "", nil
}
