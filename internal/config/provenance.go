package config

import (
	"os"

	"github.com/relicta-tech/relicta/v4/internal/fileutil"
)

// RepositoryNames reports whether the setting read from envKey's config key was named by the
// repository at repoRoot: it came from a config file inside that repository and the environment
// does not override it. Paths the repository names are read and written inside it only; the
// environment, flags and the operator's own config files outside the repository are the
// operator's.
//
// Both sides are compared resolved (fileutil.RelInside): the config file's path comes from the
// working directory, the root from git, and the two spell the same folder differently when it
// is reached through a symlink.
func (c *Config) RepositoryNames(repoRoot, envKey string) bool {
	if c == nil || c.SourceFile == "" || repoRoot == "" {
		return false
	}
	if _, set := os.LookupEnv(envKey); set {
		return false
	}
	_, inside := fileutil.RelInside(repoRoot, c.SourceFile)
	return inside
}
