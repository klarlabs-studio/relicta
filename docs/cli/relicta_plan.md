## relicta plan

Analyze changes and plan the next release

### Synopsis

Analyze commits since the last release and suggest a version bump.

This command examines your commit history using conventional commits
to determine what type of release is needed (major, minor, or patch).

```
relicta plan [flags]
```

### Options

```
  -a, --all[=true|false]              show all commits including non-conventional
      --analyze[=true|false]          analyze commit classifications and stop
      --chronos-threads int           max concurrent Chronos ingest requests (overrides config)
      --force[=true|false]            discard an existing release run for these same commits, including its approval
  -f, --from string                   starting reference (default: latest tag)
  -h, --help[=true|false]             help for plan
      --min-confidence float          minimum confidence to accept classifications
  -m, --minimal[=true|false]          show minimal output
      --no-ai[=true|false]            disable AI classification
  -r, --review[=true|false]           review and adjust commit classifications before planning
      --skip-cognitive[=true|false]   skip Mnemos & Chronos cognitive backends
  -t, --to string                     ending reference (default "HEAD")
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

