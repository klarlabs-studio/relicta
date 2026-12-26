package monorepo

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/domain/monorepo"
	"github.com/relicta-tech/relicta/v4/internal/domain/sourcecontrol"
	"github.com/relicta-tech/relicta/v4/internal/domain/version"
)

// A package directory inside the repository can hold a manifest that is a symlink to a file
// elsewhere (package.json -> ../../other/package.json). Reading follows it and writing writes
// through it, so the writers must refuse a manifest that resolves outside the repository root.

type symlinkedManifest struct {
	name    string
	typ     monorepo.PackageType
	file    string
	content string
}

var symlinkedManifests = []symlinkedManifest{
	{"npm", monorepo.PackageTypeNPM, "package.json", `{"name":"other","version":"9.9.9"}`},
	{"cargo", monorepo.PackageTypeCargo, "Cargo.toml", "[package]\nname = \"other\"\nversion = \"9.9.9\"\n"},
	{"directory", monorepo.PackageTypeDirectory, "VERSION", "9.9.9\n"},
}

func repoWithSymlinkedManifest(t *testing.T, m symlinkedManifest) (root, pkg, outsideFile string) {
	t.Helper()
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root = filepath.Join(base, "repo")
	pkg = filepath.Join(root, "packages", "a")
	outside := filepath.Join(base, "other")
	for _, d := range []string{pkg, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outsideFile = filepath.Join(outside, m.file)
	if err := os.WriteFile(outsideFile, []byte(m.content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(pkg, m.file)); err != nil {
		t.Fatal(err)
	}
	return root, pkg, outsideFile
}

func TestCompositeVersionWriter_RefusesManifestOutsideTheRoot(t *testing.T) {
	for _, m := range symlinkedManifests {
		t.Run(m.name, func(t *testing.T) {
			root, pkg, outsideFile := repoWithSymlinkedManifest(t, m)
			w := NewCompositeVersionWriter()

			if _, err := w.ReadVersion(context.Background(), root, pkg, m.typ); err == nil {
				t.Error("read a manifest outside the repository root")
			}
			if err := w.WriteVersion(context.Background(), root, pkg, m.typ, version.MustParse("2.0.0")); err == nil {
				t.Error("wrote through a manifest that resolves outside the repository root")
			}
			if got, _ := os.ReadFile(outsideFile); string(got) != m.content {
				t.Fatalf("the file outside the repository changed:\n%s", got)
			}
		})
	}
}

func TestBumpApply_RefusesManifestOutsideTheRoot(t *testing.T) {
	m := symlinkedManifests[0]
	root, pkg, outsideFile := repoWithSymlinkedManifest(t, m)
	s := &BumpService{writer: NewCompositeVersionWriter()}

	_, err := s.Apply(context.Background(), &BumpPlan{
		RepoRoot: root,
		Packages: []PackageBump{{Name: "a", Path: pkg, Type: m.typ, Next: version.MustParse("2.0.0")}},
	})
	if err == nil {
		t.Fatal("bump wrote a version through a manifest outside the repository root")
	}
	if got, _ := os.ReadFile(outsideFile); string(got) != m.content {
		t.Fatalf("the file outside the repository changed:\n%s", got)
	}
}

// A package_paths entry that leads outside the repository fails the plan by name; the bump does
// not go ahead with the packages that remain.
func TestBumpPlan_FailsOnAnEntryOutsideTheRoot(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	npmPackage(t, root, "inside", "1.0.0")
	npmPackage(t, base, "outside", "9.9.9") // base/packages/outside, i.e. ../packages/outside

	commit, stats := commitTouching("aaa", "feat: change", "packages/inside/index.js")
	svc := bumpServiceFor([]*sourcecontrol.Commit{commit}, map[sourcecontrol.CommitHash]*sourcecontrol.DiffStats{commit.Hash(): stats})

	for _, call := range []struct {
		name string
		run  func(PlanInput) error
	}{
		{"Plan", func(in PlanInput) error { _, err := svc.Plan(context.Background(), in); return err }},
		{"ReleaseTags", func(in PlanInput) error { _, err := svc.ReleaseTags(context.Background(), in); return err }},
	} {
		t.Run(call.name, func(t *testing.T) {
			err := call.run(PlanInput{RepoRoot: root, PackagePaths: []string{"packages/*", "../packages/*"}})
			if err == nil {
				t.Fatal("went ahead with a package_paths entry that leads outside the repository")
			}
			if !strings.Contains(err.Error(), `"../packages/*"`) {
				t.Errorf("the error must name the entry: %v", err)
			}
		})
	}
}
