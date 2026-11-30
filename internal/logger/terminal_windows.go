//go:build windows

package logger

import (
	"os"
	"syscall"
	"unsafe"
)

// isTerminal 在 Windows 上用 GetConsoleMode 判定。
//
// 标准库没有暴露这个能力，又不想为它引入 golang.org/x/sys，
// 所以直接调 kernel32：句柄不是控制台时 GetConsoleMode 必然失败。
func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetConsoleMode")

	var mode uint32
	r, _, _ := proc.Call(f.Fd(), uintptr(unsafe.Pointer(&mode)))
	return r != 0
}

// TerminalWidth 在 Windows 上返回 0：控制台尺寸查询要再引一个
// GetConsoleScreenBufferInfo 调用，排版层会回落到默认宽度。
func TerminalWidth() int { return 0 }
