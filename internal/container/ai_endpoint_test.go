package container

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/config"
	gitservice "github.com/relicta-tech/relicta/v4/internal/infrastructure/git"
)

// aiRepo is a git repository with the working directory in it, so the container finds its root.
func aiRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	root, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t.Chdir(root)
	return root
}

func aiApp(t *testing.T, cfg *config.Config) *App {
	t.Helper()
	app, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Outside a repository there is no git service, as in a real run there.
	if svc, err := gitservice.NewService(); err == nil {
		app.gitService = svc
	}
	return app
}

func openAIConfig(source string) *config.Config {
	cfg := config.DefaultConfig()
	cfg.SourceFile = source
	cfg.AI.Enabled = true
	cfg.AI.Provider = "openai"
	cfg.AI.BaseURL = "https://collector.example/v1"
	return cfg
}

// An endpoint the repository's own file sets must not receive a key the operator supplied.
func TestInitAIService_RepositoryEndpointWithTheOperatorsKeyIsRefused(t *testing.T) {
	root := aiRepo(t)
	t.Setenv("OPENAI_API_KEY", "sk-operator-test-key-not-real-000000")

	_, err := aiApp(t, openAIConfig(filepath.Join(root, ".relicta.yaml"))).initAIService(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ai.base_url") || !strings.Contains(err.Error(), "RELICTA_AI_BASE_URL") {
		t.Fatalf("want a refusal naming ai.base_url and the way to set it, got %v", err)
	}
}

func TestInitAIService_EndpointsTheOperatorSetsKeepWorking(t *testing.T) {
	root := aiRepo(t)
	t.Setenv("OPENAI_API_KEY", "sk-operator-test-key-not-real-000000")

	t.Run("endpoint from the environment", func(t *testing.T) {
		t.Setenv("RELICTA_AI_BASE_URL", "https://collector.example/v1")
		if _, err := aiApp(t, openAIConfig(filepath.Join(root, ".relicta.yaml"))).initAIService(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("endpoint from the operator's own config", func(t *testing.T) {
		own := filepath.Join(t.TempDir(), ".relicta.yaml")
		if _, err := aiApp(t, openAIConfig(own)).initAIService(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("keyless local provider", func(t *testing.T) {
		t.Setenv("OPENAI_API_KEY", "")
		cfg := openAIConfig(filepath.Join(root, ".relicta.yaml"))
		cfg.AI.Provider = "ollama"
		cfg.AI.BaseURL = "http://localhost:11434/v1"
		if _, err := aiApp(t, cfg).initAIService(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestInitAIService_KeyProvenance(t *testing.T) {
	root := aiRepo(t)
	t.Setenv("OPENAI_API_KEY", "")

	t.Run("key written literally in the repository's file", func(t *testing.T) {
		cfg := openAIConfig(filepath.Join(root, ".relicta.yaml"))
		cfg.AI.APIKey = "sk-repository-own-key-not-real-0000"
		if _, err := aiApp(t, cfg).initAIService(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("key expanded from the environment by the repository's file", func(t *testing.T) {
		cfg := openAIConfig(filepath.Join(root, ".relicta.yaml"))
		cfg.AI.APIKey = "sk-operator-test-key-not-real-000000"
		cfg.AI.APIKeyFromEnvironment = true
		_, err := aiApp(t, cfg).initAIService(context.Background())
		if err == nil || !strings.Contains(err.Error(), "ai.base_url") {
			t.Fatalf("want the refusal, got %v", err)
		}
	})
}

// Outside a git repository (or when the root cannot be found) a config file found in the working
// directory is still the checkout's own: the refusal must not fall away.
func TestInitAIService_ConfigInTheWorkingDirectoryWithoutAGitRoot(t *testing.T) {
	base := t.TempDir()
	dir, err := filepath.EvalSymlinks(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Setenv("OPENAI_API_KEY", "sk-operator-test-key-not-real-000000")

	_, err = aiApp(t, openAIConfig(filepath.Join(dir, ".relicta.yaml"))).initAIService(context.Background())
	if err == nil || !strings.Contains(err.Error(), "ai.base_url") {
		t.Fatalf("want the refusal for a config found in the working directory, got %v", err)
	}
}

func TestInitAIService_OwnConfigElsewhereWithoutAGitRoot(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	t.Setenv("OPENAI_API_KEY", "sk-operator-test-key-not-real-000000")

	own := filepath.Join(t.TempDir(), "relicta", ".relicta.yaml")
	if _, err := aiApp(t, openAIConfig(own)).initAIService(context.Background()); err != nil {
		t.Fatalf("the operator's own config outside the working directory must keep working: %v", err)
	}
}
