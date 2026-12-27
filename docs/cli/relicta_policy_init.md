## relicta policy init

Write a starting policy

### Synopsis

Write one of the example policies included in this binary into your
policy directory, so you have working DSL to edit rather than a blank file.

Governance runs on built-in defaults without any policy file. A policy is how
you encode rules those defaults do not cover — a longer freeze window, stricter
handling of agent-authored changes, a team that reviews its own releases.

The file is written to the first directory relicta searches, so it takes effect
immediately. Use --list to see what is available and --template to choose.

```
relicta policy init [flags]
```

### Options

```
  -d, --dir string           directory to write into (default: the first directory relicta searches)
      --force[=true|false]   overwrite an existing policy file
  -h, --help[=true|false]    help for init
      --list[=true|false]    list the policy templates included in this binary
  -t, --template string      which included policy to write (see --list) (default "starter")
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

