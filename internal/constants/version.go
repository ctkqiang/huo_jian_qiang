package constants

import (
	"runtime/debug"
	"strings"
)

// BuildVersion 供构建时经 -ldflags "-X .../constants.BuildVersion=vX.Y.Z" 注入。
// 留空则回落到 debug.ReadBuildInfo：go install pkg@version 构建的二进制
// 无法注入 ldflags，模块版本只存在于 BuildInfo 中，是唯一可靠的来源。
var BuildVersion = ""

// EffectiveVersion 返回裸版本号，不带前导 v。
//
// 注入值与 BuildInfo 里的模块版本都可能写成 "v1.2.3"（git describe、
// go install @tag 都带 v），展示层统一补前缀，这里只负责归一，
// 否则会出现 "vv1.2.3" 这种串。
func EffectiveVersion() string {
	version := strings.TrimSpace(BuildVersion)
	if version == "" {
		if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
			version = strings.TrimSpace(bi.Main.Version)
		}
	}
	version = strings.TrimPrefix(version, "v")
	if version == "" {
		return "dev"
	}
	return version
}

// DisplayVersion 返回带 v 前缀的展示版本，供日志与帮助文案使用。
// 开发构建没有发布号，保持 "dev" 原样，避免出现 "vdev"。
func DisplayVersion() string {
	version := EffectiveVersion()
	if version == "dev" {
		return "dev"
	}
	return "v" + version
}
