// Package download 负责字典文件的落地：按需下载密码字典、生成内置用户名表。
//
// 三条硬约束：
//  1. 已存在且非 refresh 时不重复下载（96k 行的字典不该每次开跑都拉一遍）；
//  2. 下载走「临时文件 + rename」原子落盘，中途失败不会留下半截字典；
//  3. 状态码非 200 必须报错——旧实现在这里返回了 nil，404 页面会被
//     当成字典读进内存，后续所有判定都是垃圾。
package download

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ctkqiang/huo_jian_qiang/internal/constants"
	"github.com/ctkqiang/huo_jian_qiang/internal/logger"
)

// UserSeed 是内置的常见用户名种子表，顺序即写入顺序。
var UserSeed = []string{
	"admin", "administrator", "root", "user", "test",
	"guest", "demo", "oracle", "postgres", "mysql",
	"web", "www", "ftp", "mail", "service",
	"system", "support", "manager", "operator", "monitor",
	"backup", "agent", "client", "server", "node",
	"master", "primary", "secondary", "replica", "proxy",
	"gateway", "firewall", "router", "switch", "access",
	"auth", "login", "account", "profile", "dev",
	"developer", "deploy", "release", "build", "jenkins",
	"ansible", "docker", "kubernetes", "app", "api",
	"frontend", "backend", "db", "database", "cache",
	"redis", "mongo", "elastic", "search", "security",
	"vault", "key", "token", "oauth", "sso",
	"ldap", "domain", "temp", "default", "pi",
	"ubuntu", "debian", "centos", "ec2-user", "azureuser",
	"testuser", "user1", "user2", "user3", "www-data",
	"nobody", "daemon", "git", "jenkins-admin", "tomcat",
	"wp", "wordpress", "drupal", "joomla", "nginx",
	"apache", "deploybot", "billing", "sales", "hr",
	"office", "info", "contact", "helpdesk", "sysadmin",
}

// Downloader 把远程字典落到本地数据目录。
type Downloader struct {
	DataDir string
	Client  *http.Client
}

// New 创建下载器。dataDir 为空时回落到内置默认目录。
func New(dataDir string) *Downloader {
	if strings.TrimSpace(dataDir) == "" {
		dataDir = constants.DefaultDataDir
	}
	return &Downloader{
		DataDir: dataDir,
		Client:  &http.Client{Timeout: 5 * time.Minute},
	}
}

// PasswordDownloader 保留的历史入口，语义与 New 一致。
func PasswordDownloader(dataDir string) *Downloader { return New(dataDir) }

// DataFile 返回 <dataDir>/data/<name> 的绝对化路径（相对路径按原样拼接）。
func (d *Downloader) DataFile(name string) string {
	return filepath.Join(d.DataDir, "data", name)
}

// DownloadFile 把 url 下载到 <dataDir>/data/<basename>，返回落盘路径。
func (d *Downloader) DownloadFile(url string) (string, error) {
	return d.downloadTo(url, d.DataFile(remoteName(url)))
}

// EnsureWordlist 保证密码字典存在：缺失时下载，已存在且 refresh 为真时重下。
func (d *Downloader) EnsureWordlist(url, dest string, refresh bool) (string, error) {
	if !refresh {
		if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
			return dest, nil
		}
	}
	return d.downloadTo(url, dest)
}

// EnsureUsersFile 保证用户名表存在，已存在则不动（用户的自定义列表不被覆盖）。
func (d *Downloader) EnsureUsersFile(dest string) (string, error) {
	if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
		return dest, nil
	}
	if err := WriteUsersFile(dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (d *Downloader) downloadTo(url, dest string) (string, error) {
	if strings.TrimSpace(url) == "" {
		return "", fmt.Errorf("下载地址为空")
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("创建目录失败: %w", err)
	}

	client := d.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("构建下载请求失败: %w", err)
	}
	req.Header.Set("User-Agent", constants.DefaultUserAgent)

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("下载失败: %s 返回 %s", url, resp.Status)
	}

	// 先写临时文件再 rename，避免中断时留下半截字典。
	tmp, err := os.CreateTemp(filepath.Dir(dest), filepath.Base(dest)+".part-*")
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()

	written, err := io.Copy(tmp, resp.Body)
	closeErr := tmp.Close()
	if err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("写入字典失败: %w", err)
	}
	if closeErr != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("关闭临时文件失败: %w", closeErr)
	}
	if written == 0 {
		os.Remove(tmpName)
		return "", fmt.Errorf("下载失败: %s 返回了空文件", url)
	}

	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("落盘失败: %w", err)
	}

	logger.Infof("已下载字典: %s (%d 字节)", dest, written)
	return dest, nil
}

// WriteUsersFile 写入内置用户名表（覆盖）。
func WriteUsersFile(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("用户名表路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".part-*")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()

	for _, user := range UserSeed {
		if _, err := tmp.WriteString(user + "\n"); err != nil {
			tmp.Close()
			os.Remove(tmpName)
			return fmt.Errorf("写入用户名失败: %w", err)
		}
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("设置权限失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("落盘失败: %w", err)
	}

	logger.Infof("已生成用户字典: %s (%d 个用户)", path, len(UserSeed))
	return nil
}

// CreateUsersTxt 保留的历史入口：在 dir 下生成 <dir>/downloads/data/users.txt。
// 新代码请直接用 EnsureUsersFile / WriteUsersFile 传明确路径。
func CreateUsersTxt(dir string) error {
	path := filepath.Join(dir, constants.DefaultDataDir, "data", constants.UsersSeedFile)
	return WriteUsersFile(path)
}

// remoteName 从 URL 推导本地文件名，非 .txt 后缀自动补上。
func remoteName(url string) string {
	cleaned := strings.SplitN(url, "?", 2)[0]
	name := filepath.Base(cleaned)
	if name == "." || name == "/" || name == "" {
		name = constants.PasswordSeedFile
	}
	if !strings.HasSuffix(strings.ToLower(name), ".txt") {
		name += ".txt"
	}
	return name
}
