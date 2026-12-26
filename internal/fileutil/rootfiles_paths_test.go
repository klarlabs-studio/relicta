package fileutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openRoot(t *testing.T, root string) *RootFiles {
	t.Helper()
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// Appending and creating directories are refused outside the root like reads and writes.
func TestRootFiles_AppendAndMkdirRefuseOutside(t *testing.T) {
	root, outside := rootAndOutside(t)
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	f := openRoot(t, root)

	for _, p := range []string{"../outside/log", filepath.Join(outside, "log")} {
		if file, err := f.OpenAppend(p, 0o644); err == nil {
			_ = file.Close()
			t.Errorf("OpenAppend(%q) opened a file outside the root", p)
		}
		if err := f.MkdirAll(p, 0o755); err == nil {
			t.Errorf("MkdirAll(%q) created a directory outside the root", p)
		}
	}
	if file, err := f.OpenAppend("linkdir/log", 0o644); err == nil {
		_ = file.Close()
		t.Error("OpenAppend through a symlink out of the root succeeded")
	}
	if err := f.MkdirAll("linkdir/sub", 0o755); err == nil {
		t.Error("MkdirAll through a symlink out of the root succeeded")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("something was created outside the root: %v", entries)
	}
}

// A failed write leaves the file as it was and no temporary file behind.
func TestRootFiles_WriteFileFailuresLeaveNothingBehind(t *testing.T) {
	root, _ := rootAndOutside(t)
	f := openRoot(t, root)

	t.Run("a parent that is a file", func(t *testing.T) {
		mustWrite(t, filepath.Join(root, "plain"), "x")
		err := f.WriteFile("plain/child", []byte("y"), 0o644)
		if err == nil || !strings.Contains(err.Error(), "plain/child") {
			t.Fatalf("want an error naming the path, got %v", err)
		}
	})
	t.Run("a directory in the target's place", func(t *testing.T) {
		dir := filepath.Join(root, "taken")
		if err := os.MkdirAll(filepath.Join(dir, "inner"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := f.WriteFile("taken", []byte("y"), 0o644); err == nil {
			t.Fatal("WriteFile replaced a directory")
		}
		assertNoTemporaryFiles(t, root)
	})
	t.Run("a directory that cannot be written", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		dir := filepath.Join(root, "locked")
		if err := os.Mkdir(dir, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		if err := f.WriteFile("locked/new.txt", []byte("y"), 0o644); err == nil {
			t.Fatal("WriteFile wrote into a read-only directory")
		}
	})
}

func assertNoTemporaryFiles(t *testing.T, root string) {
	t.Helper()
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && strings.Contains(d.Name(), ".tmp-") {
			t.Errorf("temporary file left behind: %s", path)
		}
		return nil
	})
}

func TestRootFiles_EscapesEdgeCases(t *testing.T) {
	t.Run("a dangling symlink is not inside", func(t *testing.T) {
		root, outside := rootAndOutside(t)
		if err := os.Symlink(filepath.Join(outside, "missing", "target"), filepath.Join(root, "dangling")); err != nil {
			t.Fatal(err)
		}
		if !openRoot(t, root).Escapes("dangling") {
			t.Fatal("a dangling symlink counted as inside")
		}
	})
	t.Run("a root that was removed holds nothing outside", func(t *testing.T) {
		root, _ := rootAndOutside(t)
		f := openRoot(t, root)
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if f.Escapes("pkg/missing") {
			t.Fatal("a path under a removed root counted as outside")
		}
	})
}

func TestRequireTreeInside_EdgeCases(t *testing.T) {
	t.Run("a missing root is an error", func(t *testing.T) {
		root, _ := rootAndOutside(t)
		if err := RequireTreeInside(filepath.Join(root, "absent"), ".relicta"); err == nil {
			t.Fatal("want an error for a missing root")
		}
	})
	t.Run("a missing tree under a symlink out is refused", func(t *testing.T) {
		root, outside := rootAndOutside(t)
		if err := os.Symlink(outside, filepath.Join(root, "state")); err != nil {
			t.Fatal(err)
		}
		err := RequireTreeInside(root, filepath.Join("state", "missing"))
		if !errors.Is(err, ErrOutsideRepository) {
			t.Fatalf("want ErrOutsideRepository, got %v", err)
		}
	})
	t.Run("an unreadable directory in the tree is reported", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		root, _ := rootAndOutside(t)
		locked := filepath.Join(root, ".relicta", "locked")
		if err := os.MkdirAll(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
		if err := RequireTreeInside(root, ".relicta"); err == nil {
			t.Fatal("an unreadable directory in the tree was not reported")
		}
	})
}
