## Purpose

* These brief instructions help LLM agents navigate working in the bkms-server repo.
* **Humans** are always responsible for changes being proposed and must pre-review all agentic work before turning it into a PR.

## Context

You are in the bkms-server repo, helping implement features, fix bugs, and refactor existing code.

Source files in this repo can be very long.  Check their size to consider if
you really need to read the entire thing.

If tools such as `rg` (ripgrep), `gh`, `jq`, or `prek` are not found, ask
the user to install them. ALWAYS prefer using `rg` rather than `find` or `grep`.

## Source code

* bkms-server is a Gin REST API service implemented in Go.
* API definitions and request/response types are located in each feature package's router, handler, and serializer packages.
* Unit tests are placed in each package's directory, following Go conventions.
* Some design notes can be found in `design_notes/`.
* When writing tests, always refer to `pkg/extension/component/evaluate_test.go` for guidance on code structure and the usage of common utils and db factories.
* Test context descriptions (`Describe`, `Context`, `It`, etc.) MUST be written in English. Comments inside test bodies may use Chinese.
* When a unit test needs a store, use `testutil.NewStore(GinkgoT(), XxxMeta)`; when it needs the database handle, use `testutil.NewDB(GinkgoT())`. See `pkg/extension/bscpcfg/model/store_test.go` for the pattern.
* When a unit test needs Redis, prefer initializing the shared test client via `redis.InitClientForTest()` (`pkg/infras/redis`, typically in `BeforeSuite`) and using `redis.Client()`, rather than spinning up a separate `miniredis` instance per test.
* When a unit test needs a service or other FX-provided dependency, construct and inject it via the fx framework: use the package's `FxModule` with `fxtest.New` + `fx.Populate`. Do **not** call constructors like `NewService(...)` directly in tests.
* Do **not** mock stores (no stub/fake store, no `mockey.Mock` on `*store.GenericStore` methods). Operate against the test database and assert persisted data. Only mock store methods after confirming with the user, and only when hitting the real DB is prohibitively expensive.
* Prefer using `dbfactory` helpers (e.g., `dbfactory.TrpcApplication`, `dbfactory.Env`) to create test resources, rather than manually inserting records into the database.

## Coding style

