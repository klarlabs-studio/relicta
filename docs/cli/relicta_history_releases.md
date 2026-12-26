## relicta history releases

View release history

### Synopsis

View the history of releases for the current or specified repository.

```
relicta history releases [flags]
```

### Options

```
  -h, --help[=true|false]   help for releases
      --risk[=true|false]   Include risk information
```

### Options inherited from parent commands

```
      --allow-untrusted-plugins[=true|false]   load plugins on best-effort sandbox platforms; review 'relicta plugin sandbox-status' first
      --ci[=true|false]                        CI/CD mode: auto-approve, JSON output, non-interactive
  -c, --config string                          config file (default: .relicta.yaml)
      --dry-run[=true|false]                   simulate actions without making changes
      --github-release[=true|false]            let the github entry create the GitHub release from this computer; without it, only CI creates it
      --json[=true|false]                      output results as JSON
  -n, --limit int                              Number of entries to show (default 10)
      --log string                             alias for --log-level
      --log-level string                       log level (debug, info, warn, error) (default "info")
      --model string                           AI model to use (format: provider/model, e.g., ollama/llama3.2, openai/gpt-4, anthropic/claude-sonnet-4, local/mistral)
      --no-color[=true|false]                  disable colored output
      --redact[=true|false]                    redact secrets and API keys from output (auto-enabled in CI mode)
  -r, --repo string                            Repository to show history for
  -v, --verbose[=true|false]                   enable verbose output
```

### SEE ALSO

* [relicta history](relicta_history.md)	 - View release history and CGP metrics

