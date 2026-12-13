# Changelog

All notable changes are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [0.1.0] - 2026-12-13

First public release. It is a learning and reference project: it runs on a local kind cluster, and the AWS deployment is not done yet.

### Added
- **Services (Go):** gateway, accounts, pipeline, catalog, worker and alertsink on a shared platform library (telemetry, HTTP server, outbox, Kafka consumer, auth, chaos hooks).
- **Events:** Redpanda with a transactional outbox, idempotent consumers, bounded retries and a dead-letter topic.
- **AI layer (Python):** a LangGraph copilot with guardrails and pgvector RAG, an event-driven lead scorer, LiteLLM as the model gateway, and a free mock model as the default.
- **Web:** Next.js app with a server-side BFF, cookie auth, and browser RUM with Web Vitals.
- **Observability:** two-tier OpenTelemetry Collector with tail sampling, Tempo, Loki, Prometheus, Grafana (7 dashboards as code), Pyrra with 9 SLOs, Alertmanager routing, and a collector self-monitoring alert set.
- **Reliability:** HPA and PodDisruptionBudgets, 19 zero-trust NetworkPolicies with an allow/deny proof script, k6 load scenarios, and 10 incident drills with a blind runner.
- **Docs:** architecture diagrams generated from code (two HLDs, two workflow diagrams), seven learning guides and eleven runbooks.
- **Project:** Apache-2.0 license, contributing guide, code of conduct, security policy, issue forms, CI and Dependabot.

### Known limitations
- Autoscaling is configured, but load on a laptop never made the HPA scale out.
- Local-only settings (demo credentials, chaos endpoints, insecure kubelet TLS) are listed in [SECURITY.md](SECURITY.md).
- AWS deployment (Terraform, GitOps) is planned, not done.

[0.1.0]: https://github.com/Crevane/crevane/releases/tag/v0.1.0
