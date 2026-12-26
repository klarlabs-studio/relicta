package fileutil

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrOutsideRepository marks a refusal of a path, named by the repository, that leads outside it.
var ErrOutsideRepository = errors.New("leads outside the repository")

// RootFiles reads and writes files only inside one directory tree.
//
// It goes through os.Root, which resolves every path component, symlinks included, inside the
// opened directory: a path with "..", an absolute path elsewhere, or a symlink (to a file or a
// directory) that leads out of the tree fails, and there is no gap between checking a path and
// using it. Used for files whose names come from the repository being released or from its
// configuration, where "../other" or a symlinked manifest would otherwise make relicta read or
// rewrite files outside the checkout.
type RootFiles struct {
	root *os.Root
	dir  string // absolute and resolved (see canon); paths are made relative to it
}

// OpenRootFiles opens dir as the boundary for every later read and write.
func OpenRootFiles(dir string) (*RootFiles, error) {
	abs := canon(dir)
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", abs, err)
	}
	return &RootFiles{root: root, dir: abs}, nil
}

// Close releases the directory handle.
func (f *RootFiles) Close() error { return f.root.Close() }

// Dir returns the directory the files are confined to.
func (f *RootFiles) Dir() string { return f.dir }

// FS returns the tree as an fs.FS; like every other access, it cannot leave the directory.
func (f *RootFiles) FS() fs.FS { return f.root.FS() }

// Rel returns path relative to the directory, refusing one that lexically leaves it. Use
// filepath.ToSlash on the result to name it in FS().
func (f *RootFiles) Rel(path string) (string, error) { return f.rel(path) }

// rel turns path (absolute in any spelling, or relative to the directory) into the name os.Root
// expects: the resolved one (see canon), so a symlink that stays inside leads to its target and
// one that leaves is refused here. os.Root refuses anything that changes in between.
func (f *RootFiles) rel(path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.dir, path)
	}
	rel, err := filepath.Rel(f.dir, canon(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%s is outside %s", path, f.dir)
	}
	return rel, nil
}

// Escapes reports whether path leads outside the directory, in its text or through a symlink on
// the way. A path that does not exist is judged by the part of it that does: "linkdir/missing"
// escapes when linkdir is a symlink out. Used to tell a refused path apart from a missing one.
func (f *RootFiles) Escapes(path string) bool {
	rel, err := f.rel(path)
	if err != nil {
		return true
	}
	realDir := f.dir
	// Resolve the longest existing prefix; the missing rest cannot lead anywhere yet.
	existing := filepath.Join(f.dir, rel)
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing || len(parent) < len(f.dir) {
			return false
		}
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		// A dangling symlink: it points somewhere that does not exist, so nothing is read or
		// written through it, but it is not inside either.
		return true
	}
	inside, err := filepath.Rel(realDir, resolved)
	return err != nil || !filepath.IsLocal(inside) && inside != "."
}

// ReadFile reads a file inside the directory.
func (f *RootFiles) ReadFile(path string) ([]byte, error) {
	rel, err := f.rel(path)
	if err != nil {
		return nil, err
	}
	data, err := f.root.ReadFile(rel)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return data, nil
}

// Stat stats a file inside the directory, following symlinks that stay inside it.
func (f *RootFiles) Stat(path string) (os.FileInfo, error) {
	rel, err := f.rel(path)
	if err != nil {
		return nil, err
	}
	return f.root.Stat(rel)
}

// OpenAppend opens a file inside the directory for appending, creating it with perm if missing.
func (f *RootFiles) OpenAppend(path string, perm os.FileMode) (*os.File, error) {
	rel, err := f.rel(path)
	if err != nil {
		return nil, err
	}
	return f.root.OpenFile(rel, os.O_CREATE|os.O_WRONLY|os.O_APPEND, perm)
}

// MkdirAll creates a directory and its parents inside the directory; a component that is a
// symlink leading out fails.
func (f *RootFiles) MkdirAll(path string, perm os.FileMode) error {
	rel, err := f.rel(path)
	if err != nil {
		return err
	}
	return f.root.MkdirAll(rel, perm)
}

// WriteFile replaces a file inside the directory atomically: the content goes to a temporary
// file next to it, which is then renamed over it. A symlink that stays inside is written through:
// its target is replaced and the link kept. One that leads out is refused, not replaced. An
// existing file keeps its mode, as with os.WriteFile; perm applies to a new one.
func (f *RootFiles) WriteFile(path string, data []byte, perm os.FileMode) error {
	rel, err := f.rel(path)
	if err != nil {
		return err
	}
	// Stat follows symlinks through the root: an existing target that leads outside fails here,
	// before anything is written.
	keep := false
	if info, err := f.root.Stat(rel); err == nil {
		perm, keep = info.Mode().Perm(), true
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("write %s: %w", path, err)
	}

	tmp, err := tempName(rel)
	if err != nil {
		return err
	}
	file, err := f.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	renamed := false
	defer func() {
		if !renamed {
			_ = f.root.Remove(tmp)
		}
	}()
	// OpenFile applies the umask: an existing file's mode wider than it (0664 under 022) would
	// come back narrower. Set it explicitly.
	if keep {
		if err := file.Chmod(perm); err != nil {
			_ = file.Close()
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := f.root.Rename(tmp, rel); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	renamed = true
	return nil
}

func tempName(rel string) (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("temporary name: %w", err)
	}
	return filepath.Join(filepath.Dir(rel), "."+filepath.Base(rel)+".tmp-"+hex.EncodeToString(b[:])), nil
}

// RequireTreeInside reports an error naming the first entry of the tree at rel (relative to root)
// that leads outside root through a symlink: rel itself or anything below it. A missing tree is
// fine.
//
// For relicta's own state (.relicta): stores open files under it by fixed names, so a committed
// symlink anywhere in the tree would redirect their writes out of the repository. Checking the
// tree once before a store opens is enough for content that comes from a checkout; it does not
// defend against a process racing relicta on the same machine.
func RequireTreeInside(root, rel string) error {
	files, err := OpenRootFiles(root)
	if err != nil {
		return err
	}
	defer func() { _ = files.Close() }()

	top := filepath.Join(files.Dir(), rel)
	if _, err := os.Lstat(top); os.IsNotExist(err) {
		if files.Escapes(top) {
			return outsideError(files, top)
		}
		return nil
	}
	if files.Escapes(top) {
		return outsideError(files, top)
	}
	return filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 && files.Escapes(path) {
			return outsideError(files, path)
		}
		return nil
	})
}

func outsideError(files *RootFiles, path string) error {
	name := path
	if rel, err := filepath.Rel(files.Dir(), path); err == nil {
		name = rel
	}
	return fmt.Errorf("%s %w %s through a symlink; relicta keeps its state inside the "+
		"repository only", name, ErrOutsideRepository, files.Dir())
}

// canon is the one place where a path is put in a single spelling: absolute, with every symlink
// in its longest existing prefix resolved, and the part that does not exist yet appended as
// written. The same directory reached as /tmp/x and as /private/tmp/x (git reports one, a shell's
// $PWD the other) then compares equal. It only names paths; access still goes through os.Root.
func canon(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	rest := ""
	for cur := abs; ; {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// RelInside reports path relative to dir, and whether it lies inside dir, comparing both in their
// resolved spelling (see canon).
func RelInside(dir, path string) (string, bool) {
	rel, err := filepath.Rel(canon(dir), canon(path))
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return rel, true
}
