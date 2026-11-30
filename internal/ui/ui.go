// Package ui 提供命令行排版用的宽度计算与片段渲染。
//
// 单独成包的原因：中文标签占两列，而 fmt 的 %-8s 只按 rune 计数，
// 直接格式化会让「目标地址」和「结论」两行的值错开好几列。
// 所有宽度计算都按「终端显示列」进行，并且可以脱离真实终端单测。
package ui

import (
	"strings"
)

// LabelCols 标签列宽（显示列）。标签按4 个汉字设计，留 2 列呼吸位。
const LabelCols = 10

// ValueIndent 值列相对行首的缩进：2 空格前缀 + 标签列 + 1 空格。
const ValueIndent = LabelCols + 3

// DisplayWidth 返回字符串在等宽终端占用的列数。
// 汉字、假名、谚文按 2 列计，其余按 1 列计。
func DisplayWidth(s string) int {
	width := 0
	for _, r := range s {
		if isWide(r) {
			width += 2
			continue
		}
		width++
	}
	return width
}

// isWide 判断字符是否占两列。
// 取的是 Unicode East Asian Wide / Fullwidth 的常见区段，
// 足够覆盖本项目用到的中日韩文字与全角标点。
func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115F, // 谚文字母
		r >= 0x2E80 && r <= 0x303E,   // CJK 部首、假名、标点
		r >= 0x3041 && r <= 0x33FF,   // 假名、注音、兼容
		r >= 0x3400 && r <= 0x4DBF,   // 扩展 A
		r >= 0x4E00 && r <= 0x9FFF,   // 基本区
		r >= 0xA000 && r <= 0xA4CF,   // 彝文
		r >= 0xAC00 && r <= 0xD7A3,   // 谚文音节
		r >= 0xF900 && r <= 0xFAFF,   // 兼容表意
		r >= 0xFE10 && r <= 0xFE19,   // 竖排标点
		r >= 0xFE30 && r <= 0xFE6F,   // 兼容形式
		r >= 0xFF00 && r <= 0xFF60,   // 全角形式
		r >= 0xFFE0 && r <= 0xFFE6,   // 全角符号
		r >= 0x20000 && r <= 0x3FFFD: // 扩展 B 及以后
		return true
	}
	return false
}

// PadRight 把 s 右填充到 cols 列；已超宽时原样返回，由调用方决定是否截断。
func PadRight(s string, cols int) string {
	pad := cols - DisplayWidth(s)
	if pad <= 0 {
		return s
	}
	return s + strings.Repeat(" ", pad)
}

// Label 渲染标签字段：右填充到标签列宽，末尾补一个分隔空格。
// 拼进整行时写作 "  " + Label(k) + value，值列落在 ValueIndent 上。
func Label(key string) string {
	return PadRight(key, LabelCols) + " "
}

// Truncate 截断到 cols 列，超出部分用 "..." 收尾。
// 结果宽度保证不超过 cols（cols <= 3 时退化为硬切）。
func Truncate(s string, cols int) string {
	if cols <= 0 {
		return ""
	}
	if DisplayWidth(s) <= cols {
		return s
	}
	if cols <= 3 {
		return hardTruncate(s, cols)
	}

	// 从后往前砍到 cols-3 列，再补省略号。
	limit := cols - 3
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := 1
		if isWide(r) {
			w = 2
		}
		if width+w > limit {
			break
		}
		b.WriteRune(r)
		width += w
	}
	return b.String() + "..."
}

// hardTruncate 不带省略号的硬切，用于极窄的列。
func hardTruncate(s string, cols int) string {
	var b strings.Builder
	width := 0
	for _, r := range s {
		w := 1
		if isWide(r) {
			w = 2
		}
		if width+w > cols {
			break
		}
		b.WriteRune(r)
		width += w
	}
	return b.String()
}

// Bar 渲染进度条主体，长度固定 width 个字符（每个字符占 1 列）。
// 用的是制表符区的实心/浅色方块，属于基础字形，不是 emoji。
func Bar(fraction float64, width int) string {
	if width < 1 {
		width = 1
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}

	filled := int(fraction*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

// Rule 返回一条指定宽度的横线。
func Rule(width int) string {
	if width < 1 {
		width = 1
	}
	return strings.Repeat("─", width)
}
