// Package mysql 实现 MySQL 凭据尝试。
//
// 认证判定只看「握手是否通过」：PingContext 成功即为有效凭据。
// 网络层错误（拒绝连接、超时、路由不可达）单独归类，runner 据此决定
// 是继续换密码还是直接中止——目标 3306 没开时，把 96k 个密码打完
// 只会白等一整轮。
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// Config 单次连接尝试的参数。
type Config struct {
	Host     string        // 主机名或 IP
	Port     int           // 端口，默认 3306
	Database string        // 数据库名，可为空
	Timeout  time.Duration // 连接超时，默认 5s
}

// Address 返回 host:port，供日志与提示使用。
func (c Config) Address() string {
	port := c.Port
	if port == 0 {
		port = 3306
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

// ConnectionResult 单次尝试的结果，供批量接口与测试使用。
type ConnectionResult struct {
	Success   bool
	User      string
	Password  string
	Host      string
	Error     error
	AuthError bool
}

// AttemptConnect 使用给定凭证连接 MySQL，返回是否认证成功。
func AttemptConnect(user, password, host string) (bool, error) {
	return AttemptConnectWithConfig(user, password, Config{Host: host, Port: 3306, Timeout: 5 * time.Second})
}

// AttemptConnectWithConfig 按配置尝试连接。
//
// 返回 (true, nil)  = 凭证有效
// 返回 (false, nil) = 凭证无效（认证被拒）
// 返回 (false, err) = 环境问题（网络不通、超时、参数非法）
func AttemptConnectWithConfig(user, password string, cfg Config) (bool, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return false, errors.New("MySQL 主机地址为空")
	}
	if cfg.Port == 0 {
		cfg.Port = 3306
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}

	db, err := sql.Open("mysql", buildDSN(user, password, cfg))
	if err != nil {
		return false, fmt.Errorf("构造连接串失败: %w", err)
	}
	defer db.Close()

	// 每次尝试只允许一条连接，池子里不留尸体。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(0)
	db.SetConnMaxLifetime(cfg.Timeout)

	ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		if isAuthError(err) {
			return false, nil
		}
		if isUnknownDatabase(err) && cfg.Database != "" {
			// 库不存在说明认证已经通过，只是 DBName 写错了。
			return true, nil
		}
		return false, fmt.Errorf("连接失败: %w", err)
	}

	return true, nil
}

// AttemptConnectBatch 顺序尝试多组凭证，返回第一组成功的。
func AttemptConnectBatch(cfg Config, credentials []ConnectionResult) (ConnectionResult, error) {
	var lastErr error
	for _, cred := range credentials {
		success, err := AttemptConnectWithConfig(cred.User, cred.Password, cfg)
		result := ConnectionResult{
			Success:  success,
			User:     cred.User,
			Password: cred.Password,
			Host:     cfg.Host,
			Error:    err,
		}
		if success {
			return result, nil
		}
		if err != nil {
			lastErr = err
			// 环境问题对所有凭证都一样，继续试没有意义。
			if IsConnectionError(err) {
				return result, err
			}
			continue
		}
		result.AuthError = true
	}
	if lastErr != nil {
		return ConnectionResult{Success: false, Host: cfg.Host}, fmt.Errorf("所有凭证都失败: %w", lastErr)
	}
	return ConnectionResult{Success: false, Host: cfg.Host}, errors.New("所有凭证都失败")
}

// buildDSN 用驱动自带的 Config 拼连接串。
//
// 不手写字符串：DSN 里的 user / password 含 : @ / 等字符时必须转义，
// go-sql-driver 的 FormatDSN 负责这件事，手拼必然在某天炸掉。
func buildDSN(user, password string, cfg Config) string {
	mc := &mysql.Config{
		User:         user,
		Passwd:       password,
		Net:          "tcp",
		Addr:         net.JoinHostPort(cfg.Host, strconv.Itoa(dsnPort(cfg))),
		DBName:       cfg.Database,
		Timeout:      cfg.Timeout,
		ReadTimeout:  cfg.Timeout,
		WriteTimeout: cfg.Timeout,
		ParseTime:    true,
		Params:       map[string]string{"charset": "utf8mb4"},
	}
	return mc.FormatDSN()
}

// dsnPort 返回生效端口。
func dsnPort(cfg Config) int {
	if cfg.Port == 0 {
		return 3306
	}
	return cfg.Port
}

// isAuthError 判断是否为认证被拒。
func isAuthError(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		// 1045 Access denied, 1044 access to database denied
		return mysqlErr.Number == 1045 || mysqlErr.Number == 1044
	}

	text := strings.ToLower(err.Error())
	for _, keyword := range []string{
		"access denied",
		"invalid credentials",
		"authentication",
		"wrong password",
		"no such user",
		"error 1045",
	} {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}

// isUnknownDatabase 判断是否为「认证通过但库不存在」。
func isUnknownDatabase(err error) bool {
	if err == nil {
		return false
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1049 {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "unknown database")
}

// IsConnectionError 判断是否为网络层问题（与凭证无关）。
func IsConnectionError(err error) bool {
	if err == nil {
		return false
	}
	text := strings.ToLower(err.Error())
	for _, keyword := range []string{
		"connection refused",
		"connection timed out",
		"no route to host",
		"network is unreachable",
		"i/o timeout",
		"dial tcp",
		"lookup ",
		"server has gone away",
		"error 2003",
		"error 2005",
		"error 2013",
	} {
		if strings.Contains(text, keyword) {
			return true
		}
	}
	return false
}
