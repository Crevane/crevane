# Phase 6: Dashboards as code and signal correlation

Grafana -> Dashboards (folder "Crevane"). Source of truth is Python in `deploy/dashboards/src/`; `make dashboards-up` renders ConfigMaps that Grafana's sidecar loads.
**Never hand-edit these in the UI**: changes are overwritten. Edit the Python, re-render, review the diff in git.

| Board | Question it answers | Method |
|---|---|---|
| Service RED | Is service X healthy? Which route is slow or failing? | RED (Rate, Errors, Duration) + saturation |
| Kubernetes USE | Is the platform out of resources? | USE (Utilisation, Saturation, Errors) |
| Kafka & async | Are users seeing stale data? Is anything dead-lettered? | lag, **event age** (the SLI), outbox backlog |
| LLM, agents & RAG | What does AI cost? Are agents looping? Is retrieval any good? | cost + control-flow health + retrieval quality |
| Postgres & Redis | Is a datastore (or its client pool) the bottleneck? | USE per datastore |
| Frontend Web Vitals | What do real users experience? | share of "good" LCP/INP/CLS/FCP/TTFB |
| SLOs & error budgets | Are we burning budget? Were alerts delivered? | burn rate, multi-window |

## Design rules (say these in an interview)
1. **Percentiles from histograms, never averages.** Averages hide the tail; users live in the tail.
2. **Error rate is a ratio**, not a count: meaningful at any traffic level, and what an SLO needs.
3. **Route templates, not raw paths**, as labels: bounded cardinality (a raw `/deals/<uuid>` label would create a series per deal).
4. **Top row = health at a glance; below = detail; bottom = pivot to traces and logs.** An on-call engineer should know in 5 seconds whether to keep reading.
5. **Every panel has a reason** (the `description`), because dashboards rot into walls of charts nobody trusts.
6. **Dashboards are tested.** `make dash-check` executes every panel query against the real backends: it caught wrong metric names and a missing metric before you did.
7. **Unbiased metrics before sampling.** Browser RED/vitals come from a collector connector that sees 100% of spans *before* tail sampling; Tempo-derived metrics would be skewed toward errors and slow traces.

## Correlation: metric -> trace -> log in three clicks
- Metric panel shows p95 spike on `/api/v1/deals` -> Service RED "Slowest recent traces" panel (TraceQL) -> open the trace.
- In the trace, the span detail links to Loki logs for that `trace_id` (Tempo "tracesToLogs" is configured); in Loki, the `trace_id` field links back to Tempo (derived field).
- Service graph (Explore -> Tempo -> Service graph) shows `user -> ingress -> web -> gateway -> accounts/pipeline -> postgres/redis` with rate, errors and latency per edge.

## Things to try
- Run `scripts/traffic.sh 120`, then watch RED and the service graph fill in.
- Inject a pipeline fault (Phase 2 chaos) and find the origin using only: RED board -> error trace -> logs.
- Kill Kafka consumer pods and watch lag and event age climb on the Kafka board while the HTTP boards stay green: *async failures are invisible to request-based monitoring*.
