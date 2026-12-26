package fileutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rootAndOutside(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	if r, err := filepath.EvalSymlinks(base); err == nil {
		base = r
	}
	root = filepath.Join(base, "repo")
	outside = filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(root, "pkg"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, outside
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRootFiles_ReadAndWriteInside(t *testing.T) {
	root, _ := rootAndOutside(t)
	mustWrite(t, filepath.Join(root, "pkg", "package.json"), `{"version":"1.0.0"}`)
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	for _, p := range []string{"pkg/package.json", filepath.Join(root, "pkg", "package.json")} {
		data, err := f.ReadFile(p)
		if err != nil || string(data) != `{"version":"1.0.0"}` {
			t.Fatalf("ReadFile(%q) = %q, %v", p, data, err)
		}
	}
	if err := f.WriteFile(filepath.Join(root, "pkg", "package.json"), []byte(`{"version":"1.1.0"}`), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "pkg", "package.json"))
	if string(got) != `{"version":"1.1.0"}` {
		t.Fatalf("content after write = %q", got)
	}
	if info, err := f.Stat("pkg/package.json"); err != nil || info.Size() == 0 {
		t.Fatalf("Stat: %v", err)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "pkg"))
	if len(entries) != 1 {
		t.Fatalf("the atomic write left a temporary file behind: %v", entries)
	}
}

func TestRootFiles_RefusesEverythingOutside(t *testing.T) {
	root, outside := rootAndOutside(t)
	secret := filepath.Join(outside, "package.json")
	mustWrite(t, secret, `{"version":"9.9.9"}`)
	if err := os.Symlink(secret, filepath.Join(root, "pkg", "linked.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	for _, p := range []string{
		"../outside/package.json",
		secret,
		"pkg/linked.json",
		"linkdir/package.json",
		filepath.Join(root, "linkdir", "package.json"),
	} {
		if _, err := f.ReadFile(p); err == nil {
			t.Errorf("ReadFile(%q) read outside the root", p)
		}
		if err := f.WriteFile(p, []byte("x"), 0o644); err == nil {
			t.Errorf("WriteFile(%q) wrote outside the root", p)
		}
	}
	if got, _ := os.ReadFile(secret); string(got) != `{"version":"9.9.9"}` {
		t.Fatalf("the file outside the root changed: %q", got)
	}
	if fi, err := os.Lstat(filepath.Join(root, "pkg", "linked.json")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("a refused write replaced the symlink: %v", err)
	}
}

func TestRootFiles_ErrorsNameThePath(t *testing.T) {
	root, _ := rootAndOutside(t)
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, err = f.ReadFile("../outside/package.json")
	if err == nil || !strings.Contains(err.Error(), "outside/package.json") {
		t.Fatalf("error should name the path, got %v", err)
	}
}

func TestRootFiles_Escapes(t *testing.T) {
	root, outside := rootAndOutside(t)
	mustWrite(t, filepath.Join(outside, "package.json"), "{}")
	mustWrite(t, filepath.Join(root, "pkg", "package.json"), "{}")
	if err := os.Symlink(filepath.Join(outside, "package.json"), filepath.Join(root, "pkg", "linked.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "pkg"), filepath.Join(root, "innerlink")); err != nil {
		t.Fatal(err)
	}
	f, err := OpenRootFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	for path, want := range map[string]bool{
		"pkg":                    false,
		"pkg/package.json":       false,
		"innerlink/package.json": false,
		"pkg/missing.json":       false,
		"pkg/linked.json":        true,
		"linkdir":                true,
		"linkdir/package.json":   true,
		"../outside":             true,
		outside:                  true,
		filepath.Join(root, "linkdir", "missing"): true,
	} {
		if got := f.Escapes(path); got != want {
			t.Errorf("Escapes(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestRequireTreeInside(t *testing.T) {
	cases := map[string]struct {
		setup func(t *testing.T, root, outside string)
		want  string // substring of the error naming the entry; "" for no error
	}{
		"missing tree": {func(t *testing.T, root, outside string) {}, ""},
		"plain tree": {func(t *testing.T, root, outside string) {
			mustWrite(t, mkdir(t, root, ".relicta", "releases")+"/run.json", "{}")
		}, ""},
		"tree is a symlink out": {func(t *testing.T, root, outside string) {
			mustLink(t, outside, filepath.Join(root, ".relicta"))
		}, ".relicta"},
		"subdir is a symlink out": {func(t *testing.T, root, outside string) {
			mkdir(t, root, ".relicta")
			mustLink(t, outside, filepath.Join(root, ".relicta", "governance"))
		}, filepath.Join(".relicta", "governance")},
		"file deep inside is a symlink out": {func(t *testing.T, root, outside string) {
			dir := mkdir(t, root, ".relicta", "releases", "r1")
			mustWrite(t, filepath.Join(outside, "x"), "")
			mustLink(t, filepath.Join(outside, "x"), filepath.Join(dir, "state.json"))
		}, filepath.Join(".relicta", "releases", "r1", "state.json")},
		"symlink that stays inside": {func(t *testing.T, root, outside string) {
			mkdir(t, root, "elsewhere")
			mkdir(t, root, ".relicta")
			mustLink(t, filepath.Join(root, "elsewhere"), filepath.Join(root, ".relicta", "cache"))
		}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, outside := rootAndOutside(t)
			c.setup(t, root, outside)
			err := RequireTreeInside(root, ".relicta")
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
				t.Fatalf("want an error naming %s, got %v", c.want, err)
			}
		})
	}
}

func mkdir(t *testing.T, parts ...string) string {
	t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func mustLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
