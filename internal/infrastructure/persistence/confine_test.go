package persistence

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
)

// relicta keeps its state under <repository>/.relicta by fixed names. A repository that commits
// .relicta, or a folder in it, as a symlink out would redirect those writes; the stores refuse
// to open, naming the entry.
func TestStoresRefuseAStateTreeLeadingOutside(t *testing.T) {
	for _, backend := range []config.PersistenceBackend{config.BackendFile, config.BackendSQLite} {
		for _, link := range []string{".relicta", filepath.Join(".relicta", "governance")} {
			t.Run(string(backend)+" "+link, func(t *testing.T) {
				base := t.TempDir()
				root := filepath.Join(base, "repo")
				outside := filepath.Join(base, "outside")
				for _, d := range []string{root, outside} {
					if err := os.MkdirAll(d, 0o755); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.MkdirAll(filepath.Dir(filepath.Join(root, link)), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(root, link)); err != nil {
					t.Fatal(err)
				}
				cfg := config.PersistenceConfig{Backend: backend}

				_, err := OpenReleaseRunStore(context.Background(), cfg, root)
				if err == nil || !strings.Contains(err.Error(), link) {
					t.Errorf("release run store: want a refusal naming %s, got %v", link, err)
				}
				_, err = OpenGovernanceMemoryStore(context.Background(), cfg, root, filepath.Join(root, ".relicta", "governance"))
				if err == nil || !strings.Contains(err.Error(), link) {
					t.Errorf("governance memory store: want a refusal naming %s, got %v", link, err)
				}
				if entries, _ := os.ReadDir(outside); len(entries) != 0 {
					t.Errorf("state written outside the repository: %v", entries)
				}
			})
		}
	}
}
