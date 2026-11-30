package ui

import (
	"strings"
	"testing"
)

func TestDisplayWidth(t *testing.T) {
	tests := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"目标地址", 8},
		{"结论", 4},
		{"目标 http://x", 13}, // 4 + 1 + 8
		{"─", 1},            // 制表符是窄字符
		{"进度", 4},
		{"12.3%", 5},
	}
	for _, tt := range tests {
		if got := DisplayWidth(tt.in); got != tt.want {
			t.Errorf("DisplayWidth(%q) = %d, 期望 %d", tt.in, got, tt.want)
		}
	}
}

func TestLabelAlignsByDisplayWidth(t *testing.T) {
	// 关键断言：两个字数不同的中文标签，值列必须落在同一列。
	// fmt 的 %-6s 按 rune 计数，做不到这一点。
	long := "  " + Label("目标地址") + "https://x"
	short := "  " + Label("结论") + "ok"

	if got := DisplayWidth(long) - DisplayWidth("https://x"); got != ValueIndent {
		t.Errorf("长标签值列 = %d, 期望 %d", got, ValueIndent)
	}
	if got := DisplayWidth(short) - DisplayWidth("ok"); got != ValueIndent {
		t.Errorf("短标签值列 = %d, 期望 %d", got, ValueIndent)
	}
}

func TestLabelUsesFixedColumn(t *testing.T) {
	if got := DisplayWidth(Label("目标地址")); got != LabelCols+1 {
		t.Errorf("Label 宽度 = %d, 期望 %d", got, LabelCols+1)
	}
	if got := DisplayWidth(Label("结论")); got != LabelCols+1 {
		t.Errorf("Label 宽度 = %d, 期望 %d", got, LabelCols+1)
	}
}

func TestPadRight(t *testing.T) {
	if got := DisplayWidth(PadRight("ab", 6)); got != 6 {
		t.Errorf("填充后宽度 = %d, 期望 6", got)
	}
	// 超宽时原样返回，不截断。
	if got := PadRight("目标地址目标", 4); got != "目标地址目标" {
		t.Errorf("超宽应原样返回，实际 %q", got)
	}
}

func TestTruncate(t *testing.T) {
	tests := []struct {
		in   string
		cols int
		want string
	}{
		{"short", 10, "short"},
		{"abcdefghij", 8, "abcde..."},
		{"汉字超过十个列了", 8, "汉字..."},
		{"abcdefgh", 3, "abc"},
		{"", 5, ""},
	}
	for _, tt := range tests {
		got := Truncate(tt.in, tt.cols)
		if got != tt.want {
			t.Errorf("Truncate(%q, %d) = %q, 期望 %q", tt.in, tt.cols, got, tt.want)
		}
		if w := DisplayWidth(got); w > tt.cols {
			t.Errorf("Truncate(%q, %d) 宽度 %d 超限", tt.in, tt.cols, w)
		}
	}
}

func TestBar(t *testing.T) {
	if got := Bar(0, 10); got != strings.Repeat("░", 10) {
		t.Errorf("0%% 进度条 = %q", got)
	}
	if got := Bar(1, 10); got != strings.Repeat("█", 10) {
		t.Errorf("100%% 进度条 = %q", got)
	}
	if got := DisplayWidth(Bar(0.5, 20)); got != 20 {
		t.Errorf("进度条宽度 = %d, 期望 20", got)
	}
	// 越界值必须被夹紧，不能渲染出超长条。
	if got := DisplayWidth(Bar(5, 20)); got != 20 {
		t.Errorf("fraction>1 时宽度 = %d", got)
	}
	if got := DisplayWidth(Bar(-1, 20)); got != 20 {
		t.Errorf("fraction<0 时宽度 = %d", got)
	}
	if got := Bar(0.5, 0); DisplayWidth(got) != 1 {
		t.Errorf("width=0 应回落为 1，实际 %q", got)
	}
}

func TestRule(t *testing.T) {
	if got := Rule(12); DisplayWidth(got) != 12 {
		t.Errorf("Rule 宽度 = %d, 期望 12", DisplayWidth(got))
	}
	if got := Rule(0); got != "─" {
		t.Errorf("Rule(0) = %q", got)
	}
}
