package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryNames(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	inRepo := &Config{SourceFile: filepath.Join(root, ".relicta.yaml")}
	userCfg := &Config{SourceFile: filepath.Join(base, "home", ".config", "relicta", ".relicta.yaml")}

	if !inRepo.RepositoryNames(root, "RELICTA_OUTPUT_LOG_FILE") {
		t.Error("a value from the repository's .relicta.yaml is the repository's")
	}
	if userCfg.RepositoryNames(root, "RELICTA_OUTPUT_LOG_FILE") || (&Config{}).RepositoryNames(root, "X") {
		t.Error("a value from the operator's own config, or from no file, is the operator's")
	}
	t.Setenv("RELICTA_OUTPUT_LOG_FILE", "/var/log/relicta.log")
	if inRepo.RepositoryNames(root, "RELICTA_OUTPUT_LOG_FILE") {
		t.Error("a value from the environment is the operator's")
	}
}

// The repository's own file reached through a symlinked folder ($PWD /tmp/x, git /private/tmp/x)
// is still the repository's.
func TestRepositoryNames_ThroughASymlinkedFolder(t *testing.T) {
	base := t.TempDir()
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(resolvedBase, "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(resolvedBase, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	if !(&Config{SourceFile: filepath.Join(alias, ".relicta.yaml")}).RepositoryNames(root, "RELICTA_X") {
		t.Error("config via the alias, root as git reports it: must count as the repository's")
	}
	if !(&Config{SourceFile: filepath.Join(root, ".relicta.yaml")}).RepositoryNames(alias, "RELICTA_X") {
		t.Error("config as resolved, root via the alias: must count as the repository's")
	}
}
