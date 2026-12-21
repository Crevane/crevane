<div align="center">

<img src="docs/media/logo.svg" width="72" alt="Crevane logo">

# Crevane

**An open-source CRM built to be debugged: classic Go microservices and agentic AI, observable end to end with OpenTelemetry.**

[![CI](https://github.com/Crevane/crevane/actions/workflows/ci.yml/badge.svg)](https://github.com/Crevane/crevane/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![OpenTelemetry](https://img.shields.io/badge/OpenTelemetry-traces%20%C2%B7%20metrics%20%C2%B7%20logs-425CC7?logo=opentelemetry&logoColor=white)](docs/architecture/hld-observability.png)
[![PRs welcome](https://img.shields.io/badge/PRs-welcome-brightgreen.svg)](CONTRIBUTING.md)

[Architecture](docs/architecture/README.md) · [Quick start](#quick-start) · [Learn observability](#what-you-can-learn-here) · [Incident drills](#break-it-on-purpose) · [Contributing](CONTRIBUTING.md)

</div>

<p align="center"><img src="docs/media/dashboard.png" alt="Crevane dashboard" width="900"></p>

## Why this exists

Most observability tutorials trace a toy app with one service. Real incidents cross a browser, an ingress, several services, a message bus, a database and, now, an LLM that decides what to do next.

Crevane is a working CRM (accounts, leads, deals, quotes, an AI copilot) whose real purpose is to give you **something realistic to instrument, load, break and diagnose**. Every request produces a trace, RED metrics and trace-correlated logs. There are SLOs with burn-rate alerts, runbooks, and ten fault scenarios you can inject and investigate blind.

It runs on a laptop (kind + Podman) and is structured to move to a cloud cluster later.

## What is inside

| Layer | What it is |
|---|---|
| **Web** | Next.js app with a server-side BFF (JWT in an httpOnly cookie) and browser RUM with Web Vitals |
| **Services** | Go: `gateway`, `accounts`, `pipeline`, `catalog`, `worker`, `alertsink`, on a shared platform library |
| **Events** | Redpanda (Kafka API), transactional outbox, idempotent consumers, retries and a dead-letter queue |
| **AI** | A LangGraph copilot with guardrails and pgvector RAG, an event-driven lead scorer, LiteLLM as the model gateway, and a free mock model by default |
| **Observability** | Two-tier OpenTelemetry Collector with tail sampling, Tempo, Loki, Prometheus, Grafana, Pyrra, Alertmanager |
| **Reliability** | HPA and PDBs, zero-trust NetworkPolicies, k6 load tests, 10 incident drills |

<p align="center">
  <img src="docs/architecture/hld-application.png" alt="Application architecture" width="900"><br>
  <sub>Application architecture. More diagrams, including workflows and the observability platform, are in <a href="docs/architecture/README.md">docs/architecture</a>.</sub>
</p>

## See it work

<table>
<tr>
<td width="50%"><img src="docs/media/pipeline.png" alt="Deal pipeline"><br><sub>Deal pipeline</sub></td>
<td width="50%"><img src="docs/media/copilot.png" alt="AI copilot"><br><sub>AI copilot (answers here come from the built-in mock model)</sub></td>
</tr>
</table>

Create a lead and watch it travel: HTTP request, Postgres transaction and outbox row, Kafka event, the worker's activity feed, the AI scorer's call through LiteLLM, and the score written back. It is one trace.

## Quick start

You need Podman (8 GiB for the VM), kind, kubectl, Helm, Go, Node 22+ and Python 3.12 with uv.

```sh
# 1. Observability platform
make obs-repos && make obs-up

# 2. Data tier, services and the AI layer (mock model, no API key needed)
make data-up && make secrets
make svc-build svc-load svc-up
make ai-secrets ai-data && make ai-build ai-load ai-up

# 3. Web app
make ingress-up && make web-build web-load web-up
make web-forward            # http://localhost:8080  ·  demo@example.com / demo-password

# 4. Look around
make seed-demo              # needs: make gw-forward
make grafana                # http://localhost:3000  ·  admin / admin
```

Full command list: [docs/dev-commands.md](docs/dev-commands.md). Docs for each layer are in [docs/learning](docs/learning).

> The real Claude model is opt-in (`make llm-real` with your own `ANTHROPIC_API_KEY`). Nothing calls an external model by default.

## What you can learn here

Each guide is hands-on and tied to the code in this repository.

| Guide | You will practice |
|---|---|
| [Go services](docs/learning/phase2-go-services.md) | RED metrics by route pattern, W3C trace propagation, retries and circuit breakers |
| [Async and Kafka](docs/learning/phase3-async-kafka.md) | Outbox, idempotency, DLQ, consumer lag, traces across a broker |
| [AI agents](docs/learning/phase4-ai-agents.md) | Observing LLM calls, tokens and cost, guardrails, RAG quality |
| [Frontend and RUM](docs/learning/phase5-frontend-rum.md) | Browser to backend traces, Web Vitals |
| [Dashboards](docs/learning/phase6-dashboards.md) | Dashboards as code, USE and RED, metric to trace to log pivots |
| [SLOs](docs/learning/phase7-slos.md) | Error budgets, multi-window burn-rate alerting, routing and inhibition |
| [Reliability](docs/learning/phase8-reliability.md) | Load testing, autoscaling, network policy, incident response |
| [Delivery](docs/learning/phase9-delivery.md) | CI gates, image supply chain, GitOps with Argo CD, Terraform for AWS |
| [Kafka auth](docs/learning/kafka-auth.md) | TLS and AWS IAM authentication for Kafka clients |
| [SRE interview kit](docs/interview) | 72 questions, 10 incident scenarios, cheat sheets, a system-design answer, a mock-interview runner |

## Break it on purpose

```sh
make drill            # injects a random hidden fault under steady load. You investigate.
make drill-reveal     # shows the answer, the signals you should have seen, then reverts it
make drill-list       # slow LLM, runaway agent, Kafka lag, DB lock, OOMKill, bad rollout, ...
```

Ten scenarios, each with symptoms, injected fault, expected telemetry, root cause and mitigation. Runbooks for every SLO are in [docs/runbooks](docs/runbooks).

## Project layout

```
services/    Go services (gateway, accounts, pipeline, catalog, worker, alertsink)
internal/    shared Go platform: telemetry, httpx, outbox, kafka, auth, chaos
ai/          Python: copilot, scorer, mock model
web/         Next.js app and BFF
deploy/      Helm chart, data tier, observability stack, SLOs, dashboards-as-code, policies
drills/      incident scenarios and the blind runner
loadtest/    k6 scenarios
docs/        architecture diagrams, learning guides, runbooks
```

## Status and honesty

This is a learning and reference project, not a hosted product. Local settings are relaxed on purpose (see [SECURITY.md](SECURITY.md)). Autoscaling is configured but was never pushed to scale out on a laptop, and the AWS Terraform is validated and scanned but has never been applied (see [aws-swap](docs/aws-swap.md) for the known gaps). Retention is 24 hours because it is a lab.

## Contributing

Issues and pull requests are welcome, especially new failure scenarios, dashboards and runbooks. Start with [CONTRIBUTING.md](CONTRIBUTING.md). Please follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## License

[Apache-2.0](LICENSE). Product logos in the diagrams belong to their owners (see [icons](docs/architecture/icons/README.md)).
