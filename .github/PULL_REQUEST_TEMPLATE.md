## What and why

<!-- One or two sentences. Link the issue: Fixes #123 -->

## How I verified it

<!-- A command you ran, a screenshot, or a trace/log line. "It compiles" is not verification. -->

## Checklist

- [ ] Tests added or updated, and `go test ./... -race`, `pytest`, `npm test` pass
- [ ] Telemetry covered (span, RED metric, trace-correlated log) for new behaviour
- [ ] Runbook or SLO updated if failure behaviour changed
- [ ] Generated files regenerated (`make dashboards`, `docs/architecture/src/render.sh`)
- [ ] No secrets, and any local-only setting is noted in `SECURITY.md`
- [ ] Commits follow Conventional Commits
