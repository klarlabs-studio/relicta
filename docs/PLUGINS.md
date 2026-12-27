# Relicta Plugins

Plugins extend Relicta's functionality by integrating with external services. One step is built in: the [GitHub release step](#the-github-release-step), which needs no install. Other plugins are separate binaries, installed with `relicta plugin install <name>` from a plugin registry you add.

## Quick Start

The GitHub release step runs from its `plugins` entry; there is nothing to install:

```yaml
plugins:
  - name: github
    config:
      owner: your-org
      repo: your-repo
```

For other plugins, add a registry first, then install from it:

```bash
# Add a registry (relicta has no built-in one)
relicta plugin registry add <name> <url>

# List and install plugins from your registries
relicta plugin list --available
relicta plugin install <plugin>

# View plugin details
relicta plugin info <plugin>
```

## Available Plugins

Relicta ships one step of its own: [GitHub](#the-github-release-step), which creates GitHub releases and uploads assets.

There is no built-in plugin registry. The registry that used to come with relicta listed 30 plugins (GitLab, Slack, Discord, Teams, npm, Homebrew, PyPI, Docker, Jira and others); they were not tested against current Relicta releases and are no longer maintained. A plugin you already installed keeps working as before, but nothing updates it. On upgrade, relicta drops the old built-in registry addresses from a saved `registries.yaml` and says so.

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

## The GitHub Release Step

Creates the GitHub release for the tag relicta published and uploads build artifacts. It is part of relicta: an entry named `github` without a `path` runs it. Nothing is downloaded and no plugin binary is started. An entry with a `path` runs that binary instead, as before.

**Configuration:**
```yaml
plugins:
  - name: github
    config:
      owner: your-org              # Repository owner (required)
      repo: your-repo              # Repository name (required)
      draft: false                 # Create as draft release
      prerelease: false            # Mark as pre-release
      generate_release_notes: false # Use GitHub's auto-generated notes
      discussion_category: ""      # Create discussion for release
      local: false                 # Also create the release outside CI (see below)
      assets:                      # Files to upload as release assets
        - "dist/*.tar.gz"
        - "dist/*.zip"
        - "dist/checksums.txt"
```

**Where it creates the release.** By default only in CI, that is when `CI=true` or `GITHUB_ACTIONS=true`. On your own computer the step creates nothing, prints one line saying so, and the publish succeeds without a GitHub token:

```
GitHub release not created here: CI publishes the release; set local: true on the github entry, or pass --github-release, to create it from here
```

To create the release from your computer, set `local: true` on the entry, or pass `--github-release` to the command (`RELICTA_GITHUB_RELEASE_LOCAL=true` does the same).

**An existing release is left as it is.** When a release for the tag already exists, drafts included, the step does not create another one and does not fail. It does not change that release's name, notes or settings; it uploads only the configured assets the release does not have yet, and never replaces one.

**Assets** must exist below the working directory. A pattern that matches nothing, a path that leads outside by `..`, an absolute path or a symlink, or a failed upload fails the step. All assets are checked before the release is created.

**Token:** the `token` setting, then `GITHUB_TOKEN`, then `GH_TOKEN` (`GITHUB_TOKEN` is set in GitHub Actions; the job needs `contents: write`). The token never appears in logs or errors.

**Timeout:** 10 minutes; a `timeout` on the entry wins.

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
1. The registries you added (via `relicta plugin install`)
2. `~/.relicta/plugins/` (global)
3. `.relicta/plugins/` (project-local)

### Plugin SDK Resources

- [Plugin SDK Repository](https://github.com/relicta-tech/relicta-plugin-sdk)
- [gRPC Protocol](https://github.com/relicta-tech/relicta-plugin-sdk/tree/main/proto)

---

## Troubleshooting

### Plugin Not Found

```
Error: plugin 'my-plugin' not found
```

**Solution**: Install it from a registry you added (`relicta plugin registry add <name> <url>`), then `relicta plugin install my-plugin`. The `github` step needs no install.

### GitHub Release Not Created

```
GitHub release not created here: CI publishes the release; ...
```

**Solution**: This is the default outside CI. Set `local: true` on the github entry, or pass `--github-release`, to create the release from your computer.

### Plugin Failed to Execute

```
Error: plugin 'github' failed: GitHub token is required (set GITHUB_TOKEN or GH_TOKEN, or configure token)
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
relicta plugin update my-plugin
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
   relicta plugin install my-plugin@v2.0.0
   ```
