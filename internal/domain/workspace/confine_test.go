package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Package paths come from files in the repository being released (go.work, pnpm-workspace.yaml,
// package.json workspaces, Cargo.toml members). The version writers then read and write manifests
// at those paths, so a path that leaves the repository root must never become a package.

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// discover runs detection and discovery on root the way bump does: discovery's error is returned,
// not folded into an empty package list.
func discover(t *testing.T, root string) ([]*Package, error) {
	t.Helper()
	d := NewFSDetector()
	res, err := d.DetectFromRoot(context.Background(), root, DetectionOptions{MaxDepth: 0})
	if err != nil {
		t.Fatal(err)
	}
	if res.Workspace == nil {
		t.Fatalf("no workspace detected at %s", root)
	}
	return d.DiscoverPackages(context.Background(), res.Workspace)
}

func assertConfined(t *testing.T, root string, pkgs []*Package) {
	t.Helper()
	realRoot, _ := filepath.EvalSymlinks(root)
	for _, p := range pkgs {
		abs := p.Path
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, p.Path)
		}
		resolved, err := filepath.EvalSymlinks(abs)
		if err != nil {
			resolved = abs
		}
		rel, err := filepath.Rel(realRoot, resolved)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			t.Errorf("package %q (path %q) resolves outside the repository root: %s", p.Name, p.Path, resolved)
		}
	}
}

func outsideAndRoot(t *testing.T) (outside, root string) {
	t.Helper()
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	outside = filepath.Join(base, "outside")
	root = filepath.Join(base, "repo")
	return outside, root
}

func TestPackagePathsStayInsideTheRepository(t *testing.T) {
	tests := []struct {
		name  string
		entry string // the configured entry the error must name
		setup func(t *testing.T, outside, root string)
	}{
		{"go.work use ../", "../outside", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "go.mod"), "module example.com/outside\n\ngo 1.22\n")
			writeFile(t, filepath.Join(root, "inside", "go.mod"), "module example.com/inside\n\ngo 1.22\n")
			writeFile(t, filepath.Join(root, "go.work"), "go 1.22\n\nuse (\n\t./inside\n\t../outside\n)\n")
		}},
		{"go.work absolute path", "", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "go.mod"), "module example.com/outside\n\ngo 1.22\n")
			writeFile(t, filepath.Join(root, "inside", "go.mod"), "module example.com/inside\n\ngo 1.22\n")
			writeFile(t, filepath.Join(root, "go.work"), "go 1.22\n\nuse (\n\t./inside\n\t"+outside+"\n)\n")
		}},
		{"pnpm glob ../", "../*", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "package.json"), `{"name":"outside","version":"1.0.0"}`)
			writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true}`)
			writeFile(t, filepath.Join(root, "pnpm-workspace.yaml"), "packages:\n  - '../*'\n")
		}},
		{"npm workspaces ../", "../outside", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "package.json"), `{"name":"outside","version":"1.0.0"}`)
			writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["../outside"]}`)
		}},
		{"cargo member ../", "../outside", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "Cargo.toml"), "[package]\nname = \"outside\"\nversion = \"1.0.0\"\n")
			writeFile(t, filepath.Join(root, "Cargo.toml"), "[workspace]\nmembers = [\"../outside\"]\n")
		}},
		{"symlinked package dir", "packages/*", func(t *testing.T, outside, root string) {
			writeFile(t, filepath.Join(outside, "package.json"), `{"name":"outside","version":"1.0.0"}`)
			writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["packages/*"]}`)
			if err := os.MkdirAll(filepath.Join(root, "packages"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(root, "packages", "link")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outside, root := outsideAndRoot(t)
			writeFile(t, filepath.Join(root, "packages", "inside", "package.json"), `{"name":"inside","version":"1.0.0"}`)
			tt.setup(t, outside, root)
			pkgs, err := discover(t, root)
			assertConfined(t, root, pkgs)
			var outsideErr *OutsideRootError
			if !errors.As(err, &outsideErr) {
				t.Fatalf("discovery must fail with *OutsideRootError, got %v", err)
			}
			entry := tt.entry
			if entry == "" {
				entry = outside
			}
			if !strings.Contains(err.Error(), entry) {
				t.Errorf("the error must name the entry %q: %v", entry, err)
			}
		})
	}
}

func TestPackageManifestSymlinkedOutsideIsRefused(t *testing.T) {
	outside, root := outsideAndRoot(t)
	writeFile(t, filepath.Join(outside, "package.json"), `{"name":"outside","version":"9.9.9"}`)
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["packages/*"]}`)
	writeFile(t, filepath.Join(root, "packages", "inside", "package.json"), `{"name":"inside","version":"1.0.0"}`)
	if err := os.MkdirAll(filepath.Join(root, "packages", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "package.json"), filepath.Join(root, "packages", "a", "package.json")); err != nil {
		t.Fatal(err)
	}

	pkgs, err := discover(t, root)
	for _, p := range pkgs {
		if p.Name == "outside" {
			t.Errorf("read the manifest outside the repository through %s", p.Path)
		}
	}
	var outsideErr *OutsideRootError
	if !errors.As(err, &outsideErr) || !strings.Contains(err.Error(), filepath.Join("packages", "a", "package.json")) {
		t.Fatalf("discovery must refuse packages/a/package.json by name, got %v", err)
	}
	if len(pkgs) != 1 || pkgs[0].Name != "inside" {
		t.Errorf("the package inside must still be listed, got %+v", pkgs)
	}
}

