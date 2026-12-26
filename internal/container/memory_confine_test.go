package container

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
)

// governance.memory_path is where the file backend rewrites memory.json. Named by the repository
// (or relative, which is anchored to it) it stays inside the repository; "../", an absolute path
// or a symlink out is refused by name.
func TestOpenGovernanceMemory_MemoryPathStaysInside(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "state")); err != nil {
		t.Fatal(err)
	}

	for _, mp := range []string{"../outside/memory.json", filepath.Join(outside, "memory.json"), "state/memory.json"} {
		cfg := config.DefaultConfig()
		cfg.SourceFile = filepath.Join(root, ".relicta.yaml")
		cfg.Governance.MemoryPath = mp
		_, err := OpenGovernanceMemory(context.Background(), cfg, root)
		if err == nil || !strings.Contains(err.Error(), "governance.memory_path") {
			t.Errorf("memory_path %q: want a refusal naming governance.memory_path, got %v", mp, err)
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("governance memory written outside the repository: %v", entries)
	}

	cfg := config.DefaultConfig()
	cfg.SourceFile = filepath.Join(root, ".relicta.yaml")
	cfg.Governance.MemoryPath = ".relicta/governance/memory.json"
	if _, err := OpenGovernanceMemory(context.Background(), cfg, root); err != nil {
		t.Fatalf("the default place must work: %v", err)
	}
}
