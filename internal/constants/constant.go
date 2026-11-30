// Package constants 集中存放应用元信息、默认值与调色板。
//
// 拆成独立包的原因和 PwnCamera 一致：版本号要能被 ldflags 注入，
// 颜色与默认值要被 logger / config / runner 三方共用，散落在各包
// 里迟早出现两套写法。
package constants

const (
	// APPName 展示名，出现在日志前缀与 banner 中。
	APPName = "火尖枪"
	// APPNameEn机器可读名，用于环境变量前缀与数据目录。
	APPNameEn = "huojianqiang"
	// Repository 项目地址。
	Repository = "https://github.com/ctkqiang/huo_jian_qiang"
	// PasswordList 默认密码字典来源，缺失时按需下载。
	PasswordList = "https://github.com/ctkqiang/ZhiMing/releases/download/rockyou.txt/rockyou.txt"
	// UsersSeed 内置的常见用户名种子表。
	UsersSeedFile = "users.txt"
	// PasswordSeedFile 密码字典的文件名。
	PasswordSeedFile = "rockyou.txt"
)

// 运行期默认值。命令行参数缺省时取这里，改这里即可全局生效。
const (
	DefaultDelay   = 0
	DefaultThreads = 1
	DefaultTimeout = 30
	DefaultDataDir = "downloads"

	// MarkUsers / MarkPasswords 是命令行里表示「用内置默认」的特殊标记，
	// 沿用项目原有的 *U* / *P* 写法，老命令无需改动。
	MarkUsers     = "*U*"
	MarkPasswords = "*P*"

	// DefaultRequestBody 最常见的表单登录字段名。
	DefaultRequestBody = "username={user}&password={pass}"

	// DefaultUserAgent 出现在发出的 HTTP 请求头里。
	DefaultUserAgent = APPName + "/" + AppVersionTag
)

// AppVersionTag 是随源码发布的版本标识，仅用于 User-Agent 与 help 文案；
// 真正对外展示的版本号走 constants.EffectiveVersion()。
const AppVersionTag = "1.1.0"

// 环境变量。脚本里免传参的入口，全部以 APPNameEn 为前缀。
const (
	EnvDataDir  = "HUOJIANGQIANG_DATA_DIR"
	EnvVerbose  = "HUOJIANGQIANG_VERBOSE"
	EnvThreads  = "HUOJIANGQIANG_THREADS"
	EnvNoColor  = "NO_COLOR"
	EnvForceClr = "CLICOLOR_FORCE"
)

// 日志配色。关闭颜色时这些值不会被写进输出。
const (
	ColorReset   = "\033[0m"
	ColorBold    = "\033[1m"
	ColorDim     = "\033[90m"
	ColorRed     = "\033[31m"
	ColorGreen   = "\033[32m"
	ColorYellow  = "\033[33m"
	ColorBlue    = "\033[34m"
	ColorMagenta = "\033[35m"
	ColorCyan    = "\033[36m"
	ColorWhite   = "\033[97m"
)
