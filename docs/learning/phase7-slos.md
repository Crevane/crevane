# Phase 7: SLOs, error budgets and alerting

Open: Grafana "Crevane / SLOs & error budgets", and the Pyrra UI (`make slo-ui` -> http://localhost:9099) for per-SLO budget graphs.

## The vocabulary (precise definitions, as interviewers expect)
- **SLI** (indicator): a measurement of user-visible quality, as a ratio of good events to valid events.
- **SLO** (objective): the target for that SLI over a window, e.g. 99.5% over 28 days.
- **SLA**: a contract with consequences. SLOs should be *stricter* than the SLA.
- **Error budget** = 1 - SLO. At 99.5%, 0.5% of requests may fail. It is the currency for risk: spend it on releases, burn it on incidents.
- **Burn rate** = how many times faster than sustainable you are spending the budget (1 = exactly exhausted at the end of the window).

## Our 9 SLOs (`deploy/slo/20-slos.yaml`)
| SLO | Target | Why this number |
|---|---|---|
| gateway availability | 99.5% | the edge; 4xx excluded (caller's mistake) |
| gateway latency | 95% < 500ms | includes every hop behind it |
| pipeline availability | 99.9% | revenue path; no excuse for failures |
| pipeline latency | 99% < 250ms | tight: it is a simple DB-backed API |
| event freshness | 99% < 5s | what users feel as "stale data" |
| event processing success | 99.5% | DLQ'd events are lost work |
| copilot availability | 99% | depends on an external LLM provider |
| copilot run health | 97% | quality SLO: 200 OK can still be a looping agent |
| lead scoring quality | 98% | schema-valid model output |

## Why multi-window, multi-burn-rate alerting
A naive "error rate > 1% for 5 minutes" alert pages on blips and misses slow burns. Instead (verified against the generated rules):
| Burn | Long window | Short window | Meaning | Action |
|---|---|---|---|---|
| 14x | 1h | 5m | 2% of the budget gone in an hour | **page** |
| 7x | 6h | 30m | 10% of the budget gone in 6h | **page** |
| 2x | 1d | 2h | 7% of the budget gone in a day | ticket |
| 1x | 4d | 6h | on course to spend it all | ticket |
**Both** windows must breach: the long one proves it is sustained, the short one makes the alert **reset quickly** after a fix.

## What we proved in this lab
Injected 60% 503s into `pipeline` under load: the 5m burn rate hit **0.6 / 0.001 = 600x**; `ErrorBudgetBurn` (critical) fired for pipeline-availability **and gateway-availability** about 4 minutes in; both reached the webhook with a runbook link; after the fault was cleared and healthy traffic resumed, both **resolved ~10 minutes later** (the 1h-window needs time to clear: that lag is inherent to burn-rate alerting).
Note: one root cause fired two SLOs (pipeline and gateway). In production you would add an inhibition or route on the SLO tier so the downstream cause is the page.

## Alertmanager design (`kube-prometheus-stack.values.yaml`)
- **Group** by `alertname, slo`: one incident = one notification. **group_wait/interval** batch bursts.
- **Route by severity**: critical pages (repeat 1h), warning tickets (repeat 12h). **Watchdog** (always-firing) goes to a null receiver; in production a dead-man's-switch service alerts you when it *stops* arriving.
- **Inhibit**: a critical burn suppresses the warning for the same SLO; `SLOMetricAbsent` suppresses burn alerts (no data is a different problem).
- Alert on **symptoms** (SLO burn), not causes (CPU high). Causes belong on dashboards, not pagers.

## Interview questions this prepares you for
- Why not alert on every error? (Noise, pager fatigue; budgets quantify what is acceptable.)
- Walk me through choosing an SLI for a batch/async system. (Freshness and success rate, not request latency: see event freshness.)
- Your SLO is 99.9% and you are at 99.2% with a release tomorrow. (Error-budget policy: freeze features, spend on reliability.)
- What if the metrics pipeline itself is down? (Absent-metric alerts, dead-man's-switch, probing from outside.)
- Why compute SLIs from the app and not only at the load balancer? (Load balancer cannot see semantic failures such as a looping agent returning 200.)
