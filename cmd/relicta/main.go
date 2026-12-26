// Package main is the entry point for the relicta CLI binary.
package main

import (
	"os"
	"runtime/debug"
	"strings"

	"github.com/relicta-tech/relicta/v4/internal/cli"
)

// Populated at build time via -ldflags "-X main.ver=... -X main.commit=... -X main.date=...".
// Without these declarations the linker silently drops the -X flags and
// `relicta version` prints an empty version (issue #135).
var (
	ver    = "dev"
	commit = "none"
	date   = "unknown"
)

func main() {
	info, ok := debug.ReadBuildInfo()
	cli.SetVersionInfo(resolveVersion(ver, info, ok), commit, date)
	if err := cli.Execute(); err != nil {
		// cobra runs with SilenceErrors; surface the error ourselves so a
		// non-zero exit is never silent.
		cli.ReportError(err)
		os.Exit(1)
	}
}

// resolveVersion returns the version the release build linked in. A binary
// from `go install …@v4.5.0` has no ldflags, so it would report "dev"; Go
// records the module version it built in the binary, and that is used
// instead. A build from a checkout records "(devel)" and stays "dev".
func resolveVersion(linked string, info *debug.BuildInfo, ok bool) string {
	if linked != "dev" || !ok || info == nil {
		return linked
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" {
		return linked
	}
	return strings.TrimPrefix(v, "v")
}
