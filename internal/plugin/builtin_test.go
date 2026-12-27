package plugin

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/relicta-tech/relicta/v4/internal/config"
	"github.com/relicta-tech/relicta/v4/pkg/plugin"
)

// recordingStep stands in for a built-in step and records its calls.
type recordingStep struct {
	mu        sync.Mutex
	hooks     []plugin.Hook
	validated int
	resp      plugin.ExecuteResponse
}

func (r *recordingStep) GetInfo() plugin.Info {
	return plugin.Info{Name: "github", Version: "builtin", Hooks: []plugin.Hook{plugin.HookPostPublish, plugin.HookOnSuccess, plugin.HookOnError}}
}

func (r *recordingStep) Execute(_ context.Context, req plugin.ExecuteRequest) (*plugin.ExecuteResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hooks = append(r.hooks, req.Hook)
	resp := r.resp
	return &resp, nil
}

func (r *recordingStep) Validate(context.Context, map[string]any) (*plugin.ValidateResponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.validated++
	return &plugin.ValidateResponse{Valid: true}, nil
}

func (r *recordingStep) calls() []plugin.Hook {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]plugin.Hook(nil), r.hooks...)
}

// withBuiltin replaces the built-in github step for one test.
func withBuiltin(t *testing.T, step plugin.Plugin) {
	t.Helper()
	old := builtinSteps
	builtinSteps = map[string]func() plugin.Plugin{"github": func() plugin.Plugin { return step }}
	t.Cleanup(func() { builtinSteps = old })
}

func githubConfig(mod func(*config.PluginConfig)) *config.Config {
	pc := config.PluginConfig{Name: "github", Enabled: boolPtrTG(true), Config: map[string]any{"draft": false}}
	if mod != nil {
		mod(&pc)
	}
	return &config.Config{Plugins: []config.PluginConfig{pc}}
}

func TestBuiltinGitHub_RunsOnPostPublishWithoutBinaryOrOptIn(t *testing.T) {
	step := &recordingStep{resp: plugin.ExecuteResponse{Success: true, Message: "Created GitHub release: x"}}
	withBuiltin(t, step)
	t.Setenv("HOME", t.TempDir()) // no installed plugin binary anywhere

	m := NewManager(githubConfig(nil))
	m.RegisterPlugins()
	resps, err := m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{TagName: "v1.0.0"})
	if err != nil {
		t.Fatalf("ExecuteHook: %v", err)
	}
	if got := step.calls(); len(got) != 1 || got[0] != plugin.HookPostPublish {
		t.Fatalf("built-in step calls = %v, want one post-publish", got)
	}
	if len(resps) != 1 || !resps[0].Success {
		t.Fatalf("responses = %+v", resps)
	}
	if step.validated != 1 {
		t.Errorf("config validated %d times, want 1", step.validated)
	}
}

func TestBuiltinGitHub_EagerLoadNeedsNoOptIn(t *testing.T) {
	withBuiltin(t, &recordingStep{resp: plugin.ExecuteResponse{Success: true}})
	t.Setenv("HOME", t.TempDir())

	m := NewManager(githubConfig(nil))
	if err := m.LoadPlugins(context.Background()); err != nil {
		t.Fatalf("LoadPlugins with only the built-in github step: %v", err)
	}
	if _, err := m.GetPluginInfo("github"); err != nil {
		t.Fatalf("built-in step not registered as loaded: %v", err)
	}
}

func TestBuiltinGitHub_FailureReachesTheCaller(t *testing.T) {
	withBuiltin(t, &recordingStep{resp: plugin.ExecuteResponse{Success: false, Error: "uploading dist/a.tar.gz failed"}})
	t.Setenv("HOME", t.TempDir())

	m := NewManager(githubConfig(nil))
	m.RegisterPlugins()
	resps, err := m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(resps) != 1 || resps[0].Success || resps[0].Error == "" {
		t.Fatalf("want one failed response, got %+v", resps)
	}
}

func TestBuiltinGitHub_ExplicitPathStillMeansAnExternalBinary(t *testing.T) {
	step := &recordingStep{resp: plugin.ExecuteResponse{Success: true}}
	withBuiltin(t, step)
	t.Setenv("HOME", t.TempDir())

	m := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Path = "/nonexistent/github-plugin" }))
	m.RegisterPlugins()
	_, _ = m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if got := step.calls(); len(got) != 0 {
		t.Fatalf("built-in step ran although the config names a plugin binary: %v", got)
	}
}

