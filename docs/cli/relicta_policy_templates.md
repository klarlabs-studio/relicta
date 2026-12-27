## relicta policy templates

List the built-in policy templates

### Synopsis

List the governance policy templates relicta ships.

Templates are starting points, not active policy: nothing here changes how a release is
evaluated. --show prints what a template contains, as a reference for writing your own
policy — it is not a file relicta can load, because policy files are written in the DSL
and there is no writer for it yet.

Examples:
  # See what is available
  relicta policy templates

  # Read what one contains
  relicta policy templates --show enterprise-soc2

```
relicta policy templates [flags]
```

### Options

```
  -h, --help[=true|false]   help for templates
      --show string         print one template's policy as JSON, by ID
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

* [relicta policy](relicta_policy.md)	 - Manage governance policies

