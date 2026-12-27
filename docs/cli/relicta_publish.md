## relicta publish

Execute the release

### Synopsis

Execute the release by creating tags, updating changelog, and
running configured plugins.

This command performs all the release actions including:
- Creating and pushing git tags
- Updating the changelog file
- Running plugins (GitHub release, npm publish, Slack notification)

```
relicta publish [flags]
```

### Options

```
  -h, --help[=true|false]            help for publish
  -A, --skip-approval[=true|false]   skip approval check
  -G, --skip-plugins[=true|false]    skip running plugins
  -P, --skip-push[=true|false]       skip pushing to remote
  -T, --skip-tag[=true|false]        skip git tag creation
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

