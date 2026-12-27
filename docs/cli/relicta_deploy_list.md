## relicta deploy list

List recorded deployments, newest first

```
relicta deploy list [flags]
```

### Options

```
      --env string          only this environment
  -h, --help[=true|false]   help for list
      --limit int           maximum records to show (default 20)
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

* [relicta deploy](relicta_deploy.md)	 - Record and inspect deployments of released versions

