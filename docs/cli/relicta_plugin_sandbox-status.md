## relicta plugin sandbox-status

Show plugin sandbox enforcement posture

### Synopsis

Show the current plugin sandbox enforcement posture for this platform.

Displays whether memory / CPU limits are reliably enforced, whether plugin
signatures are verified before load, and any platform-specific caveats
(e.g. Apple Silicon RLIMIT_AS limitations).

Use this before relying on plugin sandboxing as a security boundary.
Plugin loading on best-effort platforms requires --allow-untrusted-plugins.

```
relicta plugin sandbox-status [flags]
```

### Options

```
  -h, --help[=true|false]   help for sandbox-status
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

* [relicta plugin](relicta_plugin.md)	 - Manage Relicta plugins

