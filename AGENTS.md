# Go and Svelte Project: linkz

## Build & Run

- Use go-task/task as the makefile
- Build: `task build` builds the frontend, then `bin/Linkz`. The Go code embeds `frontend/build`, so a plain `go build ./...` fails until `task frontend:build` has run
- Full check before committing: `task ci` (format check, frontend build, type check and lint, vet, tests, vulnerability scan)
- Test: `go test ./... -race` callable via `task test`
- Format: `gofmt -s -w .` or `go tool goimports -w .`
- Vet: `go vet ./...`
- Mod tidy: `go mod tidy`

## Accepted sync limitation

Linkz deliberately avoids storing deletion records (tombstones) to keep file syncing simple. If computer A adds a bookmark and B syncs and deletes it, A can restore it while the bookmark is still new relative to A's last read from disk.

Treat this case as an accepted trade-off in reviews (Ponytail audit #1). Revisit it only if reliable deletion across devices becomes a requirement. Other deletion bugs remain in scope.

## Commits

- Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/): `<type>(<optional scope>): <description>`
- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`
- Write the description in the imperative, starting in lowercase, without a period at the end
- Mark a breaking change with `!` before the colon and a `BREAKING CHANGE:` footer
- Example: `fix(frontend): keep the theme button visible on small screens`
- A git hook checks this; turn it and the commit template on once per clone with `task hooks:install`

## Go Version

- Check go.mod for the current version; minimum is 1.27 for this project
- Use features available at that version; do not import packages from later stdlib

## Error Handling

- Always return errors; never discard with `_` in production code paths
- Wrap errors with context: `fmt.Errorf("operation name: %w", err)`
- Sentinel errors use exported vars: `var ErrNotFound = errors.New("not found")`

## Logging

- Use `log/slog` (available since Go 1.21), not `fmt.Println` or `log.Printf`
- Structured logs: `slog.Info("message", "key", value)`
- Debug logs: `slog.Debug(...)` — these are stripped in production by log level
- Do not use the global logger in library code; accept a `*slog.Logger` parameter

## Context Propagation

- Accept `context.Context` as the first parameter in all functions that do I/O
- Never store a context in a struct; pass it through function calls
- Always call `defer cancel()` immediately after `context.WithCancel` or `context.WithTimeout`
- Do not use `context.Background()` inside library functions; thread the context from the caller

## Naming Conventions

- Exported names: CamelCase (`GetUser`, `CreateOrder`, `ErrNotFound`)
- Single-method interfaces: end in `-er` (`Reader`, `Writer`, `Storer`, `Fetcher`)
- Unexported test helpers: lowercase, same package
- Package names: lowercase, single word, no underscores

## Testing

- Run all tests with race detector: `go test -race ./...`
- Prefer table-driven tests for any function with multiple input scenarios
- Use `testify/assert` and `testify/require` for assertions
- Integration tests: guard with `//go:build integration` build tag
- Mock via interfaces: define the interface in the package that uses it; mock it in tests
- use mockery to mock interfaces

## Goroutine Safety

- Document which types are safe for concurrent use in the type's godoc
- Use `sync.Mutex` or `sync.RWMutex` for shared mutable state; document the lock field
- Prefer channels for coordination between goroutines
- Every goroutine must have a defined termination condition
- Never start a goroutine in a function without documenting its lifecycle

## Dependency Management

- Run `go mod tidy` after any dependency addition or removal
- Prefer standard library over third-party where the stdlib solution is adequate
- Vendor: use `go mod vendor` for containerized or air-gapped builds
- Check `go.sum` into version control

## HTTP Services (if applicable)

- Standard library `net/http` is preferred unless the project already uses Gin/Echo/Chi
- Middleware signature: `func(http.Handler) http.Handler`
- Responses: structured JSON, explicit HTTP status codes, never bare `200 OK` on errors
- Route registration: document the HTTP method and path in a comment above the handler

## Interfaces

- Define interfaces in the package that depends on the behavior, not the package that implements it
- Keep interfaces small; single-method interfaces are idiomatic
- Accept interfaces, return concrete types (in most cases)
