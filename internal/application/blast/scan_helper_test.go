package blast

import (
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/domain/workspace"
)

// scanFor opens a discovery scan rooted at dir for tests that call a detector directly.
func scanFor(t *testing.T, dir string) *workspace.PackageScan {
	t.Helper()
	scan, err := workspace.NewPackageScan(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = scan.Close() })
	return scan
}
