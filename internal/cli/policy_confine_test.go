package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// Cobra's Execute gives every command a context; tests that call the run functions directly get
// the same.
func init() {
	for _, c := range []*cobra.Command{policyInitCmd, policyValidateCmd, policyListCmd, policyTestCmd, policyScaffoldCmd} {
		c.SetContext(context.Background())
	}
}

// The default policy directories (.relicta/policies, .github/relicta/policies, policies) are named
// by the repository, which can make them symlinks. relicta reads and writes policies inside the
// repository only.
func repoWithPolicyDirOutside(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root = filepath.Join(base, "repo")
	outside = filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(root, ".relicta"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "out.policy"), []byte(`rule "r" { when { risk_score > 0 } then { approve() } }`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".relicta", "policies")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	return root, outside
}

func TestPolicyInit_RefusesDefaultDirOutsideTheRepository(t *testing.T) {
	_, outside := repoWithPolicyDirOutside(t)
	origDir, origTemplate := policyInitDir, policyInitTemplate
	t.Cleanup(func() { policyInitDir, policyInitTemplate = origDir, origTemplate })
	policyInitDir = ""
	policyInitTemplate = "starter"

	err := runPolicyInit(policyInitCmd, nil)
	if err == nil || !strings.Contains(err.Error(), ".relicta/policies") {
		t.Errorf("want a refusal naming .relicta/policies, got %v", err)
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 1 {
		t.Errorf("policy init wrote outside the repository: %v", entries)
	}
}

func TestPolicyEvaluation_RefusesDefaultDirOutsideTheRepository(t *testing.T) {
	repoWithPolicyDirOutside(t)
	_, err := loadPoliciesForTest(context.Background(), "", "")
	if err == nil || !strings.Contains(err.Error(), ".relicta/policies") {
		t.Errorf("want a refusal naming .relicta/policies, got %v", err)
	}
}

func TestPolicyValidate_FailsOnDefaultDirOutsideTheRepository(t *testing.T) {
	repoWithPolicyDirOutside(t)
	origDir, origFile := policyValidateDir, policyValidateFile
	t.Cleanup(func() { policyValidateDir, policyValidateFile = origDir, origFile })
	policyValidateDir, policyValidateFile = "", ""

	if err := runPolicyValidate(policyValidateCmd, nil); err == nil {
		t.Error("validate passed while a policy directory leads outside the repository")
	}
}
