# Cheat sheets

Every query here is executed against a live cluster by `make interview-check`, and the backend accepts all of them. On a healthy cluster a few legitimately return nothing because they only exist during a fault: OOM kills, an unavailable rollout, dead-lettered records, guardrail triggers, exporter failures, the collector-absent alert, non-ok agent outcomes, and browser traces when nobody has used the web UI. Metric and label names are the real ones. Replace the `job` or `service_name` to fit.

Port-forwards: `scripts/pf.sh observability kps-prometheus 19090:9090 /-/ready`, and the same helper for `loki` (13100:3100) and `tempo` (13200:3200).

## Names to remember

| Thing | Value |
|---|---|
| Go services (histogram, seconds) | `http_server_request_duration_seconds_{bucket,count,sum}` |
| Python services (histogram, milliseconds) | `http_server_duration_milliseconds_{bucket,count,sum}` |
| App identity in Prometheus | `job="crevane/<service>"`, pod name in `instance` |
| Route label | `http_route`, a template such as `/api/v1/deals` |
| Status label | `http_response_status_code` |
| Loki labels | `k8s_namespace_name`, `service_name`, `k8s_pod_name` |
| Log fields (JSON) | `trace_id`, `span_id`, `level` (`INFO`, `WARN`, `ERROR`), `status`, `duration_ms` |
| Span names | the route (for example `/api/v1/deals`), not an `http.route` attribute |

## PromQL

### RED
```promql
# Rate
sum by (job) (rate(http_server_request_duration_seconds_count[5m]))
# Errors (ratio)
sum by (job) (rate(http_server_request_duration_seconds_count{http_response_status_code=~"5.."}[5m]))
  / sum by (job) (rate(http_server_request_duration_seconds_count[5m]))
# Duration p95 per service and per route
histogram_quantile(0.95, sum by (le, job) (rate(http_server_request_duration_seconds_bucket[5m])))
histogram_quantile(0.95, sum by (le, http_route) (rate(http_server_request_duration_seconds_bucket{job="crevane/gateway"}[5m])))
```
The error ratio returns nothing when there are no 5xx. Add `or vector(0)` for a dashboard.

### SLI check (share of requests under 250 ms)
```promql
sum(rate(http_server_request_duration_seconds_bucket{job="crevane/pipeline",le="0.25"}[5m]))
  / sum(rate(http_server_request_duration_seconds_count{job="crevane/pipeline"}[5m]))
```
`le` values you can use exactly: 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10.

### Saturation and resources (USE)
```promql
db_client_connections_usage                                   # pool connections by state
sum by (pod) (container_memory_working_set_bytes{namespace="crevane",container!=""})
  / sum by (pod) (kube_pod_container_resource_limits{namespace="crevane",resource="memory"})   # memory vs limit
rate(container_cpu_usage_seconds_total{namespace="crevane",container!=""}[5m])
1 - avg(rate(node_cpu_seconds_total{mode="idle"}[5m]))        # node CPU
node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes   # node memory
```

### Kubernetes health
```promql
increase(kube_pod_container_status_restarts_total{namespace="crevane"}[1h])
kube_pod_container_status_last_terminated_reason{namespace="crevane",reason="OOMKilled"}   # empty unless something was OOM killed
kube_deployment_status_replicas_unavailable{namespace="crevane"} > 0                       # stuck rollout
count(kube_pod_status_ready{namespace="crevane",pod=~"gateway-[a-z0-9]+-[a-z0-9]+",condition="true"} == 1)
```
Apps push OTLP and have no `up` series. Use readiness, not `up`, for "is it alive".

### Async (Kafka, outbox)
```promql
sum by (topic) (crevane_consumer_lag)                                                       # records behind
histogram_quantile(0.95, sum by (le) (rate(crevane_consumer_event_age_seconds_bucket[5m])))  # staleness users feel
sum by (result) (rate(crevane_consumer_records_total[5m]))                                  # ok / retry_exhausted / permanent
sum by (topic) (crevane_consumer_dead_lettered_total)
crevane_outbox_pending                                                                      # unpublished rows
redpanda_kafka_under_replicated_replicas
```

### AI
```promql
sum by (outcome) (increase(crevane_agent_runs_total[10m]))
histogram_quantile(0.95, sum by (le) (rate(crevane_agent_steps_bucket[10m])))
histogram_quantile(0.95, sum by (le) (rate(crevane_agent_tokens_per_run_bucket[10m])))
sum by (tool, result) (rate(crevane_agent_tool_calls_total[10m]))
sum by (kind) (crevane_agent_guardrail_triggers_total)      # empty until a guardrail fires
sum by (model) (increase(litellm_spend_metric_total[1h]))
sum by (gen_ai_token_type) (rate(gen_ai_client_token_usage_sum[5m]))
```

### Pipeline and platform health
```promql
max by (pod, exporter) (otelcol_exporter_queue_size / otelcol_exporter_queue_capacity)   # above 0.8 is trouble
sum by (pod, exporter) (rate(otelcol_exporter_send_failed_spans_total[5m]))              # empty when healthy
absent(up{job="observability/otel-collectors", pod=~"otel-gateway.*"} == 1)
sum by (policy, sampled) (rate(otelcol_processor_tail_sampling_count_traces_sampled[5m]))
sum by (client, server) (rate(traces_service_graph_request_total[5m]))                   # service graph edges
node_timex_offset_seconds                                                                # clock skew
prometheus_tsdb_head_series
topk(10, count by (__name__) ({__name__=~".+"}))                                         # biggest series owners
ALERTS{alertstate="firing"}
```

