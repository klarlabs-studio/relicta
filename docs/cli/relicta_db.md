## relicta db

Manage the database backing relicta's release history

### Synopsis

Manage the database relicta keeps its release history in.

migrate, migrate-down and status drive the PostgreSQL migrator, so they require
persistence.backend to be "postgres". The connection string supports environment
expansion, so it can be kept out of the file entirely:

  persistence:
    backend: postgres
    connection_string: "${DATABASE_URL}"
    pool_size: 10

import is not tied to postgres: it reads the existing .relicta/releases tree into
whichever backend persistence.backend selects, so it works for sqlite too. The
one backend it refuses is "file", where the source and the destination would be
the same store.

### Options

```
  -h, --help[=true|false]   help for db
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
* [relicta db import](relicta_db_import.md)	 - Import the .relicta history into the configured database backend
* [relicta db migrate](relicta_db_migrate.md)	 - Apply all pending database migrations
* [relicta db migrate-down](relicta_db_migrate-down.md)	 - Roll back the most recently applied migration
* [relicta db status](relicta_db_status.md)	 - Show which migrations have been applied

