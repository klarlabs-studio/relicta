## relicta group

Multi-repository governance commands

### Synopsis

Manage coordinated releases across multiple repositories.

Repository groups are declared in .relicta.yaml, which relicta init does not
write — add the section yourself:

  repository_groups:
    - name: platform
      strategy: coordinated
      repositories:
        - name: service-a
          path: ../service-a
        - name: service-b
          path: ../service-b
          dependencies: [service-a]

Each group contains repositories with optional dependency relationships.

Supported strategies:
  - independent: Each repo is released separately
  - coordinated: Repos are released in dependency order

### Options

```
      --group string        repository group name (required)
  -h, --help[=true|false]   help for group
      --repo strings        target specific repos within the group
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
* [relicta group plan](relicta_group_plan.md)	 - Show release plan across repository group
* [relicta group release](relicta_group_release.md)	 - Coordinated release across repository group
* [relicta group status](relicta_group_status.md)	 - Show release state of all repositories in group

