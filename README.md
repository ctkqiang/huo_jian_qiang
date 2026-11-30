# 火尖枪 huojianqiang

<p align="center">
  <code>HTTP</code> · <code>MySQL</code> · <code>并发字典测试</code> · Go 1.22+ · 单文件二进制
</p>

<p align="center">
  <a href="https://github.com/ctkqiang/huo_jian_qiang/actions/workflows/ci.yml"><img src="https://github.com/ctkqiang/huo_jian_qiang/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/ctkqiang/huo_jian_qiang/releases"><img src="https://img.shields.io/github/v/release/ctkqiang/huo_jian_qiang?color=red" alt="release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPLv3-blue" alt="license"></a>
</p>

`huojianqiang` 是面向**已授权目标**的登录凭据批量测试工具：给定一个登录接口或 MySQL 服务，
用字典跑一遍用户名 / 密码组合，输出可用凭据。

- **一个二进制**：Windows / macOS / Linux / FreeBSD / Termux 都能直接跑，无 Python、无 root、无 CGO。
- **两条安装路径**：`go install` 一条命令装好，或下 Releases 里的预编译包。
- **判定可配置**：命中状态码、失败标记文本都能指定，不再「200 就算成功」。
- **打不挂目标**：全局限速（不是每线程各限各的）、响应体上限、目标不可达自动熔断。
- **可中断**：Ctrl-C 立即收尾并打印统计，不会留下半截字典（下载走临时文件 + 原子改名）。
- **脚本友好**：退出码区分完成 / 运行错误 / 参数错误，`NO_COLOR` 与非 TTY 自动输出纯文本。

> 仅可用于你**拥有书面授权**的目标。认证尝试会留在目标与防火墙日志里。

---

## 法律风险与免责声明（务必阅读）

```
【深求科技教育用途软件使用免责声明与法律风险声明】

一、法律依据：

本软件适用下列中华人民共和国法律法规及司法解释，用户必须全面遵守：

1. 《中华人民共和国网络安全法》（2017 年 6 月 1 日实施）
2. 《中华人民共和国刑法》（2015 年修订，2020 年修订版）
3. 《个人信息保护法》（2021 年 11 月 1 日起施行）
4. 《计算机信息网络国际联网安全保护管理办法》（工信部令第 36 号，2000 年）
5. 《网络安全等级保护条例》（2019 年 9 月 1 日起施行）
6. 最高人民法院《审理危害计算机信息系统安全刑事案件具体应用法律若干问题的解释》（法释〔2011〕7 号）

二、用户责任与行为规范：

1. 用户仅限将本软件用于合法的教育研究、技术学习及环境测试，严禁用于任何非法入侵、破坏、数据窃取、恶意攻击等违法犯罪行为。
2. 违反《刑法》第二百八十五条——非法侵入计算机信息系统的，处三年以下有期徒刑或者拘役，并处或者单处罚金；情节严重的，处三年以上七年以下有期徒刑。
3. 违反《刑法》第二百八十六条——制作、传播计算机病毒等破坏性程序，处三年以下有期徒刑、拘役或者罚金；情节严重的，处三年以上七年以下有期徒刑。
4. 违反《刑法》第二百八十七条——非法获取、出售或者提供个人信息，情节严重者可判处五年以下有期徒刑或拘役，并处罚金；情节特别严重的，处五年以上有期徒刑。
5. 违反《个人信息保护法》第六十七条，未采取必要措施导致个人信息泄露，视情节严重，最高可处以 500 万元人民币罚款。
6. 违反《网络安全法》第四十一条规定，擅自提供网络产品、服务存在安全隐患，责任单位依法承担法律责任。

三、免责声明：

1. 本软件仅供合法教育、技术研究及测试使用，开发者不承担任何因用户使用本软件导致的直接或间接损失，包括但不限于数据丢失、系统损坏、经济损失及法律责任。
2. 用户使用本软件即视为已充分理解本声明及法律风险，自愿承担所有责任。
3. 使用本软件请确保已获得目标系统的合法授权，严禁对无授权系统进行任何形式的攻击或测试。

四、风险提示：

1. 网络安全系全社会共同责任，任何非法攻击行为不仅违背法律，更破坏互联网生态环境。
2. 任何违法行为一经发现，将依法追究刑事责任，警方和司法机关可通过技术手段追踪定位违法者。
3. 任何软件滥用后果自负，开发者保留追究相关侵权责任的权利。

五、争议解决：

因使用本软件发生的任何争议，均适用中华人民共和国法律，由软件开发者所在地人民法院管辖。

六、特别声明：

请用户务必慎重下载及使用网络软件，避免因轻率行为导致不可挽回的法律后果。

网络安全不是儿戏，技术学习需守规矩，愿你我共同维护绿色互联网环境。
```

