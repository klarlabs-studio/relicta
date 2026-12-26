package plugin

import (
	"context"
	"fmt"
	"time"

	"github.com/relicta-tech/relicta/v4/internal/config"
	"github.com/relicta-tech/relicta/v4/internal/errors"
	"github.com/relicta-tech/relicta/v4/internal/plugin/audit"
	"github.com/relicta-tech/relicta/v4/internal/plugin/builtin/githubrelease"
	"github.com/relicta-tech/relicta/v4/pkg/plugin"
)

// builtinSteps are plugin names relicta serves itself, in-process. A
// `plugins:` entry with one of these names and no `path` runs the built-in
// step: no plugin binary is looked up, downloaded or started, and the
// sandbox trust gate does not apply, because no outside code runs.
var builtinSteps = map[string]func() plugin.Plugin{
	githubrelease.Name: func() plugin.Plugin { return githubrelease.New() },
}

// builtinFor returns the built-in step for a plugin entry. An entry with an
// explicit path names an external binary and keeps getting one.
func builtinFor(cfg *config.PluginConfig) (plugin.Plugin, bool) {
	if cfg == nil || cfg.Path != "" {
		return nil, false
	}
	newStep, ok := builtinSteps[cfg.Name]
	if !ok {
		return nil, false
	}
	return newStep(), true
}

// hasEnabledExternalPlugins reports whether an enabled entry needs a plugin
// binary, which is what the trust gate is about.
func (m *Manager) hasEnabledExternalPlugins() bool {
	for i := range m.cfg.Plugins {
		pc := &m.cfg.Plugins[i]
		if !pc.IsEnabled() {
			continue
		}
		if _, ok := builtinFor(pc); !ok {
			return true
		}
	}
	return false
}

// loadBuiltin registers a built-in step like a loaded plugin, after the same
// configuration validation an external plugin gets.
func (m *Manager) loadBuiltin(ctx context.Context, cfg *config.PluginConfig, p plugin.Plugin) error {
	const op = "plugin.Load"
	if cfg.Config != nil {
		resp, err := p.Validate(ctx, cfg.Config)
		if err != nil {
			return errors.PluginWrap(err, op, "failed to validate plugin config")
		}
		if !resp.Valid {
			var msgs []string
			for _, e := range resp.Errors {
				msgs = append(msgs, fmt.Sprintf("%s: %s", e.Field, e.Message))
			}
			_ = audit.LogLoad(ctx, cfg.Name, false, "invalid configuration")
			return errors.Validation(op, fmt.Sprintf("invalid plugin configuration: %s", joinErrors(msgs)))
		}
	}

	// An explicit timeout in the plugin entry wins; otherwise the step's own
	// default, not the 30s meant for external plugins.
	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
		if d, ok := p.(interface{ DefaultRunTimeout() time.Duration }); ok {
			timeout = d.DefaultRunTimeout()
		}
	}
	info := p.GetInfo()

	m.mu.Lock()
	m.plugins[cfg.Name] = &loadedPlugin{
		name:    cfg.Name,
		plugin:  p,
		info:    info,
		config:  cfg.Config,
		timeout: timeout,
	}
	m.mu.Unlock()

	m.logger.Info("built-in step loaded", "name", cfg.Name, "hooks", info.Hooks)
	_ = audit.LogLoad(ctx, cfg.Name, true, "")
	return nil
}
