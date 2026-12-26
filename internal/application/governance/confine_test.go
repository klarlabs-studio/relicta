package governance

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
)

// The default policy folders are the repository's own; one that is a symlink out stops governance
// from being built, by name. An explicit governance.policy_dir is read wherever it points (an
// organisation's /etc policies are legitimate).
func TestNewServiceFromConfig_PolicyDirectories(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(root, ".relicta"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "out.policy"), []byte(`rule "r" { when { risk_score > 0 } then { approve() } }`), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{"../outside", outside} {
		cfg := &config.GovernanceConfig{Enabled: true, PolicyDir: dir}
		if _, err := NewServiceFromConfig(context.Background(), cfg, root, slog.Default(), nil); err != nil {
			t.Errorf("explicit policy_dir %q must keep working: %v", dir, err)
		}
	}

	if err := os.Symlink(outside, filepath.Join(root, ".relicta", "policies")); err != nil {
		t.Fatal(err)
	}
	_, err := NewServiceFromConfig(context.Background(), &config.GovernanceConfig{Enabled: true}, root, slog.Default(), nil)
	if err == nil || !strings.Contains(err.Error(), ".relicta/policies") {
		t.Errorf("a default policy folder that is a symlink out must be refused by name, got %v", err)
	}
}

// A policy file that does not load used to be a log line, and the release was evaluated without
// it. The service now carries each such problem, so a publish can refuse to go ahead without it.
func TestNewServiceFromConfig_RecordsPoliciesThatDidNotLoad(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".relicta", "policies")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.policy"), []byte(`rule "x" { when { syntax error`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "good.policy"), []byte(`rule "r" { when { risk_score > 0 } then { approve() } }`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := NewServiceFromConfig(context.Background(), &config.GovernanceConfig{Enabled: true}, root, slog.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	problems := svc.PolicyProblems()
	if len(problems) != 1 || !strings.Contains(problems[0], "broken.policy") {
		t.Fatalf("want one problem naming broken.policy, got %v", problems)
	}
}
