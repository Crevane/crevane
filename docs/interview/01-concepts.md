# Concepts, anchored in this repo

Short, precise notes for an SRE interview. Every number marked *measured* was read from this cluster; everything else is a definition or arithmetic.

## 1. The three signals

| Signal | Answers | Cost shape | Backend here | Weakness |
|---|---|---|---|---|
| Metrics | *Is something wrong, and how much?* | cheap, aggregated, bounded by label cardinality | Prometheus (OTLP ingest enabled) | no per-request detail |
| Traces | *Where did this request spend its time or fail?* | per request, expensive, so sampled | Tempo | only the sampled subset exists |
| Logs | *What exactly happened?* | highest volume | Loki | slow to aggregate, easy to over-log |

The value is in the links between them, not in having all three. Here: services write `trace_id` into every request log, Grafana links a Tempo span to the Loki lines of that trace, and Loki's `trace_id` field links back. A metric alert leads to a trace, then to the log line. See [phase 6](../learning/phase6-dashboards.md).

Telemetry travels as OpenTelemetry (OTLP) from the application to a collector, so a backend can be swapped without touching an application.

## 2. Three ways to look at a system

| Method | For | Signals | Where it lives here |
|---|---|---|---|
| **RED** | request-driven services | Rate, Errors, Duration | "Service RED" board |
| **USE** | resources (CPU, memory, disk, pools) | Utilisation, Saturation, Errors | "Kubernetes USE" and "Postgres & Redis" boards |
| **Four golden signals** | any user-facing service | latency, traffic, errors, saturation | RED plus a saturation row |

Rules of thumb: RED tells you a service is unhealthy, USE tells you which resource is the reason. Saturation is the hardest to see and the one that predicts trouble. Here it is the Postgres pool (`pgxpool` acquired vs max), consumer workers in flight vs `CONSUMER_WORKERS`, and memory vs limit.

Request metrics miss asynchronous work, so the queue gets its own signals: **lag** (records behind) and **event age** (how stale the data is for a user). Event age is the better SLI, because a stuck consumer on an empty topic has zero lag and still serves stale data.

AI features need their own too: tokens per run, steps per run, guardrail triggers, tool errors and retrieval score. A looping agent returns HTTP 200.

## 3. SLI, SLO, error budget, burn rate

- **SLI**: a ratio of good events to valid events, measured from the user's side.
- **SLO**: a target for that ratio over a window (here 28 days). **SLA**: a contract with penalties, always looser than the SLO.
- **Error budget** = 1 − SLO. It is what you are allowed to spend on releases and incidents.
- **Burn rate** = how many times faster than "exactly on budget" you are spending. 1x exhausts the budget at the end of the window.

Allowed full-outage time over 28 days (arithmetic, 40,320 minutes):

| SLO | Budget | Full-outage minutes |
|---|---|---|
| 99.9% | 0.1% | 40 |
| 99.5% | 0.5% | 202 |
| 99% | 1% | 403 |

Multi-window, multi-burn-rate alerts (verified against the generated rules in Prometheus):

| Burn | Long / short window | Budget consumed in the long window | Time to exhaust at this rate | Action |
|---|---|---|---|---|
| 14x | 1h / 5m | 2.1% | 2 days | page |
| 7x | 6h / 30m | 6.3% | 4 days | page |
| 2x | 1d / 2h | 7.1% | 14 days | ticket |
| 1x | 4d / 6h | 14.3% | 28 days | ticket |

Both windows must be over the threshold. The long window shows the burn is sustained; the short one makes the alert clear soon after a fix. This is also why alerts resolve ten minutes or so after recovery, and why that is not a bug.

Why not "error rate above 1% for 5 minutes"? It pages on blips, misses slow burns and has no link to what the business can tolerate.

## 4. Sampling

| | Head sampling | Tail sampling |
|---|---|---|
| Decided | when the trace starts | after the trace is complete |
| Can keep "all errors and slow traces" | no | yes |
| Cost | negligible | memory to buffer traces, and a wait |
| Constraint | none | every span of a trace must reach the same collector |

This repo: applications sample everything (`ParentBased(AlwaysSample)`), and the gateway collector decides. It waits 10 seconds, buffers up to 20,000 traces and keeps a trace if **any** policy matches: an error, a duration over 1 second, a run with 1,000 or more output tokens, or a 25% random baseline. See `deploy/observability/otel-gateway.values.yaml`.

