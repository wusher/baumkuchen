package main

import (
	"runtime/debug"
	"testing"
)

func TestVersionFrom(t *testing.T) {
	vcs := []debug.BuildSetting{
		{Key: "vcs.revision", Value: "0123456789abcdef"},
		{Key: "vcs.time", Value: "2026-12-01T10:00:00Z"},
	}
	tests := []struct {
		name    string
		v, c, d string
		info    *debug.BuildInfo
		ok      bool
		want    string
	}{
		{"ldflags win", "v1.2.3", "abc1234", "2026-09-01",
			&debug.BuildInfo{Main: debug.Module{Version: "v0.0.1"}, Settings: vcs}, true,
			"baumkuchen v1.2.3 (abc1234, 2026-09-01)"},
		{"module version", "dev", "none", "unknown",
			&debug.BuildInfo{Main: debug.Module{Version: "v0.0.1"}}, true,
			"baumkuchen v0.0.1 (none, unknown)"},
		{"devel with vcs", "dev", "none", "unknown",
			&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}, Settings: vcs}, true,
			"baumkuchen dev (0123456, 2026-12-01T10:00:00)"},
		{"no build info", "dev", "none", "unknown", nil, false,
			"baumkuchen dev (none, unknown)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionFrom(tt.v, tt.c, tt.d, tt.info, tt.ok); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
