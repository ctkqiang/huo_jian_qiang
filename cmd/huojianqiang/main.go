// huojianqiang 是命令行入口。真正的流程在 internal/app，
// 这里保持一行，让两条 go install 路径共用同一份实现。
//
//	go install github.com/ctkqiang/huo_jian_qiang/cmd/huojianqiang@latest
package main

import (
	"os"

	"github.com/ctkqiang/huo_jian_qiang/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:]))
}
