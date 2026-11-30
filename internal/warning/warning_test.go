package warning

import (
	"strings"
	"testing"
)

func TestIsGovCN(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"https://www.example.gov.cn/login", true},
		{"http://example.gov.cn", true},
		{"a.b.example.gov.cn", true},
		{"EXAMPLE.GOV.CN", true},
		{"https://example.com/login", false},
		{"https://example.com/x.gov.cn.you.com", false},
		{"mysql://10.0.0.1:3306", false},
		{"", false},
		{"   ", false},
		{"https://gov.cn.example.com", false},
	}

	for _, tt := range tests {
		if got := IsGovCN(tt.input); got != tt.want {
			t.Errorf("IsGovCN(%q) = %v, 期望 %v", tt.input, got, tt.want)
		}
	}
}

func TestGuard(t *testing.T) {
	if err := Guard("https://example.com"); err != nil {
		t.Errorf("普通目标不应被拦: %v", err)
	}

	err := Guard("https://portal.example.gov.cn")
	if err == nil {
		t.Fatal("gov.cn 目标应当被拦下")
	}
	if !strings.Contains(err.Error(), ".gov.cn") {
		t.Errorf("错误文案应保留 gov.cn 提示: %v", err)
	}
}

func TestDisplayWarning(t *testing.T) {
	msg, err := DisplayWarning("https://example.gov.cn")
	if err == nil {
		t.Fatal("期望报错")
	}
	if msg == "" {
		t.Error("提示文案不应为空")
	}

	msg, err = DisplayWarning("https://example.com")
	if err != nil {
		t.Errorf("普通目标不应报错: %v", err)
	}
	if msg != "" {
		t.Errorf("普通目标提示应为空，实际 %q", msg)
	}
}
