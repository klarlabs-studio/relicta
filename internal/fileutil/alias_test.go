package fileutil

import (
	"os"
	"path/filepath"
	"testing"
)

// aliasedRepo returns the same directory twice: once as git reports it (symlinks resolved) and
// once through a symlinked folder, the way a shell's $PWD can name it (/tmp/x vs /private/tmp/x).
func aliasedRepo(t *testing.T) (resolved, alias string) {
	t.Helper()
	base := t.TempDir()
	resolvedBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	resolved = filepath.Join(resolvedBase, "repo")
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		t.Fatal(err)
	}
	alias = filepath.Join(resolvedBase, "alias")
	if err := os.Symlink(resolved, alias); err != nil {
		t.Fatal(err)
	}
	return resolved, alias
}

// Point 1: one directory named two ways is still one directory, whichever way the root and the
// path are spelled.
func TestRootFiles_RepositoryReachedThroughASymlinkedFolder(t *testing.T) {
	resolved, alias := aliasedRepo(t)
	mustWrite(t, filepath.Join(resolved, "CHANGELOG.md"), "# Changelog\n")

	for _, c := range []struct{ root, path string }{
		{resolved, filepath.Join(alias, "CHANGELOG.md")},
		{alias, filepath.Join(resolved, "CHANGELOG.md")},
		{alias, filepath.Join(alias, "CHANGELOG.md")},
	} {
		f, err := OpenRootFiles(c.root)
		if err != nil {
			t.Fatal(err)
		}
		if f.Escapes(c.path) {
			t.Errorf("root %s: %s reported outside", c.root, c.path)
		}
		if _, err := f.ReadFile(c.path); err != nil {
			t.Errorf("root %s: read %s: %v", c.root, c.path, err)
		}
		if err := f.WriteFile(c.path, []byte("# Changelog\n\nnew\n"), 0o644); err != nil {
			t.Errorf("root %s: write %s: %v", c.root, c.path, err)
		}
		_ = f.Close()
	}
	if rel, ok := RelInside(alias, filepath.Join(resolved, "x")); !ok || rel != "x" {
		t.Errorf("RelInside(alias, resolved/x) = %q, %v", rel, ok)
	}
	if _, ok := RelInside(resolved, filepath.Join(alias, "..", "elsewhere")); ok {
		t.Error("a path that leaves the directory must not count as inside")
	}
}

// Point 2: a symlink that stays inside is written through and kept; one that leaves is refused.
func TestRootFiles_WriteFollowsLinksThatStayInside(t *testing.T) {
	root, outside := rootAndOutside(t)
	mkdir(t, root, "docs")
	mustWrite(t, filepath.Join(root, "docs", "CHANGELOG.md"), "old\n")
	mustLink(t, filepath.Join("docs", "CHANGELOG.md"), filepath.Join(root, "CHANGELOG.md"))
	mustWrite(t, filepath.Join(outside, "x.md"), "keep\n")
	mustLink(t, filepath.Join(outside, "x.md"), filepath.Join(root, "OUT.md"))

	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte("new\n"), 0o644); err != nil {
		t.Fatalf("write through an in-repository link: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(root, "CHANGELOG.md")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("the link was replaced by a file")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "docs", "CHANGELOG.md")); string(got) != "new\n" {
		t.Errorf("the link's target was not written: %q", got)
	}
	if err := f.WriteFile(filepath.Join(root, "OUT.md"), []byte("x"), 0o644); err == nil {
		t.Error("wrote through a link that leaves the directory")
	}
	if got, _ := os.ReadFile(filepath.Join(outside, "x.md")); string(got) != "keep\n" {
		t.Errorf("the file outside changed: %q", got)
	}
}

// Point 3: an existing file keeps its mode, as with os.WriteFile; a new one gets perm.
func TestRootFiles_WriteKeepsAnExistingFilesMode(t *testing.T) {
	root, _ := rootAndOutside(t)
	path := filepath.Join(root, "pkg", "package.json")
	mustWrite(t, path, "{}")
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.WriteFile(path, []byte(`{"v":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode changed to %v, want 0600 kept", fi.Mode().Perm())
	}
	fresh := filepath.Join(root, "pkg", "new.json")
	if err := f.WriteFile(fresh, []byte("{}"), 0o640); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(fresh); fi.Mode().Perm() != 0o640 {
		t.Errorf("a new file got %v, want 0640", fi.Mode().Perm())
	}
}
