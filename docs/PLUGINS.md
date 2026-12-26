# Relicta Plugins

Plugins extend Relicta's functionality by integrating with external services. Plugins are separate binaries, installed with `relicta plugin install <name>` from the plugin registry.

## Quick Start

```bash
# List available plugins
relicta plugin list --available

# Install a plugin
relicta plugin install github

# Enable the plugin
relicta plugin enable github

# View plugin details
relicta plugin info github
```

## Available Plugins

The registry lists one plugin: [GitHub](#github), which creates GitHub releases and uploads assets.

The registry used to list 29 more plugins (GitLab, Slack, Discord, Teams, npm, Homebrew, PyPI, Docker, Jira and others). They were removed: they were not tested against current Relicta releases and are no longer maintained. A plugin you already installed keeps working as before, but nothing updates it.

The GitHub plugin will be replaced by a built-in GitHub release step that reads the same `plugins` configuration, so `.relicta.yaml` files that enable `github` keep working without a download.

## Plugin Lifecycle Hooks

Plugins can execute at different stages of the release process:

```
PreInit → PostInit → PrePlan → PostPlan → PreVersion → PostVersion
  → PreNotes → PostNotes → PreApprove → PostApprove → PrePublish
  → PostPublish → OnSuccess → OnError
```

## Configuration

Plugins are configured in `.relicta.yaml`:

```yaml
plugins:
  - name: plugin-name
    enabled: true
    config:
      key: value
```

---

## The GitHub Plugin

### GitHub

Create GitHub releases and upload build artifacts.

**Installation:**
```bash
relicta plugin install github
relicta plugin enable github
```

**Configuration:**
```yaml
plugins:
  - name: github
    enabled: true
    config:
      owner: your-org              # Repository owner (auto-detected)
      repo: your-repo              # Repository name (auto-detected)
      draft: false                 # Create as draft release
      prerelease: false            # Mark as pre-release
      generate_release_notes: false # Use GitHub's auto-generated notes
      discussion_category: ""      # Create discussion for release
      assets:                      # Files to upload as release assets
        - "dist/*.tar.gz"
        - "dist/*.zip"
        - "dist/checksums.txt"
```

**Environment Variables:**
- `GITHUB_TOKEN` - Required for authentication (auto-set in GitHub Actions)

**Hooks:** `PostPublish`, `OnSuccess`, `OnError`

---

## Creating Custom Plugins

Plugins are standalone binaries that communicate with Relicta via gRPC using the [Plugin SDK](https://github.com/relicta-tech/relicta-plugin-sdk).

### Using the Plugin SDK

```bash
# Create a new plugin
relicta plugin create my-plugin
cd my-plugin

# Build and test
go build -o my-plugin
relicta plugin test my-plugin
```

### Plugin Interface

```go
package main

import (
    "context"

    "github.com/relicta-tech/relicta-plugin-sdk/helpers"
    "github.com/relicta-tech/relicta-plugin-sdk/plugin"
)

type MyPlugin struct{}

func (p *MyPlugin) GetInfo() plugin.Info {
    return plugin.Info{
        Name:        "my-plugin",
        Version:     "1.0.0",
        Description: "My custom plugin",
        Author:      "Your Name",
        Hooks:       []plugin.Hook{plugin.HookPostPublish},
        ConfigSchema: `{
            "type": "object",
            "properties": {
                "api_key": {"type": "string", "description": "API key"}
            },
            "required": ["api_key"]
        }`,
    }
}

func (p *MyPlugin) Execute(ctx context.Context, req plugin.ExecuteRequest) (*plugin.ExecuteResponse, error) {
    parser := helpers.NewConfigParser(req.Config)
    apiKey := parser.GetString("api_key", "MY_PLUGIN_API_KEY", "")

    if req.DryRun {
        return &plugin.ExecuteResponse{
            Success: true,
            Message: "Would execute plugin action",
        }, nil
    }

    // Plugin logic here
    return &plugin.ExecuteResponse{
        Success: true,
        Message: "Plugin executed successfully",
        Outputs: map[string]any{
            "result": "value",
        },
    }, nil
}

func (p *MyPlugin) Validate(ctx context.Context, config map[string]any) (*plugin.ValidateResponse, error) {
    vb := helpers.NewValidationBuilder()
    parser := helpers.NewConfigParser(config)

    if parser.GetString("api_key", "MY_PLUGIN_API_KEY", "") == "" {
        vb.AddError("api_key", "API key is required")
    }

    return vb.Build(), nil
}

func main() {
    plugin.Serve(&MyPlugin{})
}
```

### Plugin Discovery

Relicta discovers plugins in:
1. The plugin registry (via `relicta plugin install`)
2. `~/.relicta/plugins/` (global)
3. `.relicta/plugins/` (project-local)

### Plugin SDK Resources

- [Plugin SDK Repository](https://github.com/relicta-tech/relicta-plugin-sdk)
- [Official Plugin Examples](https://github.com/relicta-tech/plugin-github)
- [gRPC Protocol](https://github.com/relicta-tech/relicta-plugin-sdk/tree/main/proto)

---

## Troubleshooting

### Plugin Not Found

```
Error: plugin 'github' not found
```

**Solution**: Install the plugin:
```bash
relicta plugin install github
relicta plugin enable github
```

### Plugin Failed to Execute

```
Error: plugin 'github' failed: GitHub token is required (set GITHUB_TOKEN or configure token)
```

**Solution**: Set required environment variables:
```bash
export GITHUB_TOKEN=<token with contents: write>
```

### Plugin Communication Error

```
Error: failed to communicate with plugin 'npm'
```

**Solution**:
1. Verify plugin binary is executable: `ls -la ~/.relicta/plugins/`
2. Check plugin version compatibility: `relicta plugin info npm`
3. Reinstall the plugin: `relicta plugin install npm --force`

### Plugin Version Mismatch

```
Error: plugin 'github' requires SDK version 2.0, got 1.0
```

**Solution**: Update the plugin:
```bash
relicta plugin update github
```

---

## Best Practices

1. **Use Dry Run** - Test plugin configurations before releasing
   ```bash
   relicta publish --dry-run
   ```

2. **Validate Config** - Check plugin configuration
   ```bash
   relicta validate
   ```

3. **Environment Variables** - Use environment variables for secrets
   ```yaml
   # Good - secrets via environment
   plugins:
     - name: github
       enabled: true

   # Bad - don't commit tokens!
   plugins:
     - name: github
       config:
         token: "ghp_secret123"
   ```

4. **Incremental Rollout** - Enable plugins one at a time to identify issues

5. **Plugin Versioning** - Pin plugin versions for reproducible releases
   ```bash
   relicta plugin install github@v2.0.0
   ```
