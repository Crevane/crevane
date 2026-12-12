# Event processing success

**Alert:** `ErrorBudgetBurn` for `slo=event-processing-success` | **Owner:** platform | **Boards:** Crevane / Service RED (service=worker), Crevane / SLOs & error budgets

## What this SLO protects
Events must not end in the DLQ. Inspect it: `kubectl -n crevane exec redpanda-0 -- rpk topic consume crm.dlq --format json -X brokers=redpanda.crevane:9092`. The dlq.error header says permanent (poison/invalid) vs retry_exhausted (a dependency outage).

## 1. Triage
- 5m window only = blip. 1h and 6h together = sustained: users are failing now.
- Scope it: which `http_route` and status code? One tenant or all? Tempo: `{ resource.service.name = "worker" && status = error }`
- Recent deploy? `kubectl -n crevane rollout history deploy/worker`

## 2. Diagnose
1. Service RED board, "Routes ranked by error ratio" names the route.
2. Open an error trace: the deepest red span is the failing hop. Compare with a healthy trace for the same route.
3. Logs: `{k8s_namespace_name="crevane", service_name="worker"} | json | level="ERROR"`, click trace_id.
4. Saturation: DB pool waits, memory vs limit, restarts (Kubernetes USE board); downstream circuit breaker (`crevane_client_circuit_breaker_state`).

## 3. Mitigate first
- Bad deploy: `kubectl -n crevane rollout undo deploy/worker`
- Overload: `kubectl -n crevane scale deploy/worker --replicas=N`, or tighten the gateway rate limit.
- Dependency down: the breaker fails fast; confirm the degraded behaviour is acceptable and communicate.

## 4. Verify
5m burn rate below 14 and the alert resolves (expect 5-10 minutes after the fix).

## 5. Afterwards
Post-mortem if more than 10% of the 28-day budget was consumed. Add the signal that would have caught it sooner.
