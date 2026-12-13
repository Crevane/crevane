# Contributing to Crevane

Thanks for helping. This project is both a working CRM and a teaching lab for observability, so changes that make behaviour easier to see and reason about are especially welcome.

## Before you start

- Open an issue for anything larger than a small fix, so we can agree on the approach first.
- Small fixes, docs and tests can go straight to a pull request.
- By contributing you agree your work is licensed under Apache-2.0 and that you follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Set up

You need Go (see `go.mod`), Node 22+, Python 3.12 with [uv](https://docs.astral.sh/uv/), and for the cluster: Podman, kind, kubectl and Helm. See the [README](README.md) for the full quick start.

```sh
go test ./... -race                 # Go services and the shared platform library
cd ai  && uv sync --all-extras && uv run pytest -q
cd web && npm ci && npm run typecheck && npm run lint && npm test
```

## Conventions

**Commits** follow [Conventional Commits](https://www.conventionalcommits.org): `type(scope): subject`, imperative, under 72 characters. Types: `feat`, `fix`, `docs`, `test`, `build`, `ci`, `chore`, `refactor`, `perf`. One logical change per commit, with the files of that change only. The body explains why, not what.

**Telemetry is part of the feature.** A new endpoint, consumer or agent step needs its span, its RED metrics (route pattern, never the raw path) and trace-correlated logs. If it can fail, add or update the runbook and, if it affects users, the SLO.

**Metric names** use the `crevane_` prefix for custom metrics. Keep label values bounded (route patterns, status classes, enum values; never IDs, emails or free text).

**Generated files are committed.** After changing `deploy/dashboards/src` run `make dashboards`; after changing `docs/architecture/src` run `docs/architecture/src/render.sh`. CI fails if they drift.

**Security.** Never commit credentials. Local-only relaxations must be called out in `SECURITY.md`.

## Pull requests

1. Fork, branch from `main`, keep the change focused.
2. Make sure the three test commands above pass.
3. Fill in the pull request template, including how you verified the change (a command, a screenshot, a trace).
4. A maintainer reviews. Expect questions about failure modes and telemetry.

## Reporting bugs

Use the bug template. The most useful reports include the trace ID or the log line.
