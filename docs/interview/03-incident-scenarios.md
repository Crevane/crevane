# "Explain this incident" scenarios

Ten scenarios, one per drill in `drills/scenarios/`. In an interview they arrive as a vague report; your job is to ask the right questions in a sensible order. Each one gives the report, the order I would investigate, what the telemetry shows, the mitigation, and the follow-up an interviewer tends to ask.

**Practise two ways.** Read the report and answer out loud before reading further. Then run the real thing: `make drill` injects a random fault without telling you which, and `make drill-reveal` shows the answer and reverts it.

**Method to repeat every time:** impact → scope → signal → mitigate → root cause → verify. Mitigate before you understand fully, then pivot metric → trace → log.

| # | Scenario | The tell | Blast radius |
|---|---|---|---|
| 1 | [Slow LLM provider](#1-slow-llm-provider) | one long child span | copilot only |
| 2 | [LLM provider outage](#2-llm-provider-outage) | copilot errors, gateway green | copilot only |
| 3 | [Runaway agent](#3-runaway-agent) | tokens and steps per run shift right | cost |
| 4 | [Async consumer failing](#4-async-consumer-failing) | sync SLOs green, DLQ rising | derived data |
| 5 | [Consumer stopped](#5-consumer-stopped) | silence: lag grows, no errors | derived data |
| 6 | [Database lock](#6-database-lock) | everything on one table hangs | pipeline |
| 7 | [Bad rollout](#7-bad-rollout) | stuck deploy, users unaffected | none yet |
| 8 | [OOMKilled](#8-oomkilled) | restarts after a deploy | one dependency |
| 9 | [Network policy removed](#9-network-policy-removed) | timeouts, callee looks idle | one edge |
| 10 | [Telemetry blackout](#10-telemetry-blackout) | dashboards flat, users fine | observability |

---

## 1. Slow LLM provider

**Report:** "The copilot feels slow and people are abandoning the chat. The rest of the CRM is fine."

**Investigate**
1. Scope: is it only the copilot? Compare the RED board for the gateway and pipeline (flat) with the Copilot board (LLM latency p95 jumped).
2. Open a slow copilot trace: `{ name = "agent.run" && duration > 1s }`.
3. Read the waterfall. Nearly all the time is in one child span, the model call through LiteLLM.

**What it shows:** a dependency, not our code. A normal CRM trace is fast next to it.
**Mitigate:** fail over to a second model alias in LiteLLM, lower `max_tokens`, add timeouts and fallbacks, stream the answer so users see progress.
**Follow-up they ask:** *"What SLO would have told you?"* Copilot availability and run health may burn, but a latency-only problem on a third party often shows up first as a trace shape and a dashboard, not a page. Know that this is a gap you can name.

## 2. LLM provider outage

**Report:** "The copilot returns errors. Everything else works."

**Investigate**
1. Scope and blast radius first: gateway availability is green, copilot availability burns.
2. Copilot board error panel, then logs for the proxy: `{service_name="litellm"} |= "503"`.
3. Check whether the agent degrades gracefully (the `outcome` label on agent runs).

**What it shows:** provider returning 503; the failure is contained to one feature because the agent fails cleanly after retries.
**Mitigate:** LiteLLM fallback to a secondary model, circuit break, show a clear degraded-mode message, check the vendor's status page.
**Follow-up:** *"Why did the gateway SLO stay green?"* Because the copilot path is isolated and returns a clean error; good blast-radius design is the answer, not luck.

## 3. Runaway agent

**Report:** "LLM spend is climbing and latency is up, but traffic did not change."

**Investigate**
1. Copilot board: tokens per run and steps per run are shifting right.
2. Open a kept trace: `{ span.gen_ai.usage.output_tokens > 500 }` or `{ name = "agent.run" && span.agent.steps > 1 }`. The same tool is called over and over.
3. Check guardrail triggers (`crevane_agent_guardrail_triggers_total` by kind).

**What it shows:** the model never produces a final answer, probably after a prompt or tool regression. Only the step cap and token budget stop unbounded cost.
**Mitigate:** the hard budgets already exist; add a per-tenant budget in LiteLLM, switch to a cheaper model as a kill-switch, roll back the prompt.
**Follow-up:** *"Why were those traces still available?"* The tail sampler keeps runs with 1,000 or more output tokens, so expensive runs are never sampled away.

## 4. Async consumer failing

**Report:** "Creating leads works, but the follow-up notifications are missing."

**Investigate**
1. Gateway and pipeline availability are **green**. That is the clue: the failure is asynchronous.
2. Kafka board: retries and dead-letters rise, event processing success burns, event age grows.
3. Follow a trace across the Kafka hop to the worker span with the error. Worker logs share the original request's `trace_id`.

**What it shows:** a downstream step of the consumer failing, contained by retries, backoff and the DLQ; no data is lost.
**Mitigate:** fix or roll back the step, then replay the DLQ. Consumers are idempotent, so replay is safe.
**Follow-up:** *"How do you know nothing was lost?"* The outbox guarantees the event was published, the DLQ keeps the original bytes with reason headers, and the ledger table makes replay safe.

## 5. Consumer stopped

**Report:** "The activity feed has stopped updating."

**Investigate**
1. Request-based monitoring is healthy, so go to the async path: lag per topic and consumption rate.
2. Lag grows in a straight line and consumption is zero. Errors: none anywhere.
3. `kubectl get deploy worker`: no replicas.

**What it shows:** silence is the symptom. Nothing errors because nothing runs.
**Mitigate:** restore replicas and find out why they went (a deploy, an eviction, a quota). Lag drains by itself afterwards.
**Follow-up:** *"What alert would catch this?"* Event freshness (the age SLO) and lag growth. Error-rate alerts cannot see it.

## 6. Database lock

**Report:** "Deals and pipeline pages hang, then time out."

**Investigate**
1. Pipeline latency p99 sits at the timeout; the gateway reports upstream errors after its 10 s header timeout. Other services are fine.
2. Data board: pool in use equals pool max, and time waiting for a connection grows.
3. Traces: spans stuck in the database call, with a long `pool.acquire` span (emitted by the `otelpgx` instrumentation).
4. In Postgres: `pg_stat_activity` and `pg_locks` to find the blocker.

**What it shows:** one long-held exclusive lock on a hot table; the pool saturates because every connection is waiting behind it.
**Mitigate:** terminate the blocking backend (`pg_terminate_backend`).
**Prevent:** `lock_timeout`, `statement_timeout`, `idle_in_transaction_session_timeout`, and migrations run with a lock timeout.
**Follow-up:** *"Why not just add more pool connections?"* It makes it worse: more connections just queue behind the same lock.

## 7. Bad rollout

**Report:** none from users. A deploy has been "in progress" for a while.

**Investigate**
1. `kubectl get pods,rs`: the new pod is in `ErrImageNeverPull` or `ImagePullBackOff`.
2. `kubectl describe pod` for the events: wrong image tag.
3. Check the SLOs: green.

**What it shows:** `maxUnavailable: 0` plus readiness gating kept the old pods serving, so users were protected.
**Lesson:** that safety is also why nothing alerts. Rollout health needs its own alert, for example `kube_deployment_status_replicas_unavailable > 0` for several minutes. **That alert does not exist in this repo yet**; the drill shows the gap, and it is a fair answer to "what would you add".
**Mitigate:** `kubectl rollout undo`, fix the tag, verify the image exists in CI before deploy, and use progressive delivery.

## 8. OOMKilled

**Report:** "Right after a deploy, anything that needs accounts fails or times out."

**Investigate**
1. `kubectl get pods`: restarts climbing, CrashLoopBackOff.
2. `kubectl describe pod`: last state `OOMKilled`.
3. USE board: memory sits at the limit just before each kill.

**What it shows (and the surprise):** the new pods passed readiness at idle, so the rollout *replaced the healthy pods* before the first real request killed the new ones. That is a full outage of that dependency, not a degradation.
**Mitigate:** roll back or raise the limit.
**Prevent:** size limits from observed p99 memory plus headroom, alert at about 85% of the limit, make readiness exercise a real code path, and canary so a bad limit hits one pod rather than all.

## 9. Network policy removed

**Report:** "Account endpoints hang, then time out. Everything else works."

**Investigate**
1. Compare the two sides of the edge. Callers (gateway, pipeline) show timeouts and retries. The callee, accounts, shows **no traffic** and looks healthy.
2. That asymmetry means the network, not the service.
3. Check recent changes to policies.

**What it shows:** a missing allow rule under default-deny. A dropped packet looks like a timeout; a reject would look like "connection refused".
**Mitigate:** re-apply the policy. Manage policies through GitOps so a deletion is reverted automatically.
**Follow-up:** *"How do you test policies?"* Probes that must succeed and probes that must fail, run before and after (`make netpol-verify`).

## 10. Telemetry blackout

**Report:** "Dashboards say 'No data' and traces stopped appearing."

**Investigate**
1. Do not assume the service is down. Curl it directly: it answers.
2. Pods are Ready. The apps push OTLP, so there is no `up` series to look at, which is why Kubernetes readiness is the liveness check here.
3. Collector self-metrics: export failures and queue size. `CollectorGatewayDown` (an `absent()` alert) fires after about two minutes.

**What it shows:** the apps are fine and the **observation** of them is broken.
**Mitigate:** restore the collector. Agents buffer briefly in a bounded queue, then drop.
**Prevent:** alert on absence, scrape the pipeline's own metrics, keep a black-box probe that does not depend on it. This drill exposed that nothing was watching the collectors; the alerts were added afterwards.

---

## How to use these in an interview

- Start every answer with **impact and scope**. It shows you triage before you theorise.
- Say what you would **rule out** and why ("gateway is green, so the sync path is fine").
- Name the **mitigation before the root cause**.
- End with **prevention** and the **alert that should have caught it**. Interviewers listen for that.
- If you ran the drill, say so. "I injected this and found it from the dashboard" is stronger than any recited answer.
