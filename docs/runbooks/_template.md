# <SLO name> runbook

**Alert:** `ErrorBudgetBurn` for `slo=<slug>` | **Pages:** critical (1h/5m, 6h/30m) | **Tickets:** warning (1d/2h, 4d/6h)

## 1. Triage (first 5 minutes): what is the blast radius?
- Which SLO and which window? A 5m-only spike is a blip; 1h and 6h together is real.
- Who is affected: all tenants, one route, one tenant?
- Recent change? `kubectl -n crevane rollout history deploy/<svc>`

## 2. Diagnose: symptoms before causes
1. Service RED board: which route and status code?
2. Traces: `{ resource.service.name = "<svc>" && status = error }`: which hop failed?
3. Logs: `{k8s_namespace_name="crevane", service_name="<svc>"} | json | level="ERROR"`, click the trace_id.
4. Dependencies: DB pool, Kafka lag, LLM provider, service graph.
5. Saturation: memory vs limit, restarts, CPU (Kubernetes USE board).

## 3. Mitigate first, root-cause later
Roll back / scale out / shed load / fail over / disable the feature.

## 4. Verify recovery
The 5m burn rate drops below threshold and the alert resolves (allow 5-10 minutes: the short window must clear).

## 5. Afterwards
Blameless post-mortem if more than 10% of the 28-day budget was consumed.
