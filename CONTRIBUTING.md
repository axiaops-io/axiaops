# Contributing to AxiaOps

Thanks for considering a contribution. AxiaOps is Apache-2.0 licensed and
open to external contributions, with a few conventions worth knowing
upfront.

## Before you start

- **Small fixes** (typos, small bugs, doc corrections) — just open a PR.
- **Anything larger** (a new detection rule, a new service integration, a
  schema change, a new feature) — please open an issue first to discuss
  the approach. This repo has strong existing conventions (RLS-enforced
  multi-tenancy, a specific handler/store pattern, a threshold table that
  shouldn't change without justification) and it's much easier to align
  before you've written the code than after.

## Getting set up

The full walkthrough — prerequisites, first-day setup, the two dev modes,
testing matrix, common workflows, and debugging — lives in
[`docs/DEVELOPER_GUIDE.md`](docs/DEVELOPER_GUIDE.md). Start there. The
short version:

```bash
make start-dev   # host-mode Go services + Postgres container, auth bypassed
make seed        # populate dummy organization/user/zombie records
make test        # Go unit tests
```

## Code conventions

Summarized in [`docs/DEVELOPER_GUIDE.md` § 3](docs/DEVELOPER_GUIDE.md), in
full per-service detail in each service's own `CLAUDE.md`
([`services/api/CLAUDE.md`](services/api/CLAUDE.md),
[`services/ingestion/CLAUDE.md`](services/ingestion/CLAUDE.md),
[`services/shared/CLAUDE.md`](services/shared/CLAUDE.md),
[`services/dashboard/CLAUDE.md`](services/dashboard/CLAUDE.md)). A few
that come up often:

- Go: always wrap errors with `fmt.Errorf("context: operation: %w", err)`;
  `slog` for logging, never `log.Printf`; every DB call needs
  `storage.WithOrganizationID(ctx, organizationID)` first — the store
  errors fast if it's missing.
- Tests: standard library `testing` only, no testify; black-box
  (`package foo_test`); no real network calls in unit tests.
- Adding a new zombie-detection rule or AWS service integration: see the
  "Adding New Detection Rules" section in
  [`services/ingestion/CLAUDE.md`](services/ingestion/CLAUDE.md) and
  update `docs/ARCHITECTURE.md` § 7 (the single source of truth for
  service coverage).

## Before opening a PR

- `make test` (or the per-service `go test ./...`) passes.
- New behavior has test coverage — this repo's golden-file/fixture-based
  tests (see `services/shared/analyzer/testdata/golden/`) are the pattern
  to follow for detection-rule changes.
- Commit messages follow [Conventional
  Commits](https://www.conventionalcommits.org/) style —
  `fix(scope): ...`, `feat(scope): ...`, `docs(scope): ...`,
  `chore(scope): ...` — matching the existing git history.
- If your change touches user-facing behavior, add an entry under
  `## [Unreleased]` in [`CHANGELOG.md`](CHANGELOG.md) (see that file's own
  "How to update" section for the exact format).

## Reporting bugs vs. security issues

Regular bugs: open a GitHub issue. Security vulnerabilities: **do not**
open a public issue — see [`SECURITY.md`](SECURITY.md) for private
reporting instead.

## License

By contributing, you agree your contribution is licensed under this
project's [Apache 2.0 License](LICENSE).
