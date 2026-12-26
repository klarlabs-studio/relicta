package manager

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRegistryService_NoRegistryUnlessTheOperatorAddsOne(t *testing.T) {
	service := NewRegistryService(t.TempDir(), t.TempDir())

	if got := service.ListRegistries(); len(got) != 0 {
		t.Fatalf("expected no registry by default, got %+v", got)
	}
	reg, err := service.Fetch(context.Background(), true)
	if err != nil {
		t.Fatalf("Fetch with no registry: %v", err)
	}
	if len(reg.Plugins) != 0 {
		t.Fatalf("expected no plugins without a registry, got %d", len(reg.Plugins))
	}
}

// The registry URLs relicta used to add by itself are dropped from a saved
// configuration, and the file is rewritten without them. The operator's own
// registries stay.
func TestRegistryService_DropsTheOldBuiltInRegistries(t *testing.T) {
	configDir := t.TempDir()
	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "official", URL: "https://raw.githubusercontent.com/relicta-tech/relicta/main/plugins/registry.yaml", Priority: 1000, Enabled: true},
		{Name: "old", URL: "https://raw.githubusercontent.com/felixgeelhaar/relicta/main/plugins/registry.yaml", Priority: 900, Enabled: true},
		{Name: "older", URL: "https://raw.githubusercontent.com/felixgeelhaar/release-pilot/main/plugins/registry.yaml", Priority: 800, Enabled: true},
		{Name: "company", URL: "https://plugins.example.com/registry.yaml", Priority: 100, Enabled: true},
	})

	service := NewRegistryService(configDir, t.TempDir())
	got := service.ListRegistries()
	if len(got) != 1 || got[0].Name != "company" {
		t.Fatalf("registries after load = %+v, want only company", got)
	}

	data, err := os.ReadFile(filepath.Join(configDir, RegistryConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, old := range []string{"relicta-tech/relicta", "felixgeelhaar/relicta", "felixgeelhaar/release-pilot"} {
		if strings.Contains(string(data), old) {
			t.Errorf("saved config still names %s:\n%s", old, data)
		}
	}
	if !strings.Contains(string(data), "plugins.example.com") {
		t.Errorf("saved config lost the operator's registry:\n%s", data)
	}
}

func TestRegistryService_NothingToDropLeavesTheFileAlone(t *testing.T) {
	configDir := t.TempDir()
	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "company", URL: "https://plugins.example.com/registry.yaml", Priority: 100, Enabled: true},
	})
	path := filepath.Join(configDir, RegistryConfigFile)
	before, _ := os.Stat(path)
	old := before.ModTime().Add(-time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}

	_ = NewRegistryService(configDir, t.TempDir())
	after, _ := os.Stat(path)
	if !after.ModTime().Equal(old) {
		t.Errorf("config rewritten although nothing was dropped")
	}
}

func TestRegistryService_AddRemoveEnable(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()

	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "disabled-example", URL: "https://registry.example.invalid/registry.yaml", Priority: 1000, Enabled: false},
	})

	service := NewRegistryService(configDir, cacheDir)
	if err := service.AddRegistry("custom", "https://example.com/registry.yaml", 10); err != nil {
		t.Fatalf("AddRegistry error: %v", err)
	}
	if err := service.EnableRegistry("custom", false); err != nil {
		t.Fatalf("EnableRegistry error: %v", err)
	}
	if err := service.RemoveRegistry("custom"); err != nil {
		t.Fatalf("RemoveRegistry error: %v", err)
	}

	if err := service.AddRegistry("disabled-example", "https://example.com", 1); err == nil {
		t.Fatal("expected AddRegistry to reject a name that exists")
	}
	if err := service.RemoveRegistry("disabled-example"); err != nil {
		t.Fatalf("RemoveRegistry of any configured registry: %v", err)
	}
	if err := service.EnableRegistry("missing", true); err == nil {
		t.Fatal("expected EnableRegistry to fail for missing registry")
	}
}

func TestRegistryService_Fetch_UsesCache(t *testing.T) {
	configDir := t.TempDir()
	cacheDir := t.TempDir()

	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "disabled-example", URL: "https://registry.example.invalid/registry.yaml", Priority: 1000, Enabled: false},
		{Name: "local", URL: "https://example.com/registry.yaml", Priority: 1, Enabled: true},
	})

	writeRegistryCache(t, cacheDir, "local", Registry{
		Version: "1.0",
		Plugins: []PluginInfo{{Name: "alpha", Version: "1.0.0"}},
	})

	service := NewRegistryService(configDir, cacheDir)
	registry, err := service.Fetch(context.Background(), false)
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if len(registry.Plugins) != 1 {
		t.Fatalf("plugins len = %d, want 1", len(registry.Plugins))
	}
	if registry.Plugins[0].Source != "https://example.com/registry.yaml" {
		t.Fatalf("plugin Source = %s, want registry URL", registry.Plugins[0].Source)
	}
}

