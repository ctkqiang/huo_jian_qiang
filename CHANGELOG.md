# Changelog

本项目遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [1.1.0] - 未发布

面向生产可用性的重构版本：模块路径、目录结构、并发模型、判定逻辑与发布流水线全部对齐 PwnCamera 的约定。

### 新增

- 模块路径改为 `github.com/ctkqiang/huo_jian_qiang`，根目录 `main.go` 与 `cmd/huojianqiang/main.go` 双入口，`go install <module>[@tag]` 与 `go install <module>/cmd/huojianqiang` 均可用。
- `internal/constants` 注入 `BuildVersion`（ldflags），`EffectiveVersion()` 在缺省时回落 `debug.BuildInfo`。
- `internal/target` 统一解析 `--Host`：`http://`、`https://`、缺省 scheme、`mysql://` 简化写法与 go-sql-driver DSN 写法。
- `internal/runner` worker 池 + 全局限速 + 原子统计 + 进度行；HTTP 与 MySQL 两条路径共用同一套调度。
- `--success-codes` 指定命中状态码，`--fail-marker` 指定失败标记文本（优先于状态码）。
- `--out` 把命中凭据追加写入文件（权限 0600）。
- `--data-dir` 与 `HUOJIANGQIANG_DATA_DIR` 指定字典根目录；`--no-download` 禁止联网下载；`--refresh-wordlist` 强制重下密码字典。
- `--progress` / `--no-progress` 覆盖进度行开关（默认跟随 TTY）。
- 命令行排版升级：带框 banner、按显示宽度对齐的配置块与收尾统计块、
  原地刷新的进度条（含预计剩余时间），`internal/ui` 负责中日韩字符宽度计算。
- `-v` / `--verbose` 解释性输出。
- `version` / `help` 子命令，退出码 0 / 1 / 2 / 130 语义固定。
- makefile：`build` `install` `termux` `install-termux` `cross-build` `test` `test-race` `cover` `vet` `check` `lint` `smoke` `release-dry-run`。
- GitHub Actions：`ci.yml`（三平台测试 + 冒烟 + 交叉编译）、`release.yml`（9 目标打包 + sha256 校验）、`tag.yml`（main 自动打标触发发布）。
- 测试覆盖目标解析、参数解析与环境变量优先级、字典下载与原子落盘、HTTP 请求与编码、命中判定、熔断、MySQL DSN 往返与错误分类、`.gov.cn` 护栏。

### 修复

- MySQL 模式把完整 DSN 当作主机名传给连接函数，导致永远连不上：改为 `target.Parse` 解析后用驱动的 `FormatDSN` 重建连接串。
- `DownloadFile` 在非 200 响应下返回 `nil` 错误，404 页面会被当成字典读进内存。
- GET 模式逐字段拼接 `?a=` 形式的 URL，且在请求前做无意义的 DNS 解析。
- 判定只看状态码：登录页常用 200 + 「用户名或密码错误」，现在 `--fail-marker` 优先。
- `warning.DisplayWarning` 被重复调用两次。
- 密码字典每次运行都重新下载；`users.txt` 每次运行都被覆盖，用户自定义列表会丢失。
- `USE db; SELECT 1` 多语句在单次握手里不合法。
- `case 200: case 201:` 的隐式 fallthrough。

### 变更

- `-d` 从「每线程间隔」改为**全局**请求间隔：`-t 10 -d 1` 表示每秒总共 1 次请求。
- 删除 `internal/constant`（改为 `internal/constants`）、`internal/http`（改为 `internal/httpclient`，避免遮蔽 `net/http`）、`pkg/`、`test/`、`cmd/cli.go`。
- 移除 `golang.org/x/term` 依赖，改用自带的 ioctl / `GetConsoleMode` 做 TTY 探测，唯一运行依赖为 `github.com/go-sql-driver/mysql`。
- 日志颜色默认跟随 TTY，`NO_COLOR` 与非管道输出自动去色。

## [1.0.0] - 2026-11-30

初始版本：HTTP / MySQL 字典测试，命令行参数驱动。
