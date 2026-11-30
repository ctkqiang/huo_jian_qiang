#!/usr/bin/env bash
# 命令行行为冒烟测试：只断言「参数怎么被理解」，不打真实目标。
#
# 用法: ./tests/cli_smoke.sh ./build/huojianqiang
set -uo pipefail

BIN="${1:-./build/huojianqiang}"

if [ ! -x "$BIN" ]; then
  echo "缺少可执行文件: $BIN（先 make build）"
  exit 1
fi

pass=0
fail=0

check() {
  local name="$1"; shift
  local expected_rc="$1"; shift
  local expect_text="$1"; shift

  local output rc
  output="$("$BIN" "$@" 2>&1)"
  rc=$?

  if [ "$rc" -ne "$expected_rc" ]; then
    echo "[FAIL] $name: 退出码 $rc, 期望 $expected_rc"
    echo "----"
    echo "$output" | head -20
    echo "----"
    fail=$((fail + 1))
    return
  fi

  # 期望文本可能以 - 开头（如 --Host），必须用 -- 结束 grep 的选项列表。
  if [ -n "$expect_text" ] && ! printf '%s' "$output" | grep -qF -- "$expect_text"; then
    echo "[FAIL] $name: 输出缺少 [$expect_text]"
    echo "----"
    echo "$output" | head -20
    echo "----"
    fail=$((fail + 1))
    return
  fi

  echo "[ OK ] $name"
  pass=$((pass + 1))
}

echo "== $BIN 冒烟测试 =="

check "help 退出码 0"        0 "用法"        help
check "help 含 --Host"      0 "--Host"      --help
check "version 退出码 0"     0 "平台"        version
check "--version 退出码 0"   0 "平台"        --version
check "缺少 Host 报错"       2 "--Host"      -t 4
check "未知子命令报错"       2 "无法识别"    -Host http://x bogus
check "非法方法报错"         2 "不支持的请求方法" -Host http://x -m PUT
check "gov.cn 被拦下"        2 "gov.cn"      -Host https://example.gov.cn/login
check "非法状态码报错"       2 "状态码不合法" -Host http://x --success-codes 999

echo
echo "通过 $pass · 失败 $fail"
[ "$fail" -eq 0 ]
