package blast

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/domain/workspace"
)

// monorepo.package_paths and monorepo.shared_dirs come from .relicta.yaml in the repository;
// blast reads manifests at the matches, so none of them may lie outside the repository.
func TestDiscoverPackages_StaysInsideTheRepository(t *testing.T) {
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
		if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/"+filepath.Base(dir)+"\n\ngo 1.22\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "packages", "link")); err != nil {
		t.Fatal(err)
	}

	svc := NewService(WithRepoPath(root)).(*serviceImpl)
	pkgs, err := svc.DiscoverPackages(context.Background(), &AnalysisOptions{MonorepoConfig: &MonorepoConfig{
		PackagePaths: []string{"packages/*", "../*"},
		SharedDirs:   []string{"../outside", outside},
	}})
	var outsideErr *workspace.OutsideRootError
	if !errors.As(err, &outsideErr) {
		t.Fatalf("discovery must fail with *workspace.OutsideRootError, got %v", err)
	}
	for _, named := range []string{`"../*"`, `"../outside"`, outside, filepath.Join("packages", "link")} {
		if !strings.Contains(err.Error(), named) {
			t.Errorf("the error must name %s: %v", named, err)
		}
	}
	foundInside := false
	for _, p := range pkgs {
		if p.Name == "example.com/outside" {
			t.Errorf("package outside the repository was discovered at %q", p.Path)
		}
		if p.Name == "example.com/inside" {
			foundInside = true
		}
	}
	if !foundInside {
		t.Errorf("the package inside the repository was not discovered: %+v", pkgs)
	}
}

// The full analysis stops on the same refusal instead of scoring the packages that remain.
func TestAnalyzeBlastRadius_StopsOnAnEntryOutsideTheRoot(t *testing.T) {
	repo := setupTestGitRepo(t)
	t.Cleanup(func() { _ = os.RemoveAll(repo) })
	commitFile(t, repo, "packages/inside/go.mod", "module example.com/inside\n\ngo 1.22\n", "first")
	first := getCommitHash(t, repo, "HEAD")
	commitFile(t, repo, "packages/inside/a.go", "package inside\n", "second")

	svc := NewService(WithRepoPath(repo))
	_, err := svc.AnalyzeBlastRadius(context.Background(), &AnalysisOptions{
		FromRef: first,
		ToRef:   "HEAD",
		MonorepoConfig: &MonorepoConfig{
			PackagePaths: []string{"packages/*", "../*"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), `"../*"`) {
		t.Fatalf("blast analysis must stop on the entry outside the repository by name, got %v", err)
	}
}
