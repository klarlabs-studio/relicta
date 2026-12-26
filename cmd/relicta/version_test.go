package main

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name   string
		linked string
		info   *debug.BuildInfo
		ok     bool
		want   string
	}{
		{
			name:   "release build keeps the linked version",
			linked: "4.5.0",
			info:   &debug.BuildInfo{Main: debug.Module{Version: "v4.5.0"}},
			ok:     true,
			want:   "4.5.0",
		},
		{
			name:   "go install takes the module version",
			linked: "dev",
			info:   &debug.BuildInfo{Main: debug.Module{Version: "v4.5.0"}},
			ok:     true,
			want:   "4.5.0",
		},
		{
			name:   "pseudo-version from go install of a commit",
			linked: "dev",
			info:   &debug.BuildInfo{Main: debug.Module{Version: "v4.5.1-0.20261227100000-abcdef123456"}},
			ok:     true,
			want:   "4.5.1-0.20261227100000-abcdef123456",
		},
		{
			name:   "build from a checkout stays dev",
			linked: "dev",
			info:   &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			ok:     true,
			want:   "dev",
		},
		{
			name:   "no build info stays dev",
			linked: "dev",
			info:   nil,
			ok:     false,
			want:   "dev",
		},
		{
			name:   "empty module version stays dev",
			linked: "dev",
			info:   &debug.BuildInfo{},
			ok:     true,
			want:   "dev",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveVersion(tt.linked, tt.info, tt.ok); got != tt.want {
				t.Errorf("resolveVersion(%q) = %q, want %q", tt.linked, got, tt.want)
			}
		})
	}
}
