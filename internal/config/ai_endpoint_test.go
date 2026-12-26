package config

import (
	"testing"
)

// The way out of the endpoint refusal is the environment: RELICTA_AI_BASE_URL must reach the
// config even when no config file names ai.base_url.
func TestLoad_AIBaseURLFromTheEnvironmentAlone(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("RELICTA_AI_BASE_URL", "https://llm.internal.example/v1")
	cfg, err := LoadFromDirectory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AI.BaseURL != "https://llm.internal.example/v1" {
		t.Fatalf("ai.base_url from the environment = %q", cfg.AI.BaseURL)
	}
}

// A key expanded from the environment is the operator's, whoever wrote the reference.
func TestLoad_APIKeyFromAnEnvironmentReferenceIsMarked(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("RELICTA_AI_API_KEY", "${MY_PROVIDER_KEY}")
	t.Setenv("MY_PROVIDER_KEY", "sk-from-env-not-real-0000000000")
	cfg, err := LoadFromDirectory(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AI.APIKeyFromEnvironment || cfg.AI.APIKey != "sk-from-env-not-real-0000000000" {
		t.Fatalf("key from the environment not marked: from-env=%v", cfg.AI.APIKeyFromEnvironment)
	}
}
