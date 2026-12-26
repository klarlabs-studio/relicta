package persistence

import (
	"github.com/relicta-tech/relicta/v4/internal/config"
	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// stateDir is where the file and SQLite backends keep relicta's state, under the repository root.
const stateDir = ".relicta"

// requireStateInside refuses to open a file or SQLite store when the repository's .relicta tree,
// or anything in it, is a symlink leading outside the repository. Those stores write by fixed
// names under it, so such a symlink, committed to the repository, would redirect relicta's state
// writes out of the checkout. Postgres keeps nothing there.
func requireStateInside(backend config.PersistenceBackend, repoRoot string) error {
	if repoRoot == "" || backend == config.BackendPostgres {
		return nil
	}
	return fileutil.RequireTreeInside(repoRoot, stateDir)
}
