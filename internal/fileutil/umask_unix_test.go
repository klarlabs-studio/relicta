//go:build unix

package fileutil

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// OpenFile applies the process umask, so a kept mode wider than the umask allows (0664 under 022)
// came back narrower. The kept mode is set on the temporary file explicitly.
func TestRootFiles_WriteKeepsAGroupWritableModeUnderUmask022(t *testing.T) {
	old := syscall.Umask(0o022)
	t.Cleanup(func() { syscall.Umask(old) })

	root, _ := rootAndOutside(t)
	path := filepath.Join(root, "pkg", "package.json")
	mustWrite(t, path, "{}")
	if err := os.Chmod(path, 0o664); err != nil {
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
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o664 {
		t.Errorf("mode %v after write, want 0664 kept", fi.Mode().Perm())
	}
}
