// 根包入口：让下面的安装路径也能直接得到 huo_jian_qiang 二进制——
//
//	go install github.com/ctkqiang/huo_jian_qiang@latest
//
// 与 cmd/huojianqiang 共用 internal/app 的流程实现。
package main

import (
	"os"

	"github.com/ctkqiang/huo_jian_qiang/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:]))
}
