package versioning

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
	"github.com/relicta-tech/relicta/v4/internal/domain/version"
)

// versioning.version_files names files relative to the repository root, and the lexical check
// already refuses "../". A file that is a symlink out of the repository, or one reached through
// a symlinked directory, must be refused as well, for reading and for writing.
func TestVersionFiles_RefuseSymlinksOutOfTheRepository(t *testing.T) {
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root := filepath.Join(base, "repo")
	outside := filepath.Join(base, "other")
	for _, d := range []string{root, outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	secret := filepath.Join(outside, "VERSION")
	if err := os.WriteFile(secret, []byte("9.9.9\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, "VERSION")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"VERSION", "linked/VERSION"} {
		t.Run(path, func(t *testing.T) {
			target := config.VersionTarget{Path: path}
			if _, err := ReadCurrentVersion(root, target); err == nil {
				t.Error("read a version file outside the repository")
			}
			if _, err := NewVersionFileWriter(root).Apply([]config.VersionTarget{target}, version.MustParse("2.0.0")); err == nil {
				t.Error("wrote a version file outside the repository")
			}
			if got, _ := os.ReadFile(secret); string(got) != "9.9.9\n" {
				t.Fatalf("the file outside the repository changed: %q", got)
			}
		})
	}
}
