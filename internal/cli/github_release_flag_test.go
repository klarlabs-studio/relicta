package cli

import (
	"os"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/plugin/builtin/githubrelease"
)

func TestGitHubReleaseFlagSwitchesTheBuiltInStepOn(t *testing.T) {
	t.Setenv(githubrelease.EnvLocal, "")

	applyGitHubReleaseFlag(false)
	if got := os.Getenv(githubrelease.EnvLocal); got != "" {
		t.Fatalf("without the flag %s = %q, want unset", githubrelease.EnvLocal, got)
	}

	applyGitHubReleaseFlag(true)
	if got := os.Getenv(githubrelease.EnvLocal); got != "true" {
		t.Fatalf("with the flag %s = %q, want true", githubrelease.EnvLocal, got)
	}

	if rootCmd.PersistentFlags().Lookup("github-release") == nil {
		t.Fatal("the --github-release flag is not defined")
	}
}