工具内置一条硬护栏：`--Host` 指向 `.gov.cn` 时直接拒绝执行并退出（退出码 2）。
护栏不是授权证明，授权仍需你自己确认。

---

## 安装

### go install（推荐）

```bash
# 推荐：二进制名 huojianqiang
go install github.com/ctkqiang/huo_jian_qiang/cmd/huojianqiang@latest
huojianqiang version

# 根包安装：二进制名 huo_jian_qiang
go install github.com/ctkqiang/huo_jian_qiang@latest
huo_jian_qiang version
```

装指定版本或从源码目录：

```bash
go install github.com/ctkqiang/huo_jian_qiang/cmd/huojianqiang@v1.1.0
go install ./...     # 在仓库根目录，两个入口一起装
```

两条路径都指向同一份实现，差别只有二进制名：`huojianqiang` 与 `huo_jian_qiang`。
本文余下的命令统一用 `huojianqiang`，用根包安装的把它替换成 `huo_jian_qiang` 即可。

`go install` 会把二进制放到 `$(go env GOPATH)/bin`，确认该目录在 `PATH` 里即可。

### 预编译二进制

到 [Releases](https://github.com/ctkqiang/huo_jian_qiang/releases) 下载对应平台的包，
解压后把 `huojianqiang` 放进 `PATH`：

| 平台 | 资产名示例 |
| --- | --- |
| macOS (Apple Silicon) | `huojianqiang_1.1.0_darwin_arm64.tar.gz` |
| macOS (Intel) | `huojianqiang_1.1.0_darwin_amd64.tar.gz` |
| Linux x86_64 | `huojianqiang_1.1.0_linux_amd64.tar.gz` |
| Linux ARM64 | `huojianqiang_1.1.0_linux_arm64.tar.gz` |
| Windows | `huojianqiang_1.1.0_windows_amd64.zip` |
| Termux / Android | `huojianqiang_1.1.0_android_arm64.tar.gz` |

每个版本附带 `huojianqiang_<版本>_checksums.txt`，下载后可自行校验：

```bash
sha256sum -c huojianqiang_1.1.0_checksums.txt
```

### Termux（Android）

```bash
pkg update && pkg install golang
go install github.com/ctkqiang/huo_jian_qiang/cmd/huojianqiang@latest
huojianqiang version
```

或者直接拿发布包里的 `android_arm64` 资产：

```bash
pkg install wget
wget https://github.com/ctkqiang/huo_jian_qiang/releases/download/v1.1.0/huojianqiang_1.1.0_android_arm64.tar.gz
tar -xzf huojianqiang_1.1.0_android_arm64.tar.gz
chmod +x huojianqiang
mv huojianqiang $PREFIX/bin/
```

从源码构建 Termux 产物（在 Termux 内或任意主机上交叉编译都行）：

```bash
make termux          # 产出 build/huojianqiang-termux-arm64
make install-termux  # 直接装到 $PREFIX/bin
```

Termux 说明：

- 全程 `CGO_ENABLED=0`，纯 Go 静态构建，不需要 clang / 也 不需要 root。
- 字典默认落在当前目录的 `downloads/`，想放到共享存储：
  `export HUOJIANGQIANG_DATA_DIR=~/storage/shared/huojianqiang`（先 `termux-setup-storage`）。
- Termux 默认镜像不带 `ping`，本工具不做 ICMP 探测，不受影响。

### 从源码构建

```bash
git clone https://github.com/ctkqiang/huo_jian_qiang
cd huo_jian_qiang
make build            # build/huojianqiang
make install          # 安装到 GOPATH/bin（二进制名 huojianqiang）
make cross-build      # 9 个目标，含 android/arm64
```

---

## 快速开始

```bash
# WordPress 登录
huojianqiang --Host https://example.com/wp-login.php \
  -m POST \
  -a "log={user}&pwd={pass}&wp-submit=Login" \
  -t 10 -d 1

# 通用表单（模板与并发走默认值）
huojianqiang --Host https://example.com/api/login

# MySQL
huojianqiang --Host mysql://127.0.0.1:3306 -t 5 -d 1
```

第一次运行会自动准备字典：

- `<data-dir>/data/users.txt` —— 内置 100 个常见用户名，已存在则不覆盖；
- `<data-dir>/data/rockyou.txt` —— 按需下载，已存在则跳过（`--refresh-wordlist` 强制重下）。

`data-dir` 默认是当前目录下的 `downloads/`，可用 `--data-dir` 或环境变量
`HUOJIANGQIANG_DATA_DIR` 改。

执行流程：

```
┌──────────────────────────────────────────────────────────────┐
│ 火尖枪 HUOJIANGQIANG                                         │
│ 授权范围内的登录凭据批量测试工具                             │
│ 版本                                                  v1.1.0 │
└──────────────────────────────────────────────────────────────┘

运行参数 ───────────────────────────────────────────────────────
  目标地址   https://example.com/wp-login.php
  用户字典   downloads/data/users.txt
  密码字典   downloads/data/rockyou.txt
  请求模板   log={user}&pwd={pass}&wp-submit=Login
  请求方法   POST
  并发/间隔  10 线程 · 1 秒
  超时       30 秒
  命中状态码 200
  结果输出   仅日志
────────────────────────────────────────────────────────────────

21:03:11 目标类型: HTTP · 方法 POST · 并发 10 · 间隔 1 秒 · 超时 30 秒
21:03:11 测试矩阵: 5 用户 × 96099 密码 = 480495 次尝试
[进度] ███░░░░░░░░░░░░░░░░░░░ 4810/480495 (1.0%) · 命中 0 · 481.0 次/秒 · 剩余 16m29s
21:05:47 [重点] [命中] admin:password · 状态码 200 · 长度 3160 · 耗时 112ms

收尾统计 ───────────────────────────────────────────────────────
  尝试       480495/480495 (100.0%)
  命中       1
  失败       480494
  错误       0
  耗时       8m52s
  速率       907.1 次/秒
────────────────────────────────────────────────────────────────
21:12:03 [重点] 共找到 1 组可用凭据
```

说明：

- 交互终端打印带框 banner 与原地刷新的进度行（含进度条和预计剩余时间）；
- 输出被重定向到文件 / 管道时自动去掉 banner、进度条与颜色，只留纯文本，
  方便 `grep` 与留档；
- 配置块、收尾块用中日韩字符宽度对齐，中文标签和英文字段不会错位。

---

## 参数说明

| 参数 | 类型 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `--Host`, `-H` | string | 必填 | 目标地址，见下表 |
| `-u` | string | `*U*` | 用户字典，`*U*` = 内置默认 |
| `-p` | string | `*P*` | 密码字典，`*P*` = 自动下载 rockyou |
| `--data-dir` | string | `downloads` | 字典根目录（env: `HUOJIANGQIANG_DATA_DIR`） |
| `--no-download` | bool | false | 禁止联网下载字典，缺失时报错退出 |
| `--refresh-wordlist` | bool | false | 强制重新下载密码字典 |
| `-a` | string | `username={user}&password={pass}` | 请求体模板，支持 `{user}` `{pass}` |
| `-m` | string | `GET` | HTTP 方法 `GET` / `POST`（MySQL 模式忽略） |
| `-d` | int | `0` | **全局**请求间隔（秒），所有线程共享 |
| `-t` | int | `1` | 并发数（env: `HUOJIANGQIANG_THREADS`） |
| `--timeout` | int | `30` | 单次请求超时（秒） |
| `--success-codes` | string | `200` | 判定为命中的状态码，逗号分隔 |
| `--fail-marker` | string | 空 | 响应包含该文本时判为失败，**优先于状态码** |
| `--out` | string | 空 | 命中凭据追加写入的文件（权限 0600） |
| `-v`, `-verbose` | bool | false | 打开解释性输出，逐条打印判定结果 |
| `--progress` | bool | TTY | 强制打开进度行 |
| `--no-progress` | bool | false | 关闭进度行 |
| `--version` | bool | false | 打印版本后退出 |
| `--help`, `-h` | bool | false | 打印帮助 |

### 目标地址写法

| 写法 | 含义 |
| --- | --- |
| `http://127.0.0.1/login.php` | Web 登录表单 / API |
| `https://example.com:8443/admin` | 带端口与路径 |
| `example.com/wp-login.php` | 缺省 scheme 按 `http` 处理 |
| `mysql://127.0.0.1:3306` | MySQL 服务 |
| `mysql://db.example.com:3307/appdb` | 指定端口与库名 |
| `mysql://root:secret@tcp(h:3306)/app` | go-sql-driver DSN 写法 |

DSN 里内嵌的 `user:pass` 会作为**第一组候选**追加进字典，方便先验证一组已知凭证。

### 请求体模板示例

```bash
# WordPress
-a "log={user}&pwd={pass}&wp-submit=Login"

# 通用表单
-a "username={user}&password={pass}&submit=Login"

# JSON 载荷（以 { 或 [ 开头即按 JSON 处理，不做百分号编码）
-a '{"username":"{user}","password":"{pass}"}'
```

编码规则：`GET` 查询串与表单体会对 `{user}` `{pass}` 做百分号编码，
所以密码里的 `&` `=` 不会打散字段结构；JSON 载荷保持原样，避免引号被转义成 `%22`。

### 判定规则

1. 响应体包含 `--fail-marker` 文本 → **失败**（登录页常用 200 + 「用户名或密码错误」）；
2. 否则状态码落在 `--success-codes` 里 → **命中**；
3. 状态码 429 → 计入限流并提示增大 `-d` / 减小 `-t`；
4. 其余 → 失败。

### 退出码

| 码 | 含义 |
| --- | --- |
| 0 | 运行完成 |
| 1 | 运行期错误（字典缺失、目标不可达、参数之外的失败） |
| 2 | 参数错误（含 `.gov.cn` 护栏拦截） |
| 130 | 用户 Ctrl-C 中止 |

---

## MySQL 模式

```bash
huojianqiang --Host "mysql://127.0.0.1:3306" -u "*U*" -p "*P*" -d 1 -t 5
huojianqiang --Host "mysql://root:secret@tcp(192.168.1.10:3306)/app" -t 8
```

- 判定只看**握手是否通过**：`PingContext` 成功即为有效凭据；
- 认证被拒（1045 / 1044）→ 计入失败继续换；
- 网络层问题（拒绝连接 / 超时 / 2003 / 2013）→ 计入错误，连续 3 次即熔断中止，
  不会把 96k 个密码对着一个关掉的端口打完；
- 连接串由驱动的 `FormatDSN` 生成，凭证里的 `@` `:` `/` 不会拼出错误的 DSN。

注意：

- 仅在**测试或隔离环境**上跑，避免对生产库造成连接压力；
- 合理设置 `-d` 与 `-t`，MySQL 默认 `max_connections` 并不高；
- 连接串含凭证，不要写进版本库或贴到公开场合。

---

## 输出与日志

- `[重点]` 高亮行 = 命中，方便 `grep`；
- `[警告]` = 限流、可恢复的请求失败；
- `[错误]` = 需要人工关注的问题（目标不可达、字典缺失）；
- 配置块 / 收尾块不带时间戳与级别前缀，值列按显示宽度对齐，扫一眼就能核对；
- 进度行每 10 秒刷新一次：交互终端原地更新并带进度条与预计剩余时间，
  非交互输出退化成普通信息行，`--progress` / `--no-progress` 可覆盖。

颜色与终端：

- 非 TTY（管道 / 重定向）自动去色，拿到的是纯文本；
- `NO_COLOR=1` 关闭颜色；
- `CLICOLOR_FORCE=1` 或 `FORCE_COLOR=1` 强制上色（`| less -R`、截图留档）。

---

## 工作方式

### 并发与限速

- **worker 池**：`-t` 个 worker 从任务队列取活，不会为 48 万个组合各开一个 goroutine；
- **全局令牌**：`-d` 是全局限速，不是每个线程各限各的。
  `-t 10 -d 1` 表示**每秒总共 1 次**请求；想要每秒 10 次就用 `-t 10 -d 0`。
  限速的目的是不把目标打挂，所以必须是全局口径。

### 熔断

HTTP 连续 5 次、MySQL 连续 3 次失败且**从未收到过任何响应**时判定目标不可达并中止，
避免对一个没开端口的目标白跑一整轮字典。

### 字典落地

下载走「临时文件 + `rename`」原子落盘，中途失败不会留下半截字典；
已存在的字典不会被覆盖，用户自定义的 `users.txt` 永远安全。

### 响应体上限

单次响应最多读 8 MiB，超出标记为截断。96k 次请求 × 无上限响应是内存耗尽的经典组合。

---

## 跨平台

| 平台 | 二进制 | 备注 |
| --- | --- | --- |
| macOS | `darwin/amd64`, `darwin/arm64` | ioctl 取终端宽度与 TTY 判定 |
| Linux | `linux/amd64`, `linux/arm64`, `linux/armv7` | 含 WSL |
| Windows | `windows/amd64`, `windows/arm64` | `GetConsoleMode` 判定 TTY |
| Termux / Android | `android/arm64` | 无 ping 也能跑 |
| FreeBSD | `freebsd/amd64` | 纯 Go 静态构建 |

全部目标 `CGO_ENABLED=0`，产物是静态单文件。

---

## 开发

```bash
make help            # 打印帮助
make build           # build/huojianqiang
make install         # go install 到 GOPATH/bin
make test            # go test ./...
make test-race       # 带 race 检测
make cover           # 覆盖率
make vet             # go vet ./...
make check           # gofmt 检查
make lint            # check + test + vet + cross-build
make cross-build     # 9 个目标（含 android/arm64）
make termux          # Termux 产物
make smoke           # 命令行行为冒烟
make release-dry-run # 发版前完整自检
make run ARGS="--Host http://127.0.0.1/login -m POST"
```

测试覆盖：目标地址解析（HTTP / MySQL / DSN 三种写法）、参数解析与环境变量优先级、
字典下载与原子落盘、HTTP 请求与编码、命中判定（状态码 + 失败标记）、
worker 池与熔断、MySQL DSN 往返与错误分类、`.gov.cn` 护栏。
`tests/cli_smoke.sh` 覆盖参数校验的端到端退出码。

### 目录结构

```
huo_jian_qiang/
├── main.go                     # go install <module> 的入口
├── cmd/huojianqiang/main.go    # go install <module>/cmd/huojianqiang 的入口
├── internal/
│   ├── app/                    # 运行流程编排（两个 main 共用）
│   ├── config/                 # flag 解析、校验、帮助文案
│   ├── constants/              # 版本注入、默认值、调色板
│   ├── target/                 # --Host 解析（HTTP / MySQL / DSN）
│   ├── runner/                 # worker 池、全局限速、统计、熔断
│   ├── httpclient/             # 请求发送、编码、响应上限
│   ├── mysql/                  # 握手认证、DSN 构造、错误分类
│   ├── download/               # 字典下载与用户表生成（原子落盘）
│   ├── warning/                # .gov.cn 合规护栏
│   ├── ui/                     # 显示宽度计算、进度条、对齐与截断
│   └── logger/                 # 分级日志、NO_COLOR、TTY 探测
├── tests/cli_smoke.sh          # 命令行行为冒烟
├── .github/workflows/          # CI、Release、main 自动打标
└── makefile
```

---

## 发布流程

- `main` 有提交 → `tag.yml` 计算下一个次版本（`v0.1.0` 起步，`v1.0.1` → `v1.1.0`），
  打 tag 并调起 `release.yml`。提交信息带 `[skip release]` 可跳过；
- 也可手工 `git push origin v1.1.0`，或在 Actions 页面 `workflow_dispatch` 指定 tag；
- `release.yml` 为 9 个目标构建静态二进制，打包为 `tar.gz` / `zip`，生成
  `huojianqiang_<版本>_checksums.txt`，然后创建 GitHub Release。

---

<div align="center">

<h2>支持</h2>

<p>如果本项目对你有帮助，欢迎请我喝杯咖啡</p>

<br/>

<strong>微信扫码捐赠</strong><br/><br/>
<img src="https://raw.gitcode.com/ctkqiang_sr/ctkqiang_sr/raw/main/mm_reward_qrcode_1778988737577.png"
     alt="微信扫码捐赠"
     width="240"
     style="border-radius: 12px; box-shadow: 0 4px 12px rgba(0,0,0,0.15);" />

<br/><br/>

<a href="https://ko-fi.com/F1F5VCZJU"><img src="https://img.shields.io/badge/Ko--fi-买杯咖啡-FF5E5B?style=flat-square&logo=ko-fi&logoColor=white" alt="Ko-fi"></a>
<a href="https://www.paypal.com/paypalme/ctkqiang"><img src="https://img.shields.io/badge/PayPal-安全支付-00457C?style=flat-square&logo=paypal&logoColor=white" alt="PayPal"></a>

---

### 开发者社交图谱

<a href="https://github.com/ctkqiang"><img src="https://img.shields.io/badge/GitHub-开源仓库-181717?style=for-the-badge&logo=github" alt="GitHub"></a>
<a href="https://stackoverflow.com/users/10758321/%e9%92%9f%e6%99%ba%e5%bc%ba"><img src="https://img.shields.io/badge/Stack_Overflow-技术问答-F58025?style=for-the-badge&logo=stackoverflow" alt="Stack Overflow"></a>
<a href="https://www.linkedin.com/in/ctkqiang/"><img src="https://img.shields.io/badge/LinkedIn-职业网络-0A66C2?style=for-the-badge&logo=linkedin" alt="LinkedIn"></a>

---

致极客与未来的你

> "世界由代码驱动，安全靠你我守护。"

> **技术本无善恶，使用才有底线。**
> 愿你在这个开源项目中，找到属于自己的价值与乐趣。

---

## License

GPLv3 — 见 [LICENSE](LICENSE)。