* For Go, follow the official Go style guide.
* Prefer using [`samber/lo`](https://github.com/samber/lo) where it simplifies code without harming readability. Common helpers already used in this codebase include:
  - Pointer helpers: `lo.ToPtr`, `lo.FromPtr`, `lo.FromPtrOr`, `lo.EmptyableToPtr`
  - Collection helpers: `lo.Map`, `lo.Filter`, `lo.FilterMap`, `lo.Find`, `lo.MapEntries`, `lo.Keys`, `lo.Values`, `lo.Uniq`, `lo.Contains`
  - Other useful helpers: `lo.Coalesce`, `lo.Ternary`, `lo.Must`, `lo.If` / `lo.Else`
* For logging conventions, refer to [`README.md#日志使用`](README.md#日志使用): use `pkg/common/logging`, prefer passing a real `context.Context`, use `NoContext` APIs only when no real context is available, and use `*Attrs` APIs for `slog.Attr` structured fields.
* Wrap errors with [`github.com/pkg/errors`](https://github.com/pkg/errors) (`errors.Wrap` / `errors.Wrapf`). Do not use `fmt.Errorf` to wrap errors; `fmt.Errorf("%w: %w", err, sentinel)` is also disallowed. To mark a lower-level error with a sentinel (e.g. taskq unrecoverable failures, or invalid config that a handler maps to 4xx), wrap the sentinel and fold the cause into the message: `errors.Wrap(taskq.ErrStopRetry, "reason")` or `errors.Wrapf(taskq.ErrStopRetry, "reason: %v", err)`. This drops the cause from the chain, so when callers must match the cause or read its fields, return a typed error instead (see "注意事项" in `pkg/common/bkerrs/README.md`).
* **NEVER `return err` bare when propagating an error upwards** — every layer adds what it was doing, with `Wrapf` folding in identifiers, so the message chain alone pinpoints the failure. Two exceptions: sentinels matched upstream by `errors.Is` still get wrapped (wrapping preserves `errors.Is`), and skip the wrap when the layer directly below already located the failure.
* Never log an error and also return it, or it shows up twice — log only where the error is genuinely swallowed, otherwise let the final handler log it once.
* Avoid redundant defensive checks when callers or an earlier stage already guarantee the invariant (e.g. `nil` checks on variadic option funcs, or re-checking non-empty fields already validated before the call). Validate at boundaries rather than repeating guards across internal layers.
* We use golangci-lint to lint and format our files.
* Be consistent with existing nearby code style unless asked to do otherwise.
* NEVER leave trailing whitespace on any line.
* ALWAYS preserve the newline at the end of files.
* Every new source file starts with the MIT license header. Copy it verbatim from an existing file of the same type, for example `main.go`. See "License headers" in the repository root [`AGENTS.md`](../AGENTS.md) for placement rules and exceptions.

### Running our tests

* ALWAYS use `ginkgo`, the tests are `ginkgo` based.
* ALWAYS use `-gcflags="all=-l -N" --cover --coverprofile cover.out` flags.
* When running tests, prefer specify the module path like `./bin/ginkgo run ./pkg/arrangement/values/` is possible.
* run `make test` to run all tests.

### Common workflows

* After editing Go code, run: `make lint`
* After editing Go code, run tests: `./bin/ginkgo {TEST_FILE}`
* After editing scripts under `pkg/extension/component/devmode/assets`, update the corresponding tests under `pkg/extension/component/devmode/assets/tests`, run `just lint && just test` to verify

#### Add new REST APIs

* make changes to the router, handler, and serializer files in each feature package
* keep handler code simple, place complex logic in other modules
* return errors as described in "Returning errors from handlers" below
* add Swagger annotations and run `make apidocs`
* In Swagger annotations, only declare `@Failure 400`; do NOT add other error codes such as 401, 403, 404, or 5xx (e.g. a handler should have just `@Success 200` and `@Failure 400 {object} bkerrs.GinErrorOutput`)
* `make build` to build the binary

#### Returning errors from handlers

Applies whenever you write or modify a handler. Full reference (message rules, error code priority, where rules live, handler-package helpers): [`pkg/common/bkerrs/README.md`](pkg/common/bkerrs/README.md).

**Do NOT write `bkerrs.AbortWithErr(c, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "..."))` without rules in handlers, even if nearby code does.** It is the legacy pattern; this rule overrides "be consistent with nearby code". Use case 2, 5 or 6 below instead. Do not use `bkerrs.ErrCodeInternalError` either.

Pick the first case that applies:

1. `err` already carries an API error (from `ginutils.BindURI` / `BindJSON`, `perm.Validate*`, or any function returning `*bkerrs.Error`): `bkerrs.AbortWithErr(c, err)`. Do not wrap it again.
2. **Default** for errors returned by a service or store call whose lookup key comes from this request: `bkerrs.AbortWithErr(c, errors.Wrapf(err, "get env %s", envID))`. You do not choose a code: the error exit returns 404 / 409 for store "not found" / "already exists" and 500 for everything else.
3. Some domain errors should become a specific 4xx: same as case 2, plus rules, e.g. `bkerrs.WhenIs(model.ErrUnknownSwitch, bkerrs.ErrCodeInvalidArgument, i18n.Msg("unknown cfg switch key"))`. Check the domain's `apierrs` package (e.g. `pkg/core/env/apierrs`) for existing rules first. Only map errors caused by user input; never map downstream failures to 4xx.
4. The whole error means the user's input is malformed, breaks a business rule, or the resource they asked for does not exist: `bkerrs.AbortInvalidArg(c, err, i18n.Msg("invalid version ID"))` / `bkerrs.AbortInvalidRequest(c, err, i18n.Msg("..."))` / `bkerrs.AbortNotFound(c, err, i18n.Msg("..."))`. These take no format args; for a dynamic value use `bkerrs.AbortWithErr(c, bkerrs.Wrapf(err, code, i18n.Msg("... %s"), v))`.
5. `bkerrs.AbortInternal(c, errors.Wrap(err, "get build config"))` when the failure can never be the user's fault:
    * a downstream API call (BCS, BK-CI, BK-Monitor, IAM, Kubernetes, Helm, ...);
    * a lookup by a system-generated ID that the server itself holds (not one read from the URL, query or body: an ID the user sends is user input until `perm.Validate*` or an earlier lookup in this handler has confirmed it exists);
    * a lookup keyed by a resource already loaded in this request, e.g. the build config of an `app` returned by `perm.ValidateAppByID`. A missing record there means inconsistent data, so case 2 would wrongly return a 404.

    Ask: "could this fail because the user passed a bad ID or name?" If yes, use case 2; if no, use case 5. For List / Count calls, which never return "not found", both give a 500; use case 2.
6. Internal like case 5, but some domain errors must still become 4xx via rules: `bkerrs.AbortWithErr(c, bkerrs.Wrap(err, bkerrs.ErrCodeInternalServerError, "create default env"), rules...)`. A matching rule overrides the 500.

Helpers inside a handler package that return `error` instead of aborting choose the code themselves; see "不中止请求的 helper" in the reference.

Global rules (`ginutils.GlobalErrorRules`, e.g. BSCP disabled) apply automatically and take priority over the code a handler chose, including `AbortInternal`; do not map them in handlers. Model, service and store code returns domain errors (sentinels or typed errors) wrapped with `errors.Wrap`; the handler decides the code. Do not add `bkerrs` to new non-handler code, even though a few legacy packages still use it.

Error codes and `details[].code` are an API contract that `bkms-ui` branches on (e.g. `INVALID_ARGUMENT` from the Rainbow TConf URL check). Search `bkms-ui/src` before changing one. Legacy code sometimes marks internal failures as 4xx (e.g. a failed List returning `INVALID_REQUEST`). Read the callee: if it cannot return a user-input error, switch to case 2 or 5.

Messages that users see (shortcut msg, `WhenIs` / `Errorf` / `Wrapf` format) are complete sentences marked with `i18n.Msg`, e.g. `i18n.Msg("invalid version ID")`, never a developer phrase like `"parse version ID"`; run `make i18n`, fill in `pkg/common/i18n/locales/zh-cn.po`, and reuse an existing msgid with the same meaning. Developer context (`errors.Wrap` / `Wrapf`, messages with an internal code) is never marked. Pass dynamic values as format args, never `fmt.Sprintf`, and never write `bkerrs.New(code, err.Error())`. Details: "msg 怎么写" and "注意事项" in the reference.

Tests run without a language header, so responses use the English source text. When a change moves a status code (e.g. 500 to 404), update or add a test asserting it, and update matching assertions in `tests/apis/**/*.bru`.

#### Database model & migrations

* Models are persisted with `GenericStore` (`pkg/store`): define a `store.Meta` and named `Opt`s in the model package, and get the store with `store.Of(db, XxxMeta)`; do not define a per-model Store interface. Read `design_notes/generic_store.md` first, and use `pkg/core/app/store.go` as a full example (hooks, unique keys, aggregation).
* Domain code receives `*mongo.Database` explicitly instead of accessing `storereg.G()`. Only a function in a database access file such as `store.go` that itself reads or writes more than one model lists those models in its doc comment, since the signature no longer shows them. Service, handler, and task functions do not add this comment.
* When adding new migrations, read the guide in `README.md`, specifically the "数据库迁移" section
* ALWAYS add a comment for extra indexes in the store source file
* Secret fields (passwords, tokens, sensitive env var values) on models that may be written to operation records MUST carry an `audit` struct tag (`audit:"mask"` or `audit:"mask,if=IsSensitive"`), see `pkg/misc/audit/sanitize.go`.
* Before writing code that touches multi-tenancy (`Meta.TenantScoped`, `store.TenantAll` / `store.TenantOf`, tenant in ctx, taskq envelope, tests of tenant scoped collections), read `design_notes/tenant_isolation.md`

#### Calling external systems

* Check permissions in BKMS first, then call external systems (BKCI, BCS, etc.) as the current tenant's platform virtual account: use `platformaccount.MustGetCaller(ctx)` in request handling paths, and `platformaccount.GetCaller(ctx)` where there may be no logged-in user. Do not use `auth.MustGetUser` / `auth.GetUser` as the caller identity. Ensure `ctx` carries the target tenant ID so the matching tenant account is resolved.
* Some calls intentionally keep the user's own identity (e.g. custom pipelines, reading BSCP configs, linking repositories via Git OAuth). Before adding or changing an external call, read `design_notes/platform_account_external_calls.md` and update its call-site tables.

### API Tests

#### Pre-requirement: Start local bkms-server service

- compile the latest binary: `make build`, IMPORTANT: only run if `.go` files updated
- restart the server: cd `tests/`, `just down && just up-locbin`

### Run bruno tests

- IMPORTANT: before running tests, re-compile and restart the service if necessary
- In `tests/apis`
- Test directory recursively: `bru run --env-file ./environments/local.bru -r {DIR}`
- Test single file: `bru run --env-file ./environments/local.bru -r {FILE}`

### New bruno test cases guideline

- Use `tests/apis/app_config_files/set_content_of_normal_should_succ` as a reference
- Test cases within the same sub-folder can have sequential dependencies
- Tests in different directories should remain isolated