// The hooks list keeps its exact-match meaning: `post_publish` (underscore) never
// matched the `post-publish` hook, so a config that wrote it never ran the
// plugin. The built-in step keeps that, so no project starts publishing a
// release it did not publish before.
func TestBuiltinGitHub_HooksListKeepsItsMeaning(t *testing.T) {
	step := &recordingStep{resp: plugin.ExecuteResponse{Success: true}}
	withBuiltin(t, step)
	t.Setenv("HOME", t.TempDir())

	m := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Hooks = []string{"post_publish", "on_success"} }))
	m.RegisterPlugins()
	_, _ = m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if got := step.calls(); len(got) != 0 {
		t.Fatalf("hooks [post_publish] ran the step on post-publish: %v", got)
	}

	m2 := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Hooks = []string{"post-publish"} }))
	m2.RegisterPlugins()
	_, _ = m2.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if got := step.calls(); len(got) != 1 {
		t.Fatalf("hooks [post-publish] did not run the step: %v", got)
	}
}

func TestBuiltinGitHub_DisabledDoesNothing(t *testing.T) {
	step := &recordingStep{resp: plugin.ExecuteResponse{Success: true}}
	withBuiltin(t, step)

	m := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Enabled = boolPtrTG(false) }))
	m.RegisterPlugins()
	_, _ = m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if got := step.calls(); len(got) != 0 {
		t.Fatalf("disabled github entry ran: %v", got)
	}
}

// slowStep is a built-in step with its own default timeout that waits for
// its context, like an upload that has not finished.
type slowStep struct{ recordingStep }

func (s *slowStep) DefaultRunTimeout() time.Duration { return 7 * time.Minute }

func (s *slowStep) Execute(ctx context.Context, req plugin.ExecuteRequest) (*plugin.ExecuteResponse, error) {
	<-ctx.Done()
	return &plugin.ExecuteResponse{Success: false, Error: ctx.Err().Error()}, nil
}

func loadedTimeout(t *testing.T, m *Manager) time.Duration {
	t.Helper()
	m.mu.RLock()
	defer m.mu.RUnlock()
	lp, ok := m.plugins["github"]
	if !ok {
		t.Fatal("github not loaded")
	}
	return lp.timeout
}

func TestBuiltinGitHub_UsesItsOwnDefaultTimeout(t *testing.T) {
	withBuiltin(t, &slowStep{})
	m := NewManager(githubConfig(nil))
	if err := m.LoadPlugins(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := loadedTimeout(t, m); got != 7*time.Minute {
		t.Fatalf("timeout = %v, want the step's own default 7m (not the 30s plugin default)", got)
	}
}

func TestBuiltinGitHub_ConfiguredTimeoutWins(t *testing.T) {
	withBuiltin(t, &slowStep{})
	m := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Timeout = 90 * time.Second }))
	if err := m.LoadPlugins(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := loadedTimeout(t, m); got != 90*time.Second {
		t.Fatalf("timeout = %v, want the configured 90s", got)
	}
}

func TestBuiltinGitHub_ConfiguredTimeoutIsEnforced(t *testing.T) {
	withBuiltin(t, &slowStep{})
	m := NewManager(githubConfig(func(pc *config.PluginConfig) { pc.Timeout = 50 * time.Millisecond }))
	m.RegisterPlugins()
	start := time.Now()
	resps, err := m.ExecuteHook(context.Background(), plugin.HookPostPublish, plugin.ReleaseContext{})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("timeout not enforced: took %v", time.Since(start))
	}
	if len(resps) != 1 || resps[0].Success {
		t.Fatalf("want one failed response after the timeout, got %+v", resps)
	}
}

// The global cap per hook must not cut a step off before its own timeout.
func TestHookDeadlineCoversTheLongestStep(t *testing.T) {
	short := []pluginExecInfo{{name: "a", timeout: 30 * time.Second}}
	if got := hookTimeout(short); got != MaxGlobalHookTimeout {
		t.Fatalf("hookTimeout(short) = %v, want %v", got, MaxGlobalHookTimeout)
	}
	long := []pluginExecInfo{{name: "a", timeout: 30 * time.Second}, {name: "github", timeout: 10 * time.Minute}}
	if got := hookTimeout(long); got != 10*time.Minute {
		t.Fatalf("hookTimeout(long) = %v, want 10m", got)
	}
}
