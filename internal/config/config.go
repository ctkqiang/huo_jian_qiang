// Package config 解析并校验命令行参数。
//
// 单独成包的原因：app / runner 都要读配置，而 flag 解析必须可测试——
// Parse 接收 []string，测试里直接喂参数，不污染全局 flag 状态。
package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
)

// ExitCodeUsage 参数不合法时的退出码，与「运行期错误(1)」区分开，
// 脚本里可以据此判断是自己写错了命令还是目标出了问题。
const ExitCodeUsage = 2

// Config 一次运行所需的全部参数。
type Config struct {
	Host          string // 目标地址（必填）
	UsersFile     string // 用户名字典路径
	PasswordsFile string // 密码字典路径
	RequestBody   string // 请求体/查询串模板，含 {user} {pass}
	Method        string // HTTP 方法
	Delay         int    // 全局请求间隔（秒），所有线程共享
	Threads       int    // 并发数
	Timeout       int    // 单次请求超时（秒）
	DataDir       string // 字典与产物根目录

	SuccessCodes []int  // 判定为命中的状态码
	FailMarker   string // 出现该子串时判定为失败（优先于状态码）
	Output       string // 命中结果追加写入的文件

	Verbose         bool // 打开解释性输出
	Progress        bool // 打开进度行
	RefreshWordlist bool // 强制重新下载字典
	NoDownload      bool // 禁止联网下载字典
	ShowVersion     bool // 只打印版本
	ShowHelp        bool // 只打印帮助

	// successCodesRaw 是 --success-codes 的原始字符串，normalize 时解析。
	successCodesRaw string
}

// Usage 返回帮助文案。纯文本、无 emoji，窄终端也能读。
func Usage(program string) string {
	return fmt.Sprintf(`%s %s — 授权范围内的登录凭据批量测试工具

用法:
  %s --Host <目标> [选项]
  %s version
  %s help

目标 (--Host):
  http://127.0.0.1/login.php           Web 登录表单 / API
  https://example.com:8443/admin        带端口与路径
  mysql://127.0.0.1:3306                MySQL 服务
  mysql://root:secret@tcp(h:3306)/app   DSN 写法，内嵌凭证作为第一组候选

参数:
  --Host, -H <地址>      目标地址（必填）
  -u <文件|*U*>          用户字典，*U* = 内置默认（<data-dir>/data/users.txt）
  -p <文件|*P*>          密码字典，*P* = 自动下载 rockyou（<data-dir>/data/rockyou.txt）
  --data-dir <目录>      字典根目录（默认 %s，环境变量 %s）
  --no-download          禁止联网下载字典，缺失时报错退出
  --refresh-wordlist     强制重新下载密码字典
  -a <模板>              请求体模板，支持 {user} {pass}（默认 %q）
  -m <方法>              HTTP 方法 GET/POST（默认 GET，MySQL 模式忽略）
  -d <秒>                全局请求间隔，所有线程共享（默认 %d）
  -t <并发>              并发数（默认 %d，环境变量 %s）
  --timeout <秒>         单次请求超时（默认 %d）
  --success-codes <列表> 判定为命中的状态码，逗号分隔（默认 200）
  --fail-marker <文本>   响应包含该文本时判定为失败，优先于状态码
  --out <文件>           把命中的凭据追加写入该文件
  -v, --verbose          打开解释性输出
  --progress             打开进度行（交互终端默认开启）
  --no-progress          关闭进度行
  --version              打印版本后退出
  --help, -h             打印本帮助

退出码:
  0 运行完成   1 运行期错误   2 参数错误

示例:
  %s --Host https://example.com/wp-login.php -m POST \
     -a "log={user}&pwd={pass}&wp-submit=Login" -t 10 -d 1
  %s --Host mysql://127.0.0.1:3306 -t 5 -d 1

仅可用于你拥有书面授权的目标。
`,
		constants.APPName, constants.DisplayVersion(),
		program, program, program,
		constants.DefaultDataDir, constants.EnvDataDir,
		constants.DefaultRequestBody,
		constants.DefaultDelay, constants.DefaultThreads, constants.EnvThreads,
		constants.DefaultTimeout,
		program, program)
}

