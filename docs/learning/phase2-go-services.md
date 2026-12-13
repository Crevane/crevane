# Phase 2: Go services - what to look at in Grafana

Architecture: gateway (auth, rate limit, proxy) -> accounts | pipeline | catalog. Postgres (db per service), Redis.
`pipeline` calls `accounts` on deal creation, so you get a real 3-hop trace.

## Try it
    make gw-forward &              # localhost:18080
    scripts/traffic.sh 120         # synthetic CRM traffic (demo@example.com / demo-password)

## Explore (Grafana -> Explore)
Traces (Tempo, TraceQL)
- `{ resource.service.name = "gateway" && span.http.route =~ "/api/v1/deals.*" }`  -> open one: gateway -> pipeline -> accounts -> SELECT
- `{ status = error }` errors only; `{ duration > 200ms }` slow only
- `{ span.chaos.error = true }` spans where a fault was injected

Metrics (Prometheus, PromQL) - RED
- Rate:     `sum by (job) (rate(http_server_request_duration_seconds_count[5m]))`
- Errors:   `sum by (job) (rate(http_server_request_duration_seconds_count{http_response_status_code=~"5.."}[5m])) / sum by (job) (rate(http_server_request_duration_seconds_count[5m]))`
- Duration: `histogram_quantile(0.95, sum by (le, job) (rate(http_server_request_duration_seconds_bucket[5m])))`
- Saturation: `db_client_connections_usage`, `db_client_connections_waits`, `go_goroutine_count`, `go_memory_used_bytes`
- Business/other: `crevane_deals_stage_transitions_total`, `crevane_cache_requests_total`, `chaos_injected_total`

Logs (Loki): `{k8s_namespace_name="crevane"} | json | trace_id != ""`; click the TraceID link to jump to Tempo.

## Fault injection (pipeline has CHAOS_ENABLED=true locally)
    kubectl -n crevane port-forward svc/pipeline 18081:80 &
    curl -X POST localhost:18081/internal/chaos -d '{"path_prefix":"/deals","latency_ms":300,"error_rate":0.4,"error_code":503}'
    curl -X POST localhost:18081/internal/chaos -d '{}'     # reset
Notice the error ratio shows at BOTH gateway and pipeline: use a trace to find the origin.

## Design choices worth being able to explain
- Route templates (`/deals/{id}`), never raw paths, as span names / metric labels / log fields -> bounded cardinality.
- Histogram buckets align with SLO thresholds (100ms/250ms/500ms/1s/2.5s) so latency SLIs are exact.
- /healthz (liveness) never checks dependencies; /readyz does. Drain delay on SIGTERM -> zero-downtime rollouts.
- Client: per-attempt timeout, retries only for idempotent calls with jittered backoff, circuit breaker; rate limiter fails open.
- 4xx are not span errors; 5xx are (OTel HTTP semconv). Unknown errors are never leaked to clients.
- Tail sampling at the gateway collector keeps errors + slow traces; app head sampling is AlwaysSample.
