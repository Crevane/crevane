# Question bank

72 questions with model answers, at the level of an SRE with 1 to 3 years of experience. Each answer is short enough to say in about a minute. "In this repo" points to something you can open and show.

Format tip: answer in three beats, **definition, trade-off, example from your own work**. The example is what separates a rehearsed answer from an experienced one.

Sections: [A. Fundamentals](#a-fundamentals) · [B. Metrics and PromQL](#b-metrics-and-promql) · [C. Tracing and OpenTelemetry](#c-tracing-and-opentelemetry) · [D. Logging](#d-logging) · [E. SLOs and alerting](#e-slos-and-alerting) · [F. Kubernetes and reliability](#f-kubernetes-and-reliability) · [G. Async systems](#g-async-systems) · [H. AI systems](#h-ai-systems) · [I. Incident response](#i-incident-response) · [J. Delivery and cloud](#j-delivery-and-cloud)

---

## A. Fundamentals

**1. What is the difference between monitoring and observability?**
Monitoring checks known failure modes with predefined dashboards and alerts. Observability is the ability to ask new questions about a system from the data it emits, without shipping new code. You need monitoring for the known problems and observability for the ones you did not predict. In this repo, an alert tells you the pipeline SLO is burning, and traces plus logs let you find which hop failed.

**2. Why do you need metrics, logs and traces? Is one not enough?**
Each answers a different question at a different cost. Metrics say something is wrong and how badly, cheaply. Traces say where in a request path it went wrong. Logs say what exactly happened. Using only logs is expensive and slow to aggregate; using only metrics leaves you guessing about causes. The links matter: here a log line carries a `trace_id` that opens the trace in Tempo.

**3. What is cardinality and why does it matter?**
It is the number of distinct label combinations, and each one is its own time series. Cost scales with series, not samples. A user ID label on a request metric would create one series per user. In this repo the gateway's request histogram is 192 series (12 buckets times 16 label sets), and labels use route templates such as `/deals/{id}`. I tested sending requests to 40 unique URLs and no new series appeared.

**4. Explain RED and USE. When do you use each?**
RED (Rate, Errors, Duration) describes request-driven services. USE (Utilisation, Saturation, Errors) describes resources like CPU, memory and connection pools. RED says a service is unhealthy; USE says which resource explains it. The repo has a board for each, and the Postgres board is USE applied to the connection pool.

**5. What are the four golden signals?**
Latency, traffic, errors and saturation. It is RED plus saturation. One detail: measure latency of successful and failed requests separately, since a fast error can make an average look healthy.

**6. Why use percentiles instead of averages for latency?**
Averages hide the tail, and users experience the tail. If 1% of requests take 10 seconds, the average barely moves. Use histograms and compute `histogram_quantile`, and remember you cannot average percentiles across instances; you aggregate the buckets first.

**7. What is the difference between push and pull metrics?**
Pull (Prometheus scraping) gives you a free health signal, since a failed scrape is itself data, and central control of what is collected. Push (OTLP) suits short-lived jobs and avoids network-direction problems. In this repo, platform components are scraped and applications push OTLP. The cost showed up directly: pushed apps have no `up` series, so a dashboard panel I had written with `up` always read zero. Liveness came from Kubernetes readiness instead.

**8. What is the difference between liveness and readiness?**
Liveness answers "should this be restarted", readiness answers "should it receive traffic". Liveness must not check dependencies, or one database blip restarts every pod at once. Readiness may. Here `/healthz` never checks dependencies and `/readyz` does, with a short drain delay on SIGTERM.

**9. What does "alert on symptoms, not causes" mean?**
Page when users are or will be affected, such as an SLO burning. High CPU might hurt nobody. Causes belong on dashboards and ticket-level alerts, where they help diagnosis without waking anyone.

**10. What is toil, and how does observability reduce it?**
Toil is manual, repetitive, automatable work that grows with the system. Observability reduces it through good runbooks linked from alerts, dashboards that answer the first questions, and alerts that fire less often because they track SLOs rather than raw thresholds.

---

## B. Metrics and PromQL

**11. Counter, gauge, histogram, summary: when do you use each?**
Counter only goes up (requests, errors); you take its `rate`. Gauge goes up and down (queue depth, memory). Histogram records observations in buckets, so you can compute quantiles across instances. Summary computes quantiles in the client and cannot be aggregated. Prefer histograms.

**12. How do you compute an error ratio in PromQL?**
Divide the error rate by the total rate:
```promql
sum(rate(http_server_request_duration_seconds_count{job="crevane/gateway",http_response_status_code=~"5.."}[5m]))
/
sum(rate(http_server_request_duration_seconds_count{job="crevane/gateway"}[5m]))
```
A ratio stays meaningful at any traffic level. If there are no errors the numerator is empty and the result is empty rather than zero, so use `or vector(0)` on dashboards.

**13. How do you get the p95 latency per route?**
```promql
histogram_quantile(0.95, sum by (le, http_route) (rate(http_server_request_duration_seconds_bucket[5m])))
```
You must keep `le` in the `by` clause. The result is interpolated inside a bucket, so accuracy depends on bucket boundaries. The repo places buckets on SLO thresholds so the SLI is exact.

**14. What does `rate` do, and why not `increase` or `irate`?**
`rate` is the per-second average over the window and handles counter resets. `increase` is `rate` times the window, useful for human-readable totals. `irate` uses the last two samples, so it is spiky and good for debugging, but bad for alerts.

**15. What should the range window be?**
At least four times the scrape interval, so you always have enough samples, and longer than the shortest event you care about. Short windows are noisy, long windows react slowly. That trade-off is why burn-rate alerts use pairs of windows.

**16. A graph shows gaps and the counter appears to reset. Why?**
A process restart resets counters to zero; `rate` handles that. Gaps usually mean failed scrapes or, for pushed metrics, a broken pipeline. Both are cases where "no data" is the symptom.

**17. How would you find the largest contributors to Prometheus memory?**
Use the TSDB status page or `topk(10, count by (__name__) ({__name__=~".+"}))`. In this cluster the API server and etcd contribute about 28,000 of 64,500 series, far more than the application's roughly 3,300. Fixes are dropping unused metrics, `metric_relabel_configs`, and lowering bucket counts.

**18. What is a recording rule and why use one?**
It precomputes an expensive expression on a schedule and stores the result as a series. Dashboards and alerts then read a cheap series. The SLO tool generates recording rules for each window, which is what makes a 28-day burn rate affordable to evaluate.

**19. How do you detect that a metric has disappeared?**
Use `absent(metric)`. It returns 1 when nothing matches. `up == 0` cannot work for a vanished target. The repo's `SLOMetricAbsent` and `CollectorGatewayDown` alerts both use it.

**20. How do you predict a disk filling up?**
`predict_linear(node_filesystem_avail_bytes[1h], 4*3600) < 0` fires when the linear trend crosses zero within four hours. It gives you time to act before the failure, which a static threshold does not.

---

## C. Tracing and OpenTelemetry

**21. What is a trace, a span and context propagation?**
A trace is the tree of spans for one request. A span is one timed operation with attributes. Propagation carries the trace and parent span IDs across process boundaries, normally in the W3C `traceparent` header, so each service continues the same trace.

**22. How does a trace survive a Kafka hop?**
The producer hook writes `traceparent` into the record headers and the consumer extracts it. With the transactional outbox there is a second gap, between the HTTP transaction and the relay, so the trace context is stored in the outbox row. Search Tempo for `{ name =~ ".*publish.*" }` to see HTTP, SQL, publish and the consumer in one trace.

**23. Head versus tail sampling?**
Head sampling decides when the trace starts: cheap, but blind to the outcome. Tail sampling decides after the trace completes, so it can keep every error and slow trace, at the cost of buffering and the need to route all spans of a trace to one collector. This repo uses tail sampling at the gateway collector: keep errors, anything over 1 second, runs with 1,000 or more output tokens, and 25% of the rest.

**24. What goes wrong with tail sampling at scale?**
Spans of one trace landing on different collector replicas, so the decision is made on partial data. The fix is trace-ID-based routing in front (the `loadbalancing` exporter). Also, late spans after the decision window are not considered, and memory use grows with traces in flight.

**25. Why compute metrics before sampling?**
Metrics derived from sampled traces are biased: a tail sampler keeps mostly errors and slow requests, so error rate looks far worse than reality. Browser RED and Web Vitals metrics here come from a collector connector placed before the sampler, and application RED comes from the applications themselves.

**26. Why a collector at all instead of exporting directly to the backend?**
Offloading: the app only needs a local endpoint. Central policy: sampling, filtering, redaction and retries live in one place. Backend independence: swap Tempo for X-Ray by changing an exporter. Safety: the collector buffers and limits.

**27. Why two collector tiers?**
The agent (per node) sits next to the pods, so it can enrich with Kubernetes metadata and read container logs cheaply. The gateway (central) owns tail sampling and fan-out. The split also limits blast radius: an agent restart affects one node.

**28. What do `memory_limiter` and `batch` do, and why that order?**
The memory limiter refuses data when the collector approaches its limit, protecting it from an out-of-memory kill. The batch processor groups data into fewer exports. The limiter goes first so overload is rejected before work is buffered; batch goes last so exporters see grouped data.

**29. How would you add tracing to a service without code changes?**
Auto-instrumentation: language agents or the OpenTelemetry Operator injecting them. It gives HTTP, database and client spans quickly. You still add manual spans and attributes for business logic, because auto-instrumentation cannot know what matters to your domain.

**30. What are semantic conventions?**
Agreed attribute names, such as `http.request.method` and `db.system`. They make telemetry portable and let backends build features on top, like service graphs. For AI there are `gen_ai.*` attributes; the repo records model, token counts and operation on LLM spans.

**31. Trace shows a gap with no child spans. What does it mean?**
Time spent in the parent's own code, in an uninstrumented dependency, or waiting for a lock or pool connection. A `pool.acquire` span in this repo exists to make connection waits visible, because pool exhaustion otherwise looks like a slow query.

**32. A trace has a span that lasts 47 minutes. What happened?**
Clock skew. The browser and the server disagreed about time, because the VM clock drifted while the laptop slept. Traces compare timestamps from different machines, so unsynchronised clocks produce impossible durations. Keep NTP healthy and alert on `node_timex_offset_seconds`.

---

## D. Logging

**33. What makes a good log line?**
Structured (JSON), one event per line, a stable message, fields rather than interpolated text, and correlation IDs. Here every request log has `trace_id` and `span_id`, plus route, status and duration.

**34. Should you log everything at debug in production?**
No. Volume costs storage and money, slows queries and hides signal. Log at info for state changes and errors, sample or disable noisy lines, and raise verbosity temporarily and narrowly.

**35. How does Loki differ from Elasticsearch?**
Loki indexes only labels and stores log content compressed, so it is cheaper and simpler, but searching content is a scan. That makes label choice important: few, low-cardinality labels. Here the labels are Kubernetes metadata and service name; fields like `trace_id` are parsed at query time with `| json`.

**36. How do you find all logs for one request?**
Take the `trace_id` from the trace or response and query `{k8s_namespace_name="crevane"} | json | trace_id="<id>"`. That returns the gateway and downstream services' lines for the same request.

**37. What is the risk of logging request bodies?**
Leaking personal data and secrets, and breaching compliance. Redact at the source and again in the collector, and treat log access as sensitive. The BFF in this repo also strips cookies and authorization headers before forwarding.

---

## E. SLOs and alerting

**38. Define SLI, SLO, SLA and error budget.**
SLI is a measured ratio of good events to valid events. SLO is the target for it over a window. SLA is a contract with consequences and is looser than the SLO. The error budget is one minus the SLO: the unreliability you are allowed to spend.

**39. How did you choose the SLIs for this system?**
By what users feel. Edge availability counts 5xx, not 4xx, since 4xx is the caller's mistake. Latency is measured at the gateway so it includes every hop. For the asynchronous path, freshness (event age) and processing success matter more than request latency. For the AI feature there is a quality SLO, because a 200 response can still be a looping agent.

**40. Explain multi-window multi-burn-rate alerting.**
Alert on how fast the budget is being spent. A 14x burn over 1 hour consumes about 2% of a 28-day budget and would exhaust it in two days; that pages. A 1x burn over four days is on course to spend it all; that opens a ticket. Both a long and a short window must exceed the threshold: the long one proves the problem is sustained, the short one makes the alert clear soon after a fix.

**41. Why not alert when error rate exceeds 1% for 5 minutes?**
It pages on short blips, misses slow burns that spend the budget anyway, and the threshold has no relation to the SLO. Burn-rate alerts are tied directly to the budget.

**42. Your SLO is 99.9% and you are at 99.2% with a release tomorrow. What do you do?**
Apply the error budget policy: you have overspent, so prioritise reliability work and delay risky releases, or ship with extra safeguards such as a canary. The budget turns an argument into a rule agreed in advance.

**43. How do you avoid alert fatigue?**
Page only on symptoms, group related alerts into one notification, inhibit redundant ones, route by severity, link a runbook, and review pages regularly to delete or fix the noisy ones. Every page should need a human and a decision.

**44. One root cause fired two SLO alerts. Is that a problem?**
It is noise. When the pipeline service failed here, both its own SLO and the gateway's burned. The fix is to route or inhibit by tier so the downstream cause is the page, and the upstream symptom is context.

**45. What if the monitoring system itself fails?**
Watch the watchers: scrape the collectors' own metrics, alert on absence, have a dead-man's-switch (the always-firing Watchdog) that alerts when it stops arriving, and keep a black-box probe independent of the pipeline. The blackout drill in this repo exposed that nothing watched the collectors, and the fix added three alerts.

**46. Why compute SLIs in the application and not only at the load balancer?**
The load balancer sees status codes, not semantics. It cannot see an agent that loops, a stale async pipeline or invalid model output. Use the load balancer as a second vantage point, not the only one.

---

## F. Kubernetes and reliability

**47. A pod is in CrashLoopBackOff. How do you debug it?**
`kubectl describe pod` for the last state and exit reason, `kubectl logs --previous` for the crashed container, then events. Exit code 137 with reason `OOMKilled` means a memory limit. Check the memory-to-limit ratio on a dashboard before and after.

**48. What does OOMKilled look like and how do you prevent it?**
The kernel kills the container at its memory limit; the pod shows `lastState.reason=OOMKilled` and restarts climb. Size limits from observed p99 memory plus headroom, and alert at about 85% of limit. In the repo's drill, pods passed readiness at idle, so the rollout replaced the healthy pods before the first real request killed the new ones. That is a full outage of that dependency, not a degradation.

**49. How do requests, limits and the scheduler interact?**
The scheduler uses requests to place pods; limits are enforced at runtime. A CPU limit throttles; a memory limit kills. Requests set too low cause noisy-neighbour problems, and too high waste capacity. Setting memory request equal to limit gives predictable behaviour.

**50. How does the HPA work and where does it fail?**
It scales on a metric (here CPU at 60% of request) with a lag, so it cannot catch a sudden spike. For queue-driven work, scale on lag or queue depth (KEDA) instead. Honest note from this repo: the HPA is configured and visible but never scaled out on my laptop, because the services were faster than the load I could generate, so its tuning is unproven.

**51. What is a PodDisruptionBudget for?**
It limits voluntary disruption, such as node drains, so a minimum number of replicas stays up. It does not protect against crashes or node failure.

**52. How do you roll out without downtime?**
Rolling update with `maxUnavailable: 0`, readiness gating, a preStop delay so the load balancer stops sending traffic before shutdown, graceful shutdown that finishes in-flight work, and at least two replicas. In the bad-deploy drill the new pod could not start, the old ones kept serving, and SLOs stayed green, which is why rollout health needs its own alert (not yet written in this repo).

**53. A network policy removal causes timeouts, not errors. Why?**
A dropped packet looks like a slow service; a rejected one looks like "connection refused". Compare the two sides: the caller shows timeouts, the callee shows zero traffic and looks healthy. That asymmetry points to the network.

**54. How do you test that network policies work?**
Probe both directions: connections that must succeed and connections that must fail. A security test that has never failed proves nothing, so run it before applying the policies too. The repo runs 13 probes (5 allowed, 8 blocked) with `make netpol-verify`.

---

## G. Async systems

**55. What is the dual-write problem and how does the outbox solve it?**
Writing to a database and a message broker are two operations that can partially fail. The outbox writes the event into a table in the same transaction as the state change; a relay publishes it afterwards. Delivery is at-least-once, so consumers must be idempotent.

**56. How do you make a consumer idempotent?**
Record processed event IDs in the same transaction as the effects, with a unique constraint. A redelivery hits the constraint and is skipped. The worker counts skipped duplicates, so you can see the safeguard working.

**57. Gateway SLOs are green but users say the activity feed is stale. What do you check?**
The asynchronous path, since request-based monitoring cannot see it. Look at consumer lag, event age, processing results and the DLQ. In the kafka-lag drill, lag grows steadily, consumption drops to zero and there are no errors anywhere. Silence is the symptom.

**58. What is the difference between lag and event age?**
Lag counts records behind the log end. Event age is how old an event is when processed, which is what a user feels. A stuck consumer on an empty topic has zero lag but nothing is moving. Measure lag from committed offsets, not the consumer's own view.

**59. How do you handle poison messages?**
Classify failures: transient errors retry with bounded, jittered backoff; permanent ones go straight to a dead-letter topic with the original bytes and reason headers, so one bad record cannot block a partition. Replays are safe because handlers are idempotent.

---

## H. AI systems

**60. How do you observe an LLM-based feature differently from a normal API?**
Add signals that the HTTP layer cannot see: tokens and cost per run, steps per run, guardrail triggers, tool-call outcomes, retrieval quality, and provider latency and errors. Quality needs its own SLO because a 200 response can be a looping agent or invalid output. Traces show the shape: a deep repeating tool and model pattern means a loop.

**61. How do you stop an agent running away?**
Hard limits in code (maximum steps, a token budget, input size), a per-tenant budget at the gateway, and alerts on tokens-per-run distribution shifting right. In the drill the step guardrail fires at 6 steps and the tail sampler keeps those traces because of the token count.

**62. How do you treat model output and tool results?**
As untrusted. The scorer validates output against a schema and dead-letters anything invalid. Tool output is wrapped as data, not instructions, and tools run with the caller's own token, so a prompt-injected agent cannot exceed the user's access. Network policy adds a second layer: the scorer cannot reach services it does not need.

**63. Why put a gateway such as LiteLLM in front of providers?**
One place for retries, fallbacks, budgets, spend tracking and observability, and a model alias (`fast`, `smart`) so switching providers is configuration. It also makes a provider outage a single place to look at and to fail over.

---

## I. Incident response

**64. Walk me through how you handle an incident.**
Impact first: who is affected and how badly. Then scope, such as one route, one tenant or everything. Look at signals, from metric to trace to log. Mitigate before root-causing: roll back, shed load, fail over or disable a feature. Verify recovery, then write a blameless post-mortem. Communicate throughout, in the same place.

**65. When do you roll back versus fix forward?**
Roll back when a recent change is the likely cause and rollback is safe and quick. Fix forward when rollback is risky, for example after a schema migration, or when the fix is trivial and well understood. Mitigation speed beats cleverness.

**66. What belongs in a post-mortem?**
Timeline, impact in user and budget terms, root cause and contributing factors, what went well, what did not, and action items with owners and dates. Blameless means asking how the system allowed the error, not who made it.

**67. What is a runbook and what makes it useful?**
A tested, linked-from-the-alert guide for the first minutes: blast radius, what to check in order, how to mitigate, and how to confirm recovery. The repo's runbooks follow that template, one per SLO.

**68. Dashboards are flat. Is the service down?**
Not necessarily. Compare against a direct check (curl the service). If it answers, the observation pipeline is broken, not the app. Check the collector's own metrics, export failures and queue size. While verifying queries for this kit, the gateway collector logged repeated export failures to Tempo (and once dropped data) and some trace searches came back empty, while every pod was Ready. I did not prove the cause, but it is the same shape of problem: the apps are fine and the observation is not.

---

## J. Delivery and cloud

**69. What is GitOps and why use it?**
The desired state lives in Git and a controller (Argo CD) reconciles the cluster to it. You get review, history and rollback for free, and drift gets corrected. Verified here: a manual change to a Deployment was reverted in about 8 seconds, and removing a manifest from Git removed it from the cluster.

**70. How do you secure the delivery pipeline?**
Scan code and images in CI and fail on fixable high findings, pin images by digest so a tag cannot move, generate an SBOM, attest provenance, use short-lived credentials (OIDC) instead of stored keys, and require review and status checks on the main branch. The scanner found a real problem here: a bundled package in the web image had 22 high findings, fixed by removing npm from the runtime image.

**71. What changes when you move this to AWS?**
Almost nothing in the application: configuration becomes environment values. Identity becomes keyless (IRSA for pods, OIDC for CI). Kafka becomes MSK with TLS and IAM auth, which the clients now support. Be honest about what is not proven: the Terraform was validated and scanned but never applied, and IAM auth has not been tested against a real MSK cluster.

**72. Self-hosted observability or managed (CloudWatch, managed Prometheus and Grafana)?**
Managed removes operations work and scales for you, but costs more at volume and can lock you in. Self-hosted gives control and portability, and you carry the on-call burden. Because telemetry is OpenTelemetry, only the collector's exporters change, so the choice can be revisited.