Consequences worth stating:
- A span arriving after the decision wait is not part of the decision.
- With more than one gateway replica you need trace-ID-aware routing (the collector `loadbalancing` exporter) in front, or one trace's spans are split across replicas.
- **Metrics must not be derived after sampling.** Tempo's own span metrics would see mostly errors and slow traces. Browser RED and Web Vitals metrics are therefore computed by a collector connector from 100% of spans *before* the sampler, and application RED metrics come from the applications themselves.

## 5. Cardinality

Every unique label combination is a separate time series. Memory and query cost grow with series count, not with sample count.

*Measured:* the gateway's request histogram is **192 series**: 12 bucket values times 16 label combinations. Across all Crevane application metrics there are about **3,300 series**, while the Kubernetes API server and etcd alone contribute about **28,000** of the **64,500** series in Prometheus. The platform usually outweighs the application. Prometheus held about 410 MiB at that size, with a 24-hour retention.

Rules used here:
- Label with the **route template** (`/deals/{id}`), never the raw path. Tested: requests to 40 unique URLs created no new series.
- Never label with user, tenant, trace or request IDs. Put those in traces and logs.
- Map unbounded values to `other`: the worker does this for event types it does not recognise, so a producer cannot create series (`services/worker/processor.go`, with a test).
- Histogram buckets sit on SLO thresholds (250 ms, 500 ms, 1 s), so a latency SLI is exact rather than interpolated.

## 6. OpenTelemetry in this repo

```
app (SDK) --OTLP--> agent (DaemonSet) --OTLP--> gateway (Deployment) --> Tempo
                                                                     --> Prometheus (OTLP)
                                                                     --> Loki (OTLP)
```

| Tier | Does | Why here |
|---|---|---|
| SDK | creates spans, metrics, logs; propagates W3C `traceparent` | semantic conventions keep names consistent |
| Agent | adds Kubernetes metadata, tails container logs, collects kubelet metrics | node-local endpoint, metadata is cheapest where the pod is known |
| Gateway | tail sampling, span-metrics connector, fan-out | one place for policy and backend credentials |

Both collectors run `memory_limiter` first and `batch` last. The first protects the collector from overload, the second reduces export calls. Reversing them is a classic mistake.

Pull versus push: platform components (kube-state-metrics, Redpanda, Postgres exporter) are scraped; applications push OTLP. A consequence that bit this repo: **pushed services have no `up` series**, so "is it alive" comes from Kubernetes readiness, and a broken pipeline looks like stale data rather than a failed scrape.

Context crosses Kafka through headers set by the producer hook. For the outbox, the trace context is stored in the row (`traceparent` column) so it survives the gap between the HTTP transaction and the relay. The browser creates the root `traceparent`, so one trace runs from a click to a SQL statement.

## 7. Alerting philosophy

- Page on **symptoms** that threaten an SLO. Put causes (CPU, memory, restarts) on dashboards, or on ticket-level alerts.
- One incident should produce one notification: group by `alertname, slo`.
- Inhibit the redundant: a critical burn suppresses the warning for the same SLO, and "metric absent" suppresses burn alerts, since no data is a different problem.
- Every alert links to a runbook and says what to do first.
- **Watch the watchers.** The pipeline has its own alerts (`CollectorGatewayDown`, `CollectorExportFailing`, `CollectorQueueNearlyFull`), written with `absent()` because `up == 0` cannot fire once a target is gone. Keep one black-box probe that does not depend on the pipeline.

## 8. Reliability patterns the code uses

- Timeouts per attempt (2 s on the pipeline-to-accounts call, with at most 2 retries), retries only for idempotent calls with jittered backoff, and a circuit breaker that opens at 50% failures over 10 or more requests. Retries without a budget amplify an outage.
- Transactional outbox: a state change and its event commit together, so there is no dual-write problem. The relay is at-least-once, so consumers are idempotent.
- Bounded agents: step cap, token budget, input cap, all counted as metrics.
- Rolling updates with `maxUnavailable: 0` and readiness gating; PDBs; at least two replicas; topology spread.
- Default-deny network policies with one allow rule per real dependency, tested by probes that must succeed and probes that must fail.

## 9. Gaps, said out loud

Interviewers respect a candidate who knows where the system is weak:
- Alert delivery is a webhook that logs; nothing pages a human.
- Retention is 24 hours in all three backends, so there is no long-term view and no durable storage beyond the cluster.
- The HPA was never observed scaling out on this laptop, so its tuning is untested under load.
- Terraform for AWS was validated and scanned but never applied, and Kafka IAM auth has not met a real MSK cluster. See [AWS swap](../aws-swap.md).
