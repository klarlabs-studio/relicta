## relicta eval run

Run AI evals against the configured AI service

### Synopsis

Drive the configured AI service against the golden corpus and score outputs.

Examples:

  # Run all goldens with deterministic scoring (no API needed for judge)
  relicta eval run

  # Run only risk-narrative cases
  relicta eval run --category risk_narrative

  # JSON output for CI ingestion
  relicta eval run --json

  # Stop at first failure (pre-commit use)
  relicta eval run --fail-fast

```
relicta eval run [flags]
```

### Options

```
      --category string          filter by category (release_notes, risk_narrative, communicate, summarize_diff)
      --fail-fast[=true|false]   stop the run on the first failed verdict
      --goldens string           path to a goldens directory; defaults to embedded corpus
  -h, --help[=true|false]        help for run
      --judge string             scoring judge: deterministic (no API calls) | mock (test only) (default "deterministic")
      --timeout duration         per-golden timeout (default 30s)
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

* [relicta eval](relicta_eval.md)	 - AI model regression harness — not release risk, see 'evaluate'

