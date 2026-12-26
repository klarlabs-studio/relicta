## relicta hub

Authenticate against a Relicta Hub

### Synopsis

Commands for talking to a Relicta Hub.

Hub holds the governance record for an organization — release history, risk scores, actor
reputation and compliance evidence. The CLI needs a token to reach it, and `hub login`
obtains one without a password ever passing through this process.

### Options

```
  -h, --help[=true|false]   help for hub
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

* [relicta](relicta.md)	 - The governance layer for software change
* [relicta hub login](relicta_hub_login.md)	 - Obtain a Hub token by approving this device in a browser
* [relicta hub sync](relicta_hub_sync.md)	 - Push this repository's governance record to Hub

