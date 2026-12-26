package workspace

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// OutsideRootError lists workspace entries that lead outside the repository root.
//
// Package paths come from files in the repository being released (go.work `use` entries,
// pnpm-workspace.yaml and package.json workspace globs, Cargo.toml members) and from the
// operator's monorepo.package_paths. Relicta reads manifests at those paths and bump writes
// versions into them, so an entry such as "../other", an absolute path, a package directory that
// is a symlink to somewhere else, or a manifest that is one, would have it read and rewrite files
// outside the checkout. Discovery refuses them by name instead of leaving the package out in
// silence: a release tool that drops a package without failing can release half of a workspace.
// Callers that only list packages may report the error as a warning and use the packages that
// were found inside.
type OutsideRootError struct {
	// Entries names each refused entry with the path it led to.
	Entries []string
}

func (e *OutsideRootError) Error() string {
	return fmt.Sprintf("workspace entries lead outside the repository root, so relicta will not read "+
		"or version them: %s (packages must live inside the repository; remove the entry or move "+
		"the package in)", strings.Join(e.Entries, "; "))
}

// PackageScan is how discovery looks at the repository: every package directory is checked to be
// inside the root before anything in it is read, and every manifest is read through os.Root on
// the root, so a symlink cannot lead a read out between the check and the read.
type PackageScan struct {
	root    string
	files   *fileutil.RootFiles
	refused []string
	seen    map[string]bool
}

// NewPackageScan opens the repository root for a discovery run. Close it when done.
func NewPackageScan(root string) (*PackageScan, error) {
	files, err := fileutil.OpenRootFiles(root)
	if err != nil {
		return nil, err
	}
	return &PackageScan{root: files.Dir(), files: files, seen: map[string]bool{}}, nil
}

// Close releases the root.
func (s *PackageScan) Close() error { return s.files.Close() }

// Root is the absolute repository root.
func (s *PackageScan) Root() string { return s.root }

// Pattern reports whether a configured entry (a glob or a path, relative to the root) may be
// expanded at all. One that is absolute or climbs out with ".." is refused before it is globbed,
// so nothing outside is even listed.
func (s *PackageScan) Pattern(entry string) bool {
	if filepath.IsLocal(filepath.FromSlash(strings.TrimPrefix(entry, "./"))) {
		return true
	}
	s.refuse(fmt.Sprintf("%q is not a path inside the repository", entry))
	return false
}

// Dir reports whether dir, a match of entry, is inside the root once symlinks are resolved.
func (s *PackageScan) Dir(entry, dir string) bool {
	if !s.files.Escapes(dir) {
		return true
	}
	s.refuse(fmt.Sprintf("%q matched %s, which resolves outside the repository", entry, s.display(dir)))
	return false
}

// ReadFile reads a manifest inside the root. ok is false when there is nothing to read there. A
// manifest that leads outside the root is not read, and like any other manifest that exists but
// cannot be read, it is recorded against entry rather than skipped: a package left out in silence
// is a partial release.
func (s *PackageScan) ReadFile(entry, path string) (data []byte, ok bool) {
	data, err := s.files.ReadFile(path)
	switch {
	case err == nil:
		return data, true
	case s.files.Escapes(path):
		s.refuse(fmt.Sprintf("%q matched %s, which resolves outside the repository", entry, s.display(path)))
	case !errors.Is(err, fs.ErrNotExist):
		s.refuse(fmt.Sprintf("%q matched %s, which cannot be read inside the repository: %v", entry, s.display(path), errors.Unwrap(err)))
	}
	return nil, false
}

// Stat stats a path inside the root, following only symlinks that stay inside.
func (s *PackageScan) Stat(path string) (os.FileInfo, error) { return s.files.Stat(path) }

// Err returns an *OutsideRootError naming every refused entry, or nil.
func (s *PackageScan) Err() error {
	if len(s.refused) == 0 {
		return nil
	}
	return &OutsideRootError{Entries: append([]string(nil), s.refused...)}
}

func (s *PackageScan) refuse(msg string) {
	if !s.seen[msg] {
		s.seen[msg] = true
		s.refused = append(s.refused, msg)
	}
}

// display shows a path relative to the root when it is absolute, as configured otherwise.
func (s *PackageScan) display(path string) string {
	if filepath.IsAbs(path) {
		if rel, err := filepath.Rel(s.root, path); err == nil {
			return rel
		}
	}
	return path
}
