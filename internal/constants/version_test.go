package constants

import "testing"

func TestEffectiveVersionStripsLeadingV(t *testing.T) {
	original := BuildVersion
	t.Cleanup(func() { BuildVersion = original })

	for _, tc := range []struct {
		inject string
		want   string
	}{
		{"v1.2.3", "1.2.3"},
		{"1.2.3", "1.2.3"},
		{"v1.0.1-1-g79bdf71-dirty", "1.0.1-1-g79bdf71-dirty"},
		{"  v2.0.0  ", "2.0.0"},
		{"", "dev"},
	} {
		BuildVersion = tc.inject
		if got := EffectiveVersion(); got != tc.want {
			t.Errorf("EffectiveVersion(%q) = %q, 期望 %q", tc.inject, got, tc.want)
		}
	}
}

func TestDisplayVersionNeverDoublesPrefix(t *testing.T) {
	original := BuildVersion
	t.Cleanup(func() { BuildVersion = original })

	BuildVersion = "v1.2.3"
	if got := DisplayVersion(); got != "v1.2.3" {
		t.Errorf("DisplayVersion = %q, 期望 v1.2.3", got)
	}

	BuildVersion = "1.2.3"
	if got := DisplayVersion(); got != "v1.2.3" {
		t.Errorf("DisplayVersion = %q, 期望 v1.2.3", got)
	}

	BuildVersion = ""
	if got := DisplayVersion(); got != "dev" {
		t.Errorf("开发构建 DisplayVersion = %q, 期望 dev（不能出现 vdev）", got)
	}
}
