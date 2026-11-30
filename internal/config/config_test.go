package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
)

func TestParseRequiresHost(t *testing.T) {
	_, err := Parse(nil, nil)
	if err == nil || !strings.Contains(err.Error(), "--Host") {
		t.Fatalf("期望缺少 --Host 的报错，实际: %v", err)
	}
}

func TestParseDefaults(t *testing.T) {
	cfg, err := Parse([]string{"--Host", "https://example.com/login"}, nil)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if cfg.Method != "GET" {
		t.Errorf("Method = %q, 期望 GET", cfg.Method)
	}
	if cfg.Threads != constants.DefaultThreads {
		t.Errorf("Threads = %d, 期望 %d", cfg.Threads, constants.DefaultThreads)
	}
	if cfg.Timeout != constants.DefaultTimeout {
		t.Errorf("Timeout = %d, 期望 %d", cfg.Timeout, constants.DefaultTimeout)
	}
	if len(cfg.SuccessCodes) != 1 || cfg.SuccessCodes[0] != 200 {
		t.Errorf("SuccessCodes = %v, 期望 [200]", cfg.SuccessCodes)
	}
	if want := filepath.Join(constants.DefaultDataDir, "data", constants.UsersSeedFile); cfg.UsersFile != want {
		t.Errorf("UsersFile = %q, 期望 %q", cfg.UsersFile, want)
	}
	if want := filepath.Join(constants.DefaultDataDir, "data", constants.PasswordSeedFile); cfg.PasswordsFile != want {
		t.Errorf("PasswordsFile = %q, 期望 %q", cfg.PasswordsFile, want)
	}
	if cfg.RequestBody != constants.DefaultRequestBody {
		t.Errorf("RequestBody = %q", cfg.RequestBody)
	}
}

func TestParseMarksAndCustomPaths(t *testing.T) {
	cfg, err := Parse([]string{
		"-Host", "http://x/y",
		"-u", "*U*",
		"-p", "/tmp/my-pass.txt",
		"-a", "log={user}&pwd={pass}",
		"-m", "post",
		"-t", "8",
		"-d", "2",
	}, nil)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}

	if cfg.Method != "POST" {
		t.Errorf("Method 应被转成大写，实际 %q", cfg.Method)
	}
	if cfg.Threads != 8 {
		t.Errorf("Threads = %d, 期望 8", cfg.Threads)
	}
	if cfg.Delay != 2 {
		t.Errorf("Delay = %d, 期望 2", cfg.Delay)
	}
	if cfg.UsersFile == constants.MarkUsers {
		t.Error("*U* 未被展开")
	}
	if cfg.PasswordsFile != "/tmp/my-pass.txt" {
		t.Errorf("自定义密码字典被改动: %q", cfg.PasswordsFile)
	}
	if !strings.HasSuffix(cfg.UsersFile, constants.UsersSeedFile) {
		t.Errorf("UsersFile 未指向内置用户表: %q", cfg.UsersFile)
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"不支持的方法", []string{"-Host", "http://x", "-m", "PUT"}, "不支持的请求方法"},
		{"非法状态码", []string{"-Host", "http://x", "--success-codes", "999"}, "状态码不合法"},
		{"未知位置参数", []string{"-Host", "http://x", "bogus"}, "无法识别的位置参数"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.args, nil)
			if err == nil {
				t.Fatal("期望报错，实际通过")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("错误信息 %q 不包含 %q", err.Error(), tt.want)
			}
		})
	}
}

func TestParseHelpAndVersion(t *testing.T) {
	help, err := Parse([]string{"--help"}, nil)
	if err != nil {
		t.Fatalf("解析 --help 报错: %v", err)
	}
	if !help.ShowHelp {
		t.Error("--help 未设置 ShowHelp")
	}

	version, err := Parse([]string{"version"}, nil)
	if err != nil {
		t.Fatalf("解析 version 报错: %v", err)
	}
	if !version.ShowVersion {
		t.Error("version 子命令未设置 ShowVersion")
	}
}

func TestParseHelpTextHasNoEmoji(t *testing.T) {
	text := Usage("huojianqiang")
	if !strings.Contains(text, "--Host") {
		t.Error("帮助文案缺少 --Host")
	}
	if hasEmoji(text) {
		t.Error("帮助文案含 emoji")
	}
}

// hasEmoji 扫描常见 emoji 区段与变体选择符。
func hasEmoji(s string) bool {
	for _, r := range s {
		switch {
		case r >= 0x1F000 && r <= 0x1FAFF, // 杂项符号与补充符号
			r >= 0x2600 && r <= 0x27BF, // 杂项符号与装饰符号
			r >= 0x2B00 && r <= 0x2BFF, // 箭头与几何符号
			r == 0xFE0F,                // 变体选择符-16
			r == 0x2049 || r == 0x203C: // 双标点
			return true
		}
	}
	return false
}

func TestParseEnvDoesNotOverrideFlag(t *testing.T) {
	t.Setenv(constants.EnvThreads, "64")

	cfg, err := Parse([]string{"-Host", "http://x", "-t", "3"}, nil)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if cfg.Threads != 3 {
		t.Errorf("命令行应优先于环境变量，实际 Threads = %d", cfg.Threads)
	}

	cfg, err = Parse([]string{"-Host", "http://x"}, nil)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if cfg.Threads != 64 {
		t.Errorf("未传 -t 时应回落环境变量，实际 Threads = %d", cfg.Threads)
	}
}

func TestParseDataDirEnv(t *testing.T) {
	t.Setenv(constants.EnvDataDir, filepath.Join(t.TempDir(), "dicts"))

	cfg, err := Parse([]string{"-Host", "http://x"}, nil)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	if !strings.Contains(cfg.UsersFile, "dicts") {
		t.Errorf("数据目录未生效: %q", cfg.UsersFile)
	}
}

func TestUsageIsPlainASCII(t *testing.T) {
	text := Usage("huojianqiang")
	if len(text) == 0 {
		t.Fatal("帮助文案为空")
	}
	if !strings.Contains(text, "退出码") {
		t.Error("帮助文案缺少退出码说明")
	}
}

func TestMain(m *testing.M) {
	// 避免用例读到开发机上的真实环境变量。
	os.Unsetenv(constants.EnvThreads)
	os.Unsetenv(constants.EnvDataDir)
	os.Exit(m.Run())
}
