## relicta plugin registry add

Add a new registry

### Synopsis

Add a new plugin registry.

The registry is a YAML file in relicta's registry format (version, plugins with
repository, version and per-platform sha256 checksums).
Priority determines the order (higher = checked first). Default priority is 100.

Example:
  relicta plugin registry add community https://example.com/plugins/registry.yaml
  relicta plugin registry add company https://internal.example.com/registry.yaml 500

```
relicta plugin registry add <name> <url> [priority] [flags]
```

### Options

```
  -h, --help[=true|false]   help for add
```

### Options inherited from parent commands

```
      --allow-untrusted-plugins[=true|false]   load plugins on best-effort sandbox platforms; review 'relicta plugin sandbox-status' first
      --ci[=true|false]                        CI/CD mode: auto-approve, JSON output, non-interactive
  -c, --config string                          config file (default: .relicta.yaml)
      --dry-run[=true|false]                   simulate actions without making changes
      --github-release[=true|false]            let the github entry create the GitHub release from this computer; without it, only CI creates it
      --json[=true|false]                      output results as JSON
      --log string                             alias for --log-level
      --log-level string                       log level (debug, info, warn, error) (default "info")
      --model string                           AI model to use (format: provider/model, e.g., ollama/llama3.2, openai/gpt-4, anthropic/claude-sonnet-4, local/mistral)
      --no-color[=true|false]                  disable colored output
      --redact[=true|false]                    redact secrets and API keys from output (auto-enabled in CI mode)
  -v, --verbose[=true|false]                   enable verbose output
```

### SEE ALSO

* [relicta plugin registry](relicta_plugin_registry.md)	 - Manage plugin registries

