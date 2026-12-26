//go:build unix

package workspace

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// The outside manifest is a named pipe: opening it for reading blocks until a writer comes, so
// discovery only finishes if it refuses the entry before it reads anything there.
func TestDiscoveryReadsNothingOutsideTheRoot(t *testing.T) {
	cases := map[string]string{
		"npm workspaces ../": `{"name":"root","private":true,"workspaces":["../outside"]}`,
		"symlinked dir":      `{"name":"root","private":true,"workspaces":["packages/*"]}`,
		"symlinked manifest": `{"name":"root","private":true,"workspaces":["packages/*"]}`,
	}
	for name, rootJSON := range cases {
		t.Run(name, func(t *testing.T) {
			outside, root := outsideAndRoot(t)
			writeFile(t, filepath.Join(root, "package.json"), rootJSON)
			writeFile(t, filepath.Join(outside, "keep"), "")
			if err := syscall.Mkfifo(filepath.Join(outside, "package.json"), 0o644); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "symlinked dir":
				mustSymlink(t, outside, filepath.Join(root, "packages", "link"))
			case "symlinked manifest":
				mustSymlink(t, filepath.Join(outside, "package.json"), filepath.Join(root, "packages", "a", "package.json"))
			}

			done := make(chan error, 1)
			go func() {
				_, err := discover(t, root)
				done <- err
			}()
			select {
			case err := <-done:
				var outsideErr *OutsideRootError
				if !errors.As(err, &outsideErr) {
					t.Fatalf("want *OutsideRootError, got %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("discovery blocked opening the manifest outside the repository")
			}
		})
	}
}