func TestPackagesInsideTheRepositoryAreNoError(t *testing.T) {
	_, root := outsideAndRoot(t)
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["./packages/*"]}`)
	writeFile(t, filepath.Join(root, "packages", "inside", "package.json"), `{"name":"inside","version":"1.0.0"}`)
	mustSymlink(t, "inside", filepath.Join(root, "packages", "alias"))
	pkgs, err := discover(t, root)
	if err != nil {
		t.Fatalf("a relative symlink that stays inside is no error: %v", err)
	}
	if len(pkgs) != 2 {
		t.Errorf("want inside and alias, got %d packages", len(pkgs))
	}
}

// A symlink that stays inside is followed whether it is written relative or absolute: the path is
// resolved once (fileutil canon) before os.Root sees it.
func TestAbsoluteSymlinkInsideIsFollowed(t *testing.T) {
	_, root := outsideAndRoot(t)
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["packages/*"]}`)
	writeFile(t, filepath.Join(root, "packages", "inside", "package.json"), `{"name":"inside","version":"1.0.0"}`)
	mustSymlink(t, filepath.Join(root, "packages", "inside", "package.json"), filepath.Join(root, "packages", "abs", "package.json"))
	pkgs, err := discover(t, root)
	if err != nil {
		t.Fatalf("an absolute symlink that stays inside is no error: %v", err)
	}
	if len(pkgs) != 2 {
		t.Errorf("want inside and abs, got %d packages", len(pkgs))
	}
}

// A manifest that exists but cannot be read is named in the error, not dropped in silence: a
// package left out without a word is a partial release.
func TestUnreadableManifestIsNamedNotDropped(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads files regardless of their mode")
	}
	_, root := outsideAndRoot(t)
	writeFile(t, filepath.Join(root, "package.json"), `{"name":"root","private":true,"workspaces":["packages/*"]}`)
	writeFile(t, filepath.Join(root, "packages", "inside", "package.json"), `{"name":"inside","version":"1.0.0"}`)
	locked := filepath.Join(root, "packages", "locked", "package.json")
	writeFile(t, locked, `{"name":"locked","version":"1.0.0"}`)
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	_, err := discover(t, root)
	if err == nil || !strings.Contains(err.Error(), filepath.Join("packages", "locked", "package.json")) {
		t.Fatalf("want the unreadable manifest named in the error, got %v", err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
