package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/domain/workspace"
)

// The bump service discovers packages through this detector and writes versions at their
// paths, so no discovered package may resolve outside the workspace root (see the domain test
// of the same name for the detector there).
func TestFileDetector_PackagePathsStayInsideTheRepository(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	outside := filepath.Join(base, "outside")
	root := filepath.Join(base, "repo")
	for _, dir := range []string{outside, filepath.Join(root, "packages", "inside")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"`+filepath.Base(dir)+`","version":"1.0.0"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "packages", "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "packages", "manifestlink"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "package.json"), filepath.Join(root, "packages", "manifestlink", "package.json")); err != nil {
		t.Fatal(err)
	}

	ws := &workspace.Workspace{
		RootPath:     root,
		Type:         workspace.WorkspaceTypeNpm,
		PackagePaths: []string{"packages/*", "../*", outside},
	}
	pkgs, err := NewFileDetector().DiscoverPackages(context.Background(), ws)
	var outsideErr *workspace.OutsideRootError
	if !errors.As(err, &outsideErr) {
		t.Fatalf("discovery must fail with *workspace.OutsideRootError, got %v", err)
	}
	for _, named := range []string{`"../*"`, outside, filepath.Join("packages", "link"), filepath.Join("packages", "manifestlink", "package.json")} {
		if !strings.Contains(err.Error(), named) {
			t.Errorf("the error must name %s: %v", named, err)
		}
	}

	found := false
	for _, p := range pkgs {
		abs := p.Path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, abs)
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			resolved = abs
		}
		rel, _ := filepath.Rel(root, resolved)
		if rel == ".." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			t.Errorf("package %q at %q resolves outside the root: %s", p.Name, p.Path, resolved)
		}
		if p.Name == "inside" {
			found = true
		}
		if p.Name == "outside" {
			t.Errorf("read the manifest outside the root through %q", p.Path)
		}
	}
	if !found {
		t.Errorf("the package inside the root was not discovered: %+v", pkgs)
	}
}
