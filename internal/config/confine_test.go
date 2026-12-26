package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The repository's .relicta.yaml decides which files relicta writes. One that is a symlink out of
// the repository is refused by name rather than read from wherever it points.
func TestLoad_RefusesARepositoryConfigLeadingOutside(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	for _, d := range []string{filepath.Join(root, ".git"), filepath.Join(root, "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(base, "elsewhere.yaml")
	if err := os.WriteFile(outside, []byte("output:\n  log_file: /tmp/x.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".relicta.yaml")); err != nil {
		t.Fatal(err)
	}

	for _, wd := range []string{root, filepath.Join(root, "sub")} {
		t.Chdir(wd)
		_, err := NewLoader().Load()
		if err == nil || !strings.Contains(err.Error(), ".relicta.yaml") {
			t.Errorf("from %s: want a refusal naming .relicta.yaml, got %v", wd, err)
		}
	}
}
