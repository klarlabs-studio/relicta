package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
)

// The repository reached through a symlinked folder: the working directory (and so the config
// file's path) is the alias, git reports the resolved root. The repository's own settings must
// still count as the repository's, and a changelog inside it must still be written.
func TestRepositoryReachedThroughASymlinkedFolder(t *testing.T) {
	base := t.TempDir()
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(resolvedBase, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	alias := filepath.Join(resolvedBase, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	outsideLog := filepath.Join(resolvedBase, "outside.log")
	if err := os.WriteFile(filepath.Join(root, ".relicta.yaml"),
		[]byte("output:\n  log_file: ../outside.log\nchangelog:\n  file: CHANGELOG.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(alias)

	origCfg, origLog := cfg, logFile
	t.Cleanup(func() {
		if logFile != nil && logFile != origLog {
			_ = logFile.Close()
		}
		cfg, logFile = origCfg, origLog
	})
	loaded, err := config.NewLoader().Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg = loaded

	logFile = nil
	if err := configureLogFile(); err == nil || !strings.Contains(err.Error(), "output.log_file") {
		t.Errorf("the repository's log_file leads outside; want a refusal, got %v", err)
	}
	if _, err := os.Stat(outsideLog); err == nil {
		t.Error("a log file was created outside the repository")
	}

	if err := handleChangelogUpdate(repositoryRoot(context.Background()), newNotesReadyRelease(t, "alias")); err != nil {
		t.Fatalf("the changelog inside the repository must be written: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md")); err != nil || len(data) == 0 {
		t.Errorf("CHANGELOG.md not written in the repository: %v", err)
	}
}
