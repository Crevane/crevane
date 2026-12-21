# System-design round: observability for a 100-service platform

A common SRE interview format: *"Design the observability for a platform with about 100 microservices on Kubernetes. Cover metrics, logs, traces, alerting and cost."* This is a worked answer, built by scaling up what this repo already does. Numbers are illustrative and labelled as such; use your own assumptions in the room and say them out loud.

## 1. Clarify first (two minutes)

Ask, because the answers change the design:
- How many services, pods, requests per second? Is traffic spiky?
- Who are the users of the telemetry: on-call, developers, product, security?
- What is the failure cost? (Revenue per minute decides how much redundancy you buy.)
- Retention and compliance: how long, and is there personal data in logs?
- Existing tools and team size? A team of three cannot run a fleet of stateful backends.
- Multi-region or multi-cluster? Multi-tenant?

State your assumptions. For example: 100 services, 1,500 pods, 20,000 requests per second at peak, three clusters, one platform team of five.

## 2. Requirements

**Functional:** metrics, traces and logs for every service, correlated; SLO-based alerting; dashboards; self-service for developers.
**Non-functional:** the observability stack must be more reliable than what it observes; bounded cost; low overhead on applications; no single team becomes the bottleneck.

## 3. High-level architecture

```
 apps (OTel SDK)  --OTLP-->  node agent (DaemonSet)  --OTLP-->  gateway collectors (scaled)  --> Traces backend
                                                                                              --> Metrics backend
 platform exporters (kube-state-metrics, node) --scrape-->                                    --> Logs backend
                                                                                              
 Metrics backend --> rules --> Alertmanager --> paging / tickets        Grafana reads all three
```

Same shape as this repo, with the parts that did not matter at small scale now doing real work:

| Layer | Small (this repo) | At 100 services |
|---|---|---|
| Instrumentation | OTel SDK, manual and auto | shared library per language that sets resource attributes, propagation and defaults; teams add business spans |
| Agent | one DaemonSet | same, with resource limits and a bounded queue |
| Gateway | 1 replica | many replicas behind a **trace-ID-aware load balancer tier**, so tail sampling sees whole traces |
| Metrics | one Prometheus, 24 h | sharded or horizontally scalable store (Mimir, Thanos, or a managed service) with long retention |
| Traces | Tempo, local disk | Tempo on object storage |
| Logs | Loki, local disk | Loki on object storage, or a managed service |
| Alerting | Alertmanager, webhook | HA Alertmanager, real paging provider, routing by team label |

## 4. Deep dives

### Metrics
- Scrape platform components, push application metrics through OTLP. Record RED in every service from a shared library, so every service gets the same metric names for free.
- **Cardinality is the main cost driver.** Enforce limits in two places: a review rule (no IDs as labels, route templates only) and a technical limit at ingestion (per-tenant series cap, with an alert when a team approaches it). Report series count per team so cost has an owner. In this repo the platform (API server, etcd) was about 28,000 of 64,500 series versus about 3,300 for the apps, so measure before you blame developers.
- Long-term storage and downsampling: keep raw data for days, downsampled for months.

### Traces
- Tail sampling to keep every error and slow trace plus a small baseline, as here. Scale it with a two-tier gateway: a load-balancing tier routing by trace ID, then a sampling tier.
- Compute metrics from traces **before** sampling, never after, or error rates are biased.
- Propagate context through queues and async work (store the context in the message or outbox row).
- Cost control by sampling policy per service tier: critical paths keep more, noisy health checks keep none.

### Logs
- Structured JSON, with `trace_id`, service and level. Collect from container stdout with the agent.
- Index only a few low-cardinality labels. Put the rest in the content.
- Drop or sample noisy lines at the collector, redact sensitive fields at the collector as well as in the app.
- Set retention by value: errors longer, debug briefly.

### Alerting and SLOs
- Every service tier gets SLOs: availability and latency at least, plus freshness for async and quality for AI.
- Generate multi-window multi-burn-rate alerts from a declarative SLO definition, so nobody hand-writes thresholds. This repo does exactly that with one custom resource per SLO.
- Route by a `team` label to the owning team. Group so one incident is one page. Inhibit downstream noise.
- Every page links to a runbook. A page without an action is deleted or demoted.
- Watch the watchers: the pipeline's own health, absence alerts, a dead-man's-switch and an external black-box probe.

### Multi-tenancy and self-service
- A tenant per team or per environment in the backends, with quotas and per-team dashboards and cost reports.
- Dashboards as code, generated from a short definition and tested against the real backends. This repo does this, and its checker found wrong metric names.
- A "golden path" template: a new service gets the SDK setup, dashboards, an SLO and a runbook stub automatically.

## 5. Reliability of the observability stack itself

- Run it in a separate failure domain where possible, and give collectors priority classes so they are the last thing evicted.
- Collectors use `memory_limiter`, bounded queues and retries, and **drop data before they take down the node**.
- Backends are stateless where possible, with state on object storage.
- Capacity and backpressure: alert on queue fill, refused data and export failures (this repo has all three).
- Game days: break the pipeline on purpose and check someone notices. The blackout drill did, and found that nothing watched the collectors.

## 6. Cost

Rough levers, in order of size:
1. **Metric cardinality**, the usual number one.
2. **Log volume**, through levels, sampling and retention.
3. **Trace volume**, through the sampling policy.
4. Retention periods and storage tiers.
5. Query cost: recording rules, dashboard refresh rates.

Show the cost per team. A cost nobody sees is a cost nobody reduces.

A back-of-envelope worth being able to do: series count times bytes per sample times samples per day. At a 30-second scrape interval each series produces 2,880 samples a day. Use your own numbers and say that they are estimates.

## 7. Trade-offs to state

| Choice | For | Against |
|---|---|---|
| Self-hosted open source | control, no per-seat or per-GB vendor price, portable | you carry the on-call and capacity planning |
| Managed (cloud or vendor) | little operations work | cost at volume, lock-in, data leaving your network |
| Tail sampling | keeps the interesting traces | memory, routing complexity, a delay before data appears |
| Head sampling | simple and cheap | blind to errors and slow requests |
| One collector tier | simple | tail sampling is unreliable beyond one replica |
| Push (OTLP) | simple networking, short-lived jobs | no free `up` signal; a broken pipeline looks like stale data |

## 8. What to say about this repo

Do not claim it runs 100 services. Say it is a small system built to exercise the same ideas, and name what you would change at scale: the load-balanced two-tier collector, object-storage backends, a sharded metrics store, real paging, retention beyond 24 hours, and per-team cost reporting. Then name what you did prove: the burn-rate alerts fired and resolved on a live fault, the tail sampler and the pre-sampling metrics path, the drills, and the pipeline self-monitoring.

## 9. Follow-up questions to prepare for

- How do you migrate teams from an existing tool without a big bang? (Dual-ship through the collector, move dashboards and alerts team by team, retire last.)
- A team sets a user ID as a metric label and the bill spikes. What happens? (Ingestion limit rejects or drops, the owning team gets an alert with the series count, the fix is in code and review rules.)
- How would you detect that an alert is useless? (Page review: pages with no action taken, flapping rates, time to acknowledge.)
- How do you keep dashboards from rotting? (Generate them from code, test queries, give each panel a reason, delete unused ones.)
- What would you instrument first on a service that has nothing? (Request rate, errors and duration at the edge, then dependencies, then business events.)
