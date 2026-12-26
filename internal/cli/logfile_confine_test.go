package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
)

// output.log_file from the repository's own .relicta.yaml is appended to on every command. It is
// written inside the repository only: "../", an absolute path or a symlink out is refused by name.
// From the environment or the operator's own config it may point anywhere.
func TestLogFileNamedByTheRepositoryStaysInside(t *testing.T) {
	origCfg, origLog := cfg, logFile
	t.Cleanup(func() {
		if logFile != nil && logFile != origLog {
			_ = logFile.Close()
		}
		cfg, logFile = origCfg, origLog
	})

	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "profile")
	if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "relicta.log")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)

	for _, path := range []string{"../profile", target, "relicta.log"} {
		cfg = config.DefaultConfig()
		cfg.SourceFile = filepath.Join(root, ".relicta.yaml")
		cfg.Output.LogFile = path
		logFile = nil
		err := configureLogFile()
		if logFile != nil {
			_, _ = logFile.WriteString("appended\n")
			_ = logFile.Close()
			logFile = nil
		}
		if err == nil || !strings.Contains(err.Error(), "output.log_file") {
			t.Errorf("log_file %q: want a refusal naming output.log_file, got %v", path, err)
		}
	}
	if got, _ := os.ReadFile(target); string(got) != "keep\n" {
		t.Fatalf("a log was written outside the repository: %q", got)
	}

	cfg = config.DefaultConfig()
	cfg.SourceFile = filepath.Join(root, ".relicta.yaml")
	cfg.Output.LogFile = "logs/relicta.log"
	if err := os.MkdirAll("logs", 0o755); err != nil {
		t.Fatal(err)
	}
	logFile = nil
	if err := configureLogFile(); err != nil {
		t.Fatalf("a log file inside the repository must work: %v", err)
	}
}
