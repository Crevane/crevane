# Phase 8: reliability (load, autoscaling, zero-trust networking, incident drills)

Goal: stop trusting the system and start **proving** how it behaves under load, under failure, and under attack. Everything here was run against the live cluster, and the surprises are written down because they are the interview material.

## 1. Load testing with k6 (`loadtest/`)
| Script | Question it answers | Notes |
|---|---|---|
| `smoke.js` | do the scripts and auth work? | 1 VU, always run first |
| `load.js` | do we meet SLOs at expected peak? does the HPA react? | ramp to 80 rps, hold 5 min |
| `spike.js` | what happens when traffic outruns the autoscaler? | 130 rps exceeds the 100 rps/tenant limit on purpose: **429 is correct, 5xx is the bug** |
| `soak.js` | does anything leak? | 30 min+, read *slopes* on the USE board, not values |
| `ai.js` | does the agent path hold up? | mock model, $0, looser thresholds, own script |

Concepts worth being able to explain:
- **Open vs closed model.** `ramping-arrival-rate` keeps sending at the target rate even when responses slow down (real users). A fixed-VU loop slows down with the server and hides the problem: *coordinated omission*.
- **Thresholds mirror SLOs** (`http_req_failed`, p95 per route), so a failing test means "this build would burn error budget".
- **Tag by route name, not raw URL**, or k6 creates unbounded series (the same cardinality trap as in Prometheus).
- Requests carry `X-Load-Test: k6` so they are identifiable in logs and traces and excludable from analysis.

Measured: 33k requests, 0 failures, p95 about 3.5 ms at ~61 rps average (80 rps plateau); spike of 20.7k requests with **0 5xx**, 16.5% shed as 429.

**Honest finding:** the HPA never scaled out. Gateway peaked at 48% CPU against a 60% target, because the services are far faster than the load I am allowed to generate on a laptop. Autoscaling is configured and visible (`kubectl get hpa`), but proving scale-out needs a lower CPU target or a CPU-bound endpoint. Know this limit: a load test only exercises what it can saturate.

## 2. Autoscaling, PDBs and spreading
`minReplicas: 2` everywhere (a single pod loss or drain is not an outage), `maxReplicas` 3-4, CPU target 60%, fast scale-up (2 pods / 30 s), slow scale-down (1 pod / 60 s, 120 s stabilisation) so the system does not flap. PDB `minAvailable: 1` guards voluntary disruption (node drains). Topology spread across node *and* zone (`ScheduleAnyway`; on one kind node it is a no-op, on EKS it spreads across AZs). When an HPA owns replicas the Deployment must not set `replicas`, or every `helm upgrade` resets them (templated away).

Interview angle: HPA scales on a *lagging* metric; for bursty or queue-driven work scale on queue depth/lag (KEDA) instead of CPU.

## 3. Zero-trust NetworkPolicies (`deploy/policies/crevane-netpol.yaml`)
Default-deny in **both** directions, then one explicit allow per real dependency edge (DNS to CoreDNS only, OTLP to the collector, Prometheus scrape, service-to-service, data tier ingress, LiteLLM as the only internet egress).

`make netpol-verify` proves it with 13 probes (5 must work, 8 must be blocked, e.g. `ai-scorer -> accounts` is the agent-pivot case: a prompt-injected agent cannot reach services it has no business with). The probe was run **before** applying the policies too, so the forbidden edges demonstrably succeeded first: a security test that has never failed proves nothing.

Lessons learned live:
- kind's default CNI (kindnet) enforces NetworkPolicy here; no Calico needed. Verify enforcement empirically, never assume (many CNIs silently ignore policies).
- The namespace enforces Pod Security `restricted`, so a naive debug pod is rejected. The probe pod complies instead of weakening the guardrail.
- Applying to the live system exposed a gap: `postgres-exporter` was scraped fine but could not dial Postgres. Default-deny means each client needs its **own egress rule AND the server's ingress rule**. The symptom was a scrape *timeout*, because a dropped packet looks like a slow service, not a refused one.

## 4. Incident drills (`drills/`)
```
make drill-list              # 10 scenarios
make drill                   # BLIND: random fault, background traffic, you investigate
make drill-reveal            # answer, signals, root cause, mitigation, then reverts
make drill-run S=slow-llm    # not blind, to learn what a signal looks like
make drill-fix               # revert anything active
```
| Scenario | Signature to learn |
|---|---|
| slow-llm | one long child span; CRM RED unaffected (blast radius contained) |
| llm-outage | copilot errors while gateway SLO stays green |
| runaway-agent | tokens/steps per run shift right; step-limit guardrail trips |
| worker-failing | **sync SLOs green**, async retries and DLQ rising |
| kafka-lag | silence is the symptom: lag slope, zero consumption, no errors |
| db-lock | 502 after the 10 s header timeout, other DBs fine, ungranted locks |
| bad-deploy | rollout stuck, users unaffected (maxUnavailable 0): needs its own alert |
| oomkill | `lastState.reason=OOMKilled`, CrashLoopBackOff |
| netpol-block | caller shows timeouts, callee shows zero traffic and looks healthy |
| telemetry-blackout | apps fine, dashboards flat: observability itself failed |

Method to practise every time: **impact -> scope -> signal -> root cause -> mitigation**, mitigate before root-causing, then pivot metric -> trace -> log.

Every scenario was run for real and its write-up corrected where reality differed. Examples: only *new-lead* events reach the worker's notify step (so the runner now generates leads); an OOM limit low enough to kill pods **replaces healthy pods before the first request kills them** (full outage of that dependency, not a degradation, so the write-up now says so, and the lesson is canary rollouts plus meaningful readiness probes).

Not included on purpose, and why: a *cardinality explosion* drill. I tested it: 40 requests to unique URLs created **no** new series, because the services record the matched route pattern (`/accounts/{id}`), not the raw path. That is the correct design, and the lesson is knowing to check it. The same applies to *retry storm*: retries are bounded with jittered backoff and a circuit breaker (`crevane_client_circuit_breaker_state`), which `slow-llm` and `worker-failing` exercise.

## 5. Monitoring the monitors
The blackout drill exposed a real gap: nothing watched the collectors. Added `deploy/observability/collector-monitoring.yaml` (PodMonitor plus 3 alerts) and the agent now exposes self-metrics. `CollectorGatewayDown` uses `absent()` because `up == 0` cannot fire when the target has vanished. Verified by re-running the drill and watching it fire. Runbook: `docs/runbooks/telemetry-pipeline.md`.

## 6. Incidents that happened by accident (also material)
- **Mac rebooted mid-session**: podman VM and kind node were down, `/tmp` wiped. Recovery: `podman machine start`, `podman start kind-control-plane`, `make vm-clock-sync`. State survived because it is on PVCs, which is the point of persistence.
- **Orphaned load generators**: `cd x && cmd &` backgrounds the whole list, so `$!` was a subshell and 15 k6 processes piled up (225 rps of unintended load). The gateway was then **OOMKilled at its 128Mi limit** (peak 125Mi) with requests stuck on a 10 s upstream timeout. Two findings: process hygiene in test tooling, and the gateway has no cap on in-flight requests (no load shedding by concurrency). A good follow-up exercise: add a concurrency limiter and re-run `db-lock`.
- **Rate limiters bite your own tooling**: auth is 20/min and API 6000/min per tenant, so repeated test logins returned 429/empty tokens. Know your own limits before blaming the system.
