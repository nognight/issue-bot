# Repository Guidelines

## Project Structure & Module Organization

The AI Coding Agent Bot is at the architecture proposal stage. Read [README.md](README.md) for the design, component responsibilities, and implementation roadmap. The repository currently contains documentation only.

- Put future Go entry points in `cmd/gateway/` and `cmd/worker/`.
- Keep core logic in `internal/` and provider and runtime adapters in subpackages such as `internal/provider/github/` and `internal/agent/codex/`.
- Use `configs/` for configuration examples, `deployments/` for deployment definitions, and `tests/fixtures/webhooks/` for sanitized webhook payloads.

## Build, Test, and Development Commands

There is no Go module, Makefile, or local service to run yet. Once the Go module and relevant packages exist, use these commands from the repository root:

- `go build ./...` compiles all packages.
- `go test ./...` runs the test suite.
- `go run ./cmd/gateway` and `go run ./cmd/worker` start the local processes once their entry points and configuration are in place.

## Coding Style & Naming Conventions

Format Go files with `gofmt -w <file.go>` and use its tab indentation. Use short, lowercase package names, as in `internal/webhook/`. Follow Go conventions for exported names such as `WebhookAdapter`. Keep provider-specific behavior in adapters and verify webhook signatures against the raw request body before parsing JSON.

## Testing Guidelines

Use Go’s standard `testing` package. Place unit tests beside the code in `*_test.go` files and name test functions `TestXxx`. Put contract and integration tests in `tests/contract/` and `tests/integration/`. Cover command parsing, authorization, duplicate webhook delivery, and task recovery as those components land. Keep credentials out of fixtures. The project has no coverage threshold yet.

## Commit & Pull Request Guidelines

Git history is unavailable in this checkout. Use a short, imperative commit subject, such as `Document webhook event normalization`. In pull requests, summarize the change, link a related issue when available, and report what you verified. Update the relevant README sections when implementation changes the proposed design or configuration.