// Parse 解析参数。
//
// 返回 ShowHelp / ShowVersion 为真时，调用方打印对应内容后以 0 退出；
// 返回 error 时调用方以 ExitCodeUsage 退出。
func Parse(args []string, output io.Writer) (*Config, error) {
	if output == nil {
		output = io.Discard
	}

	program := ProgramName()
	cfg := &Config{}

	fs := flag.NewFlagSet(constants.APPName, flag.ContinueOnError)
	fs.SetOutput(output)
	fs.Usage = func() { fmt.Fprint(output, Usage(program)) }

	// 历史参数名保持不变，README 里的老命令仍然可用。
	fs.StringVar(&cfg.Host, "Host", "", "目标地址")
	fs.StringVar(&cfg.Host, "H", "", "目标地址（简写）")
	fs.StringVar(&cfg.UsersFile, "u", constants.MarkUsers, "用户字典")
	fs.StringVar(&cfg.PasswordsFile, "p", constants.MarkPasswords, "密码字典")
	fs.StringVar(&cfg.RequestBody, "a", constants.DefaultRequestBody, "请求体模板")
	fs.StringVar(&cfg.Method, "m", "GET", "HTTP 方法")
	fs.IntVar(&cfg.Delay, "d", constants.DefaultDelay, "全局请求间隔（秒）")
	fs.IntVar(&cfg.Threads, "t", constants.DefaultThreads, "并发数")
	fs.IntVar(&cfg.Timeout, "timeout", constants.DefaultTimeout, "单次请求超时（秒）")
	fs.StringVar(&cfg.DataDir, "data-dir", defaultDataDir(), "字典根目录")

	fs.StringVar(&cfg.successCodesRaw, "success-codes", "200", "判定为命中的状态码")
	fs.StringVar(&cfg.FailMarker, "fail-marker", "", "响应包含该文本时判定为失败")
	fs.StringVar(&cfg.Output, "out", "", "命中结果追加写入的文件")

	fs.BoolVar(&cfg.Verbose, "v", false, "解释性输出")
	fs.BoolVar(&cfg.Verbose, "verbose", false, "解释性输出")
	fs.BoolVar(&cfg.RefreshWordlist, "refresh-wordlist", false, "强制重新下载密码字典")
	fs.BoolVar(&cfg.NoDownload, "no-download", false, "禁止联网下载字典")
	fs.BoolVar(&cfg.ShowVersion, "version", false, "打印版本")
	fs.BoolVar(&cfg.ShowHelp, "help", false, "打印帮助")
	fs.BoolVar(&cfg.ShowHelp, "h", false, "打印帮助")

	// 进度行默认跟随 TTY：交互终端开、管道关，可用 --progress/--no-progress 覆盖。
	progress := fs.Bool("progress", false, "打开进度行")
	noProgress := fs.Bool("no-progress", false, "关闭进度行")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			cfg.ShowHelp = true
			return cfg, nil
		}
		return nil, fmt.Errorf("参数错误: %w", err)
	}

	// 显式出现过的参数名，用于「环境变量不覆盖命令行」。
	passed := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { passed[f.Name] = true })

	// 支持 `huojianqiang version` / `help` 这种子命令写法。
	if rest := fs.Args(); len(rest) > 0 {
		switch strings.ToLower(rest[0]) {
		case "version":
			cfg.ShowVersion = true
			return cfg, nil
		case "help":
			cfg.ShowHelp = true
			return cfg, nil
		default:
			return nil, fmt.Errorf("无法识别的位置参数: %s（用 %s help 查看用法）", rest[0], program)
		}
	}

	if cfg.ShowHelp || cfg.ShowVersion {
		return cfg, nil
	}

	switch {
	case *progress:
		cfg.Progress = true
	case *noProgress:
		cfg.Progress = false
	default:
		cfg.Progress = logger.InteractiveOutput()
	}

	if err := cfg.normalize(passed); err != nil {
		return nil, err
	}
	return cfg, nil
}

// normalize 统一大小写、展开特殊标记、补环境变量并做基础校验。
func (c *Config) normalize(passed map[string]bool) error {
	if passed == nil {
		passed = map[string]bool{}
	}

	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return fmt.Errorf("缺少必填参数: --Host（目标地址）")
	}

	if !passed["t"] && !passed["threads"] {
		if v := strings.TrimSpace(os.Getenv(constants.EnvThreads)); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				c.Threads = n
			}
		}
	}

	if !passed["data-dir"] {
		if v := strings.TrimSpace(os.Getenv(constants.EnvDataDir)); v != "" {
			c.DataDir = v
		}
	}

	c.Method = strings.ToUpper(strings.TrimSpace(c.Method))
	if c.Method == "" {
		c.Method = "GET"
	}
	switch c.Method {
	case "GET", "POST":
	default:
		return fmt.Errorf("不支持的请求方法: %s（仅支持 GET / POST）", c.Method)
	}

	if c.Threads < 1 {
		c.Threads = 1
	}
	if c.Delay < 0 {
		c.Delay = 0
	}
	if c.Timeout <= 0 {
		c.Timeout = constants.DefaultTimeout
	}

	c.DataDir = strings.TrimSpace(c.DataDir)
	if c.DataDir == "" {
		c.DataDir = constants.DefaultDataDir
	}

	c.UsersFile = expandMark(c.UsersFile, c.DataDir, constants.MarkUsers, constants.UsersSeedFile)
	c.PasswordsFile = expandMark(c.PasswordsFile, c.DataDir, constants.MarkPasswords, constants.PasswordSeedFile)

	codes, err := parseSuccessCodes(c.successCodesRaw)
	if err != nil {
		return err
	}
	c.SuccessCodes = codes

	c.RequestBody = strings.TrimSpace(c.RequestBody)
	if c.RequestBody == "" {
		c.RequestBody = constants.DefaultRequestBody
	}

	return nil
}

func parseSuccessCodes(value string) ([]int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return []int{200}, nil
	}

	var codes []int
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		code, err := strconv.Atoi(part)
		if err != nil || code < 100 || code > 599 {
			return nil, fmt.Errorf("状态码不合法: %q（应为 100-599 的整数）", part)
		}
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		return nil, fmt.Errorf("--success-codes 没有解析出任何状态码")
	}
	return codes, nil
}

// ProgramName 返回可执行文件名，用于帮助文案。
func ProgramName() string {
	if name := filepath.Base(os.Args[0]); name != "" && name != "." {
		return name
	}
	return constants.APPNameEn
}

func defaultDataDir() string {
	if v := strings.TrimSpace(os.Getenv(constants.EnvDataDir)); v != "" {
		return v
	}
	return constants.DefaultDataDir
}

// expandMark 把 *U* / *P* 之类的特殊标记展开成真实路径。
func expandMark(value, dataDir, mark, seed string) string {
	value = strings.TrimSpace(value)
	if value == mark {
		return filepath.Join(dataDir, "data", seed)
	}
	return value
}