### Patterns
| Need | Pattern |
|---|---|
| Ratio | `sum(rate(errors[5m])) / sum(rate(total[5m]))` |
| Percentile | `histogram_quantile(q, sum by (le, ...) (rate(x_bucket[5m])))` (keep `le`) |
| Trend to zero | `predict_linear(metric[1h], 4*3600) < 0` |
| Missing data | `absent(metric)` |
| Top N | `topk(5, sum by (label) (rate(x[5m])))` |
| Increase over a window | `increase(x[1h])` |

## LogQL

```logql
{k8s_namespace_name="crevane"} | json | trace_id != ""                      # lines that carry a trace id
{k8s_namespace_name="crevane"} | json | trace_id="<id>"                     # everything for one request
{k8s_namespace_name="crevane"} | json | level="ERROR"                       # errors across services
{service_name="gateway"} | json | status >= 500                             # gateway 5xx
sum by (service_name) (rate({k8s_namespace_name="crevane"} | json | level="ERROR" [5m]))   # error rate by service
sum by (status) (count_over_time({service_name="gateway"} | json [5m]))     # status mix
quantile_over_time(0.95, {service_name="gateway"} | json | unwrap duration_ms | __error__="" [5m]) by (route)
{service_name="litellm"} |= "503"                                           # provider failures
```
Notes: levels are upper case. A query that creates more than 500 series fails, so aggregate with `by`. Parsing JSON at query time is flexible but slower than a label selector, so narrow with labels first.

## TraceQL

```traceql
{ status = error }                                                   # failed spans
{ duration > 200ms }                                                 # slow spans
{ rootServiceName = "gateway" && trace:duration > 300ms }            # slow traces by entry point
{ resource.service.name = "gateway" && name =~ "/api/v1/deals.*" }   # a route (span name is the route)
{ resource.service.name = "pipeline" && status = error }
{ span.http.response.status_code >= 500 }
{ resource.service.name = "gateway" } >> { resource.service.name = "pipeline" }    # gateway span with a pipeline descendant
{ span.messaging.system = "kafka" && name =~ ".*receive.*" }         # consumer side
{ name =~ ".*publish.*" }                                            # producer side
{ name = "agent.run" }                                               # a copilot run
{ name = "agent.run" && span.agent.steps > 1 }
{ span.gen_ai.request.model != nil }                                 # LLM calls
{ span.agent.outcome != "ok" }                                       # blocked or limited runs
{ span.chaos.error = true }                                          # injected faults
{ resource.service.name = "web-browser" }                            # browser traces (when RUM traffic exists)
```
Operators: `&&`, `||`, `>>` (descendant), `>` (child), `~` (sibling). Scopes: `resource.`, `span.`; intrinsics (`name`, `status`, `duration`, `kind`) need no prefix. Attribute names here follow the newer conventions (`http.response.status_code`, `db.system.name`), so check the tag list in Grafana when a query returns nothing.

## kubectl triage

```bash
kubectl -n crevane get pods -o wide                       # status, restarts, node
kubectl -n crevane describe pod <pod>                     # events, last state, exit code, reason
kubectl -n crevane logs <pod> --previous                  # the crashed container
kubectl -n crevane get events --sort-by=.lastTimestamp | tail -20
kubectl -n crevane rollout status deploy/<svc>
kubectl -n crevane rollout history deploy/<svc>
kubectl -n crevane rollout undo deploy/<svc>              # the fastest mitigation after a bad deploy
kubectl -n crevane top pod                                # needs metrics-server
kubectl -n crevane get hpa
kubectl -n crevane get networkpolicy
kubectl -n argocd get applications                        # sync and health per app
kubectl -n observability get pods                         # is the stack itself healthy
```

| Symptom | Likely reason | First command |
|---|---|---|
| `CrashLoopBackOff` | crash on start, bad config, OOM | `logs --previous`, `describe` |
| `OOMKilled`, exit code 137 | memory limit too low or a leak | `describe`, memory vs limit panel |
| `ImagePullBackOff` / `ErrImagePull` | wrong tag, missing registry secret | `describe` events |
| `Pending` | no capacity, quota, unbound volume | `describe`, `get events` |
| Running but `0/1` ready | readiness check failing, dependency down | `describe`, hit `/readyz` |
| Timeouts, callee idle | network policy or DNS | compare caller and callee metrics |

## RED, USE and golden signals on one page

| Method | Ask | Metrics | Here |
|---|---|---|---|
| RED | is this service OK? | rate, errors, duration | `http_server_request_duration_seconds_*` |
| USE | is this resource OK? | utilisation, saturation, errors | pool usage, memory vs limit, CPU |
| Golden | is the user OK? | latency, traffic, errors, saturation | RED plus pool and worker saturation |
| Async | is data fresh? | lag, event age, DLQ, outbox backlog | `crevane_consumer_*`, `crevane_outbox_*` |
| AI | is the agent healthy and affordable? | tokens, steps, guardrails, tool errors | `crevane_agent_*`, `litellm_*` |

## SLO and burn-rate numbers

| SLO | Budget (28 days) | Full-outage minutes |
|---|---|---|
| 99.9% | 0.1% | 40 |
| 99.5% | 0.5% | 202 |
| 99% | 1% | 403 |

| Burn | Windows | Budget used in long window | Exhausted in | Action |
|---|---|---|---|---|
| 14x | 1h / 5m | 2.1% | 2 days | page |
| 7x | 6h / 30m | 6.3% | 4 days | page |
| 2x | 1d / 2h | 7.1% | 14 days | ticket |
| 1x | 4d / 6h | 14.3% | 28 days | ticket |

Formula: consumed = burn rate × window ÷ SLO window. Time to exhaust = SLO window ÷ burn rate.
