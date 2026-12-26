package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/relicta-tech/relicta/v4/internal/cgp/policy/dsl"
	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// repoFiles opens the repository the working directory is in, for reading and writing the files
// its configuration names: those stay inside the repository.
func repoFiles(ctx context.Context) (*fileutil.RootFiles, error) {
	files, err := fileutil.OpenRootFiles(repositoryRoot(ctx))
	if err != nil {
		return nil, fmt.Errorf("open repository root: %w", err)
	}
	return files, nil
}

// outsideRepository names a policy directory that leads outside the repository.
func outsideRepository(dir string, err error) error {
	if errors.Is(err, dsl.ErrOutsideRepository) {
		return fmt.Errorf("%q: %w", dir, err)
	}
	return nil
}