func TestRegistryService_Fetch_Remote(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(`version: "1.0"
plugins:
  - name: alpha
    version: "1.0.0"
updated_at: "` + time.Now().Format(time.RFC3339Nano) + `"`))
	}))
	t.Cleanup(server.Close)

	configDir := t.TempDir()
	cacheDir := t.TempDir()

	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "disabled-example", URL: "https://registry.example.invalid/registry.yaml", Priority: 1000, Enabled: false},
		{Name: "remote", URL: server.URL, Priority: 1, Enabled: true},
	})

	service := NewRegistryService(configDir, cacheDir)
	registry, err := service.Fetch(context.Background(), true)
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if len(registry.Plugins) != 1 {
		t.Fatalf("plugins len = %d, want 1", len(registry.Plugins))
	}
	if registry.Plugins[0].Source != server.URL {
		t.Fatalf("plugin Source = %s, want %s", registry.Plugins[0].Source, server.URL)
	}
}

func TestRegistry_ListHelpers(t *testing.T) {
	registry := &Registry{
		Plugins: []PluginInfo{
			{Name: "alpha", Category: "vcs"},
			{Name: "beta", Category: "vcs"},
			{Name: "gamma", Category: "notify"},
		},
	}

	if _, err := registry.GetPlugin("missing"); err == nil {
		t.Fatal("expected GetPlugin to return error for missing plugin")
	}
	if got := registry.ListByCategory("vcs"); len(got) != 2 {
		t.Fatalf("ListByCategory len = %d, want 2", len(got))
	}
	if got := registry.ListByCategory(""); len(got) != 3 {
		t.Fatalf("ListByCategory all len = %d, want 3", len(got))
	}
	if got := registry.Categories(); len(got) != 2 {
		t.Fatalf("Categories len = %d, want 2", len(got))
	}
}

func TestRegistryService_SaveAndLoadCache(t *testing.T) {
	cacheDir := t.TempDir()
	service := NewRegistryService(t.TempDir(), cacheDir)

	registry := &Registry{
		Version: "1.0",
		Plugins: []PluginInfo{
			{Name: "alpha", Version: "1.0.0"},
		},
		UpdatedAt: time.Now(),
	}

	cachePath := service.getCachePath("local")
	if err := service.saveToCache(cachePath, registry); err != nil {
		t.Fatalf("saveToCache error: %v", err)
	}

	loaded, err := service.loadFromCache(cachePath)
	if err != nil {
		t.Fatalf("loadFromCache error: %v", err)
	}
	if len(loaded.Plugins) != 1 || loaded.Plugins[0].Name != "alpha" {
		t.Fatalf("loaded registry = %#v", loaded)
	}
}

func TestRegistryService_SaveConfig_Error(t *testing.T) {
	tmpDir := t.TempDir()
	blocker := filepath.Join(tmpDir, "config-blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	service := NewRegistryService(tmpDir, t.TempDir())
	service.configDir = blocker

	if err := service.saveConfig(); err == nil {
		t.Fatal("expected saveConfig to fail with file as directory")
	}
}

func TestRegistryService_LoadFromCache_InvalidYAML(t *testing.T) {
	cacheDir := t.TempDir()
	service := NewRegistryService(t.TempDir(), cacheDir)

	cachePath := service.getCachePath("bad")
	if err := os.WriteFile(cachePath, []byte("invalid: ["), 0o644); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	if _, err := service.loadFromCache(cachePath); err == nil {
		t.Fatal("expected loadFromCache to fail for invalid YAML")
	}
}

func TestRegistryService_SaveToCache_WriteError(t *testing.T) {
	cacheDir := t.TempDir()
	service := NewRegistryService(t.TempDir(), cacheDir)

	blocker := filepath.Join(cacheDir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	cachePath := filepath.Join(blocker, "registry.yaml")
	if err := service.saveToCache(cachePath, &Registry{Version: "1.0"}); err == nil {
		t.Fatal("expected saveToCache to fail when parent is a file")
	}
}

func TestRegistryService_Fetch_RemoteErrorNoCache(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)

	configDir := t.TempDir()
	cacheDir := t.TempDir()
	writeRegistryConfig(t, configDir, []RegistryEntry{
		{Name: "disabled-example", URL: "https://registry.example.invalid/registry.yaml", Priority: 1000, Enabled: false},
		{Name: "remote", URL: server.URL, Priority: 1, Enabled: true},
	})

	service := NewRegistryService(configDir, cacheDir)
	registry, err := service.Fetch(context.Background(), true)
	if err != nil {
		t.Fatalf("Fetch error: %v", err)
	}
	if len(registry.Plugins) != 0 {
		t.Fatalf("expected empty registry on fetch failure, got %d plugins", len(registry.Plugins))
	}
}

func TestManager_InstallWithoutRegistrySaysHowToAddOne(t *testing.T) {
	pluginDir := t.TempDir()
	mgr := &Manager{
		registry:     NewRegistryService(t.TempDir(), t.TempDir()),
		installer:    NewInstaller(pluginDir),
		pluginDir:    pluginDir,
		manifestPath: filepath.Join(pluginDir, ManifestFile),
	}

	err := mgr.Install(context.Background(), "slack")
	if err == nil || !strings.Contains(err.Error(), "relicta plugin registry add") {
		t.Fatalf("Install without a registry: %v", err)
	}

	err = mgr.Install(context.Background(), "github")
	if err == nil || !strings.Contains(err.Error(), "built in") {
		t.Fatalf("Install github without a registry should say the step is built in: %v", err)
	}
}
