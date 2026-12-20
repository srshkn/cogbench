# CogBench agent guide

CogBench is a Go CLI (`cog`) for local LLM experiments with Ollama. Use the Go version in `go.mod`; do not downgrade it for the local environment. Communicate in Russian unless the user requests another language.

Keep changes simple and within scope. Validate at system boundaries, preserve essential error handling and invariants, and write only meaningful tests. For significant changes, check this file against the current project and update it as needed.

## Project map

- `cmd/cog`: entry point, signal handling, database and worker setup.
- `internal/cli`, `internal/app`: Cobra commands and dependency wiring.
- `internal/config`, `internal/prompt`: YAML configuration and prompt rendering.
- `internal/services/eval.go`, `internal/workers`: experiment orchestration and worker pool.
- `internal/provider/ollama`: Ollama HTTP client.
- `internal/storage/db`: SQLite, transactions, migrations and SQL queries; `internal/generated/db` contains sqlc output.
- `scripts`, `.goreleaser.yaml`, `.github/workflows/release.yml`: installers and releases.

## Development and verification

- Format changed Go files with `gofmt`. For Go or SQL changes run `go test ./...` and `go vet ./...`; also run `go test -race ./...` after concurrency changes. Report actual results and environment limitations.
- Build with `go build -o /tmp/cogbench-cog ./cmd/cog`. Keep build artifacts outside the repository. Documentation-only changes need a text and diff review.
- Use temporary SQLite databases and mocked HTTP or `httptest` for tests; do not require Ollama or use the user's database.
- Even `cog --help` initializes the database and may apply migrations. Do not use it as a side-effect-free check.
- For Unix installer changes, check `sh -n scripts/install.sh` and `sh -n scripts/uninstall.sh`; do not run installation or removal just to test syntax.

## Implementation constraints

- Preserve the separation between CLI, service, provider, worker pool and storage. Pass contexts to SQL and HTTP, preserve signal cancellation, and wrap contextual errors with `%w`.
- Edit SQL in `internal/storage/db/queries` or `migrations`, then run `make sql-gen`; never edit generated code by hand. Add sequential up/down migrations for existing databases; migrations run automatically on database open.
- Inside `Transaction`, use only the supplied `*db.Queries`: the main pool has one connection. Keep foreign keys enabled. Never test, roll back or reset against the user's database; migration commands use `DATABASE_URL`.
- Create the entire experiment plan in one transaction. Preserve atomic job claims, attempt-count checks, and transactional completion with result insertion.
- A generation failure marks its job failed and leaves other jobs running; pool or persistence failures stop execution. Cleanup uses a separate timeout context. Experiments run sequentially; callbacks run under a mutex after persistence, in completion order, and saved results count even if the callback fails.
- Keep Unix scripts compatible with `/bin/sh`. Uninstall preserves data by default; purge is explicit. Preserve the shared `~/.local/bin` directory and its PATH entry. Keep release archive names and checksums consistent across GoReleaser, scripts and README.

## Current caveats

Code is the source of truth; `docs/CONFIGURATION.md` is partly outdated. Verify behavior before relying on documentation.

- Configuration accepts schema `0.0`, provider `ollama`, and protocols `single` (default), `multistage` and `debate`. Both `single` and `multistage` use modes `direct` and `cot`. `repeat` is required and positive; for single, omitted `vars` gives one empty set, while `vars: []` is invalid.
- For `multistage` see `example.yml`. One job runs one nonempty list of stages. Apply the mode only to the first prompt and include all prior original prompts and answers once per subsequent request. Store stages as a JSON array in `tasks.variables` (single uses an object), all turns in `parsed_response` and the final answer in `raw_response`.
- For `debate` see `debate.yml` and `internal/protocol`. One job is one debate linked to the judge. Reuse the control transcript for the additional judge verdict and exclude the first verdict from the second request. Save all turns in `parsed_response`.
- The provider address field is `url`, but `eval` currently ignores it and uses the default client address; only `run` has `--host`.
- Supported Ollama configuration fields are limited by `OllamaConfig`.
- Prompt variable values containing `{{` can trigger a syntax error. Job recovery and retry queries exist but are not wired into the service; quality and token metrics are not populated.

Update these caveats and relevant documentation when their behavior changes; they are not requests to fix unrelated issues.

Monitoring events for `eval` are written as JSONL via `internal/monitoring`; logging failures stop execution. Do not include prompt, system instruction, response text, or raw provider errors in these events. The log location and event fields are documented in README.
