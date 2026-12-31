## Purpose

* These brief instructions help LLM agents navigate working in the bkms-cli repo.
* **Humans** are always responsible for changes being proposed and must pre-review all agentic work before turning it into a PR.

## Context

You are in the bkms-cli repo, helping implement features, fix bugs, and refactor existing code.

Source files in this repo can be very long. Check their size to consider if
you really need to read the entire thing.

If tools such as `rg` (ripgrep), `gh`, `jq`, or `prek` are not found, ask
the user to install them. ALWAYS prefer using `rg` rather than `find` or `grep`.

## Source code

* bkms-cli is a Cobra-based CLI tool implemented in Go.
* `main.go` is the entry point; it creates a cancellable context with signal handling (Ctrl+C).
* Subcommands are defined under `cmd/`, each subcommand in its own directory (e.g. `cmd/app/`, `cmd/env/`).
* The root command is in `cmd/root/root.go`, where all subcommands are registered and auth/init logic lives.
* Business logic and shared packages live under `pkg/`.
* Unit tests are placed in each package's directory using Ginkgo + Gomega, following Go conventions.
* E2E tests live in `test/e2e-script/` and exercise the built CLI binary directly via testscript txtar scripts.
* Historical-version compatibility (matrix) tests live in `test/e2e-compat/` and run released CLI binaries against the current server.
* When writing unit tests, refer to `pkg/config/config_test.go` for guidance on test structure, temporary config setup, and usage of Ginkgo/Gomega.

### Adding a new subcommand

1. Create a new directory under `cmd/` (e.g. `cmd/myfeature/`).
2. Define the command entry file following the pattern in `cmd/env/env.go` (a `NewCmd()` function returning `*cobra.Command`).
3. Register the new command in `cmd/root/root.go` via `rootCmd.AddCommand(...)`.
4. Place API call logic in `pkg/client/` and business logic in `pkg/handler/`.
5. If the command should work without authentication, set `Annotations: map[string]string{cmdutil.SkipAuthAnnotationKey: "true"}`.

### app create subcommand design

* Users provide a YAML spec file via `bkms-cli app create -f app.yaml`.
* The YAML is parsed into `AppCreateSpec` (defined in `pkg/handler/app/types.go`).
* Validation uses `go-playground/validator` with custom tags (`app_name`, `envvar_key`) and struct-level validators.
* CLI-side validation is intentionally lightweight (required fields + format); full business rules are enforced by the backend.
* App ID can be user-specified (`id` field in YAML) or auto-generated (name + random suffix from backend API).
* Request body conversion uses json-tagged intermediate structs (`pkg/handler/app/request.go`) serialized via `encoding/json`.

## Coding style

* For Go, follow the official Go style guide.
* We use golangci-lint (v2, config in `.golangci.yaml`) to lint and format files.
* Be consistent with existing nearby code style unless asked to do otherwise.
* NEVER leave trailing whitespace on any line.
* ALWAYS preserve the newline at the end of files.
* Every new source file starts with the MIT license header. Copy it verbatim from an existing file of the same type, for example `main.go`. See "License headers" in the repository root [`AGENTS.md`](../AGENTS.md) for placement rules and exceptions.
* Use `console.Info/Tips/Error/Debug` for CLI output rather than bare `fmt.Println`.
* For client interface tests, prefer generated mockery mocks over handwritten fake clients.

### sub-command design guidelines

* For agent-facing command references, add concise Markdown files under `.agents/prompts/`.
    - Start with a short feature summary, then common workflows, then per-subcommand examples. Prefer "short explanation paragraph + command block" for workflow sections, and avoid exhaustive flag tables unless explicitly requested.
- For edit-like commands, support both file input and literal content input when practical. Treat `--file` and `--file-content` as mutually exclusive.

## Testing

### Unit tests

* Unit tests use **Ginkgo v2 + Gomega**.
* Run all unit tests: `make test`
* Run a specific package: `./bin/ginkgo run ./pkg/config/`
* Test files follow the pattern `*_test.go` and `*_suite_test.go` alongside source files.

### E2E tests

* E2E tests live in `test/e2e-script/` and use **testscript** (`github.com/rogpeppe/go-internal/testscript`): txtar scripts drive the compiled CLI binary as a black box.
* Scripts live under `testdata/<domain>/`, one test function per domain (`app/` → `TestApp`, etc.).
* Run all: `make e2e-script-test`. Run one domain: `go test -run TestApp ./test/e2e-script/`
* **See `test/e2e-script/README.md`** for the full reference: directory layout, injected variables, custom commands, txtar/quoting gotchas, and how to add tests. Read it before writing or debugging E2E scripts.

### Historical-version matrix tests

* `test/e2e-compat/` runs GitHub Release binaries (v1.0.1+, linux/amd64) against the current bkms-server. It checks server API compatibility with released CLIs, not current CLI features.
* Each manifest command has exactly one testscript scenario, `scripts/<domain>/<command>.txtar` (spaces in the command name become `_`). The entry point is `TestCompat`, run with plain `go test` (no Ginkgo).
* When a command's flags, output stream or output fields differ between versions, branch the assertion with `[version:>=X.Y.Z]`, and make each branch match that version's real behaviour exactly. Before 1.0.3 the CLI prints errors to stdout; from 1.0.3 on, it prints them to stderr.
* The goal is to expose API compatibility problems. Never relax an assertion just to make a case pass; only change a case when the test itself is wrong.
* Run one version: `make e2e-compat-test CLI_VERSION=1.0.7`. Versions must run one by one in ascending order.
* After a CLI release, add `manifests/vX.Y.Z.txt` (new commands; `-<command>` for removed ones) and txtar scenarios for new commands.
* **See `test/e2e-compat/README.md`** for the maintenance steps and the current compatibility status.
* Shared E2E helpers (env loading, isolated config, login) live in `test/internal/e2eutil/`; e2e-script and e2e-compat both use them.

## Common workflows

* After editing Go code, run: `make lint`
* After editing Go code, run unit tests: `make test`