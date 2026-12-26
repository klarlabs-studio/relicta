package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// changelog.file comes from .relicta.yaml in the repository. Publish prepends the release notes to
// it, so a changelog that is a symlink out of the repository must not be written through.
func TestChangelogSymlinkedOutOfTheRepositoryIsNotWritten(t *testing.T) {
	origCfg := cfg
	t.Cleanup(func() { cfg = origCfg })
	cfg = config.DefaultConfig()

	base := t.TempDir()
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside.md")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside, []byte("not a changelog\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "CHANGELOG.md")); err != nil {
		t.Fatal(err)
	}
	cfg.Changelog.File = filepath.Join(root, "CHANGELOG.md")

	err := handleChangelogUpdate(root, newNotesReadyRelease(t, "changelog-outside"))
	if err == nil || !strings.Contains(err.Error(), "changelog.file") {
		t.Errorf("publish must refuse the changelog outside the repository by name, got %v", err)
	}

	if got, _ := os.ReadFile(outside); string(got) != "not a changelog\n" {
		t.Fatalf("publish wrote release notes into a file outside the repository:\n%s", got)
	}
}

func TestChangelogPathOutsideTheRepositoryIsRefused(t *testing.T) {
	origCfg := cfg
	t.Cleanup(func() { cfg = origCfg })
	cfg = config.DefaultConfig()
	base := t.TempDir()
	root := filepath.Join(base, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "..", "CHANGELOG.md"), filepath.Join(base, "elsewhere.md")} {
		cfg.Changelog.File = path
		err := handleChangelogUpdate(root, newNotesReadyRelease(t, "changelog-path-outside"))
		if err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("want a refusal naming %s, got %v", path, err)
		}
		if _, statErr := os.Stat(path); statErr == nil {
			t.Errorf("wrote %s outside the repository", path)
		}
	}
}

func rootFilesFor(t *testing.T, dir string) *fileutil.RootFiles {
	t.Helper()
	files, err := fileutil.OpenRootFiles(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = files.Close() })
	return files
}
