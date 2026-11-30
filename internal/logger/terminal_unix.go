//go:build !windows

package logger

import (
	"os"
	"syscall"
	"unsafe"
)

// isTerminal 在类 Unix 平台用 ioctl(TIOCGWINSZ) 判定。
//
// 用 ioctl 而不是「是不是字符设备」：/dev/null、被重定向到的伪终端、
// 日志文件都是字符设备或普通文件，只有真正挂在会话上的 tty 才会
// 成功返回窗口尺寸。Termux 同样走这条路径（GOOS=android 属于 !windows）。
func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	var dimensions [4]uint16
	_, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		f.Fd(),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&dimensions)),
		0, 0, 0,
	)
	return errno == 0
}

// TerminalWidth 返回当前终端列数，取不到（非 TTY）返回 0。
// 供排版层决定横线长度与进度条宽度。
func TerminalWidth() int {
	var dimensions [4]uint16
	_, _, errno := syscall.Syscall6(
		syscall.SYS_IOCTL,
		os.Stdout.Fd(),
		uintptr(syscall.TIOCGWINSZ),
		uintptr(unsafe.Pointer(&dimensions)),
		0, 0, 0,
	)
	if errno != 0 {
		return 0
	}
	return int(dimensions[1])
}
