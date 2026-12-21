# SRE interview kit

Built from this repository, for an SRE role at roughly 1 to 3 years of experience. Everything here points at something you can open, run or break in the cluster, because "I did this" beats "I read this".

| File | Use it for |
|---|---|
| [01-concepts.md](01-concepts.md) | Signals, RED/USE, SLOs and burn rates, sampling, cardinality, OpenTelemetry, alerting |
| [02-questions.md](02-questions.md) | 72 questions with model answers, grouped A to J |
| [03-incident-scenarios.md](03-incident-scenarios.md) | "Explain this incident": the 10 drills as interview scenarios |
| [04-cheat-sheets.md](04-cheat-sheets.md) | PromQL, LogQL, TraceQL, kubectl triage, SLO numbers |
| [05-system-design.md](05-system-design.md) | "Design observability for 100 services" |

## A study plan

1. Read the concepts once, then close them.
2. `make interview` and answer out loud. Re-read only what you stumbled on.
3. Run `make drill` (a random fault, you do not know which) and investigate in Grafana before `make drill-reveal`.
4. Practise the system-design answer against a timer: 5 minutes clarifying, 20 designing, 5 on trade-offs.
5. Before the interview, re-run `make interview-check` against a live cluster so the queries you quote still work.

## Commands

```bash
make interview                 # 10 random questions
make interview ARGS="-n 5 -s E"   # 5 questions about SLOs and alerting
make interview-check           # run every query in the cheat sheet against the live cluster
```

## Say the gaps out loud

A candidate who knows where the system is weak is more credible than one who claims it is perfect. The honest list lives in [01-concepts.md](01-concepts.md#9-gaps-said-out-loud) and the [README status section](../../README.md). Two worth knowing by heart: alert delivery only writes to a log, and no alert exists yet for a stuck rollout.
