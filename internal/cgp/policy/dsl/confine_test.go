package dsl

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// governance.policy_dir and the default policy directories are named by the repository. Policies
// are read inside the repository only: a directory or file that leads outside is refused by name,
// not loaded and not skipped.
func TestLoader_RefusesPoliciesOutsideTheRepository(t *testing.T) {
	const rule = `rule "r" { when { risk_score > 0 } then { approve() } }`
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(root, "policies"), filepath.Join(root, "mixed"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{filepath.Join(root, "policies", "in.policy"), filepath.Join(root, "mixed", "in.policy"), filepath.Join(outside, "out.policy")} {
		if err := os.WriteFile(f, []byte(rule), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "out.policy"), filepath.Join(root, "mixed", "out.policy")); err != nil {
		t.Fatal(err)
	}
	files, err := fileutil.OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()

	for _, recursive := range []bool{false, true} {
		loader := NewLoader(LoaderOptions{IgnoreErrors: true, Recursive: recursive, Root: files})

		res, err := loader.LoadDir(filepath.Join(root, "policies"))
		if err != nil || len(res.Policies) != 1 {
			t.Fatalf("recursive=%v: the policy inside must load: %v %+v", recursive, err, res)
		}
		for _, dir := range []string{outside, filepath.Join(root, ".."), filepath.Join(root, "linked"), filepath.Join(root, "mixed")} {
			_, err := loader.LoadDir(dir)
			if !errors.Is(err, ErrOutsideRepository) {
				t.Errorf("recursive=%v: LoadDir(%s) = %v, want ErrOutsideRepository", recursive, dir, err)
				continue
			}
			if !strings.Contains(err.Error(), filepath.Base(dir)) && !strings.Contains(err.Error(), "out.policy") {
				t.Errorf("recursive=%v: the error must name the entry: %v", recursive, err)
			}
		}
	}
}
