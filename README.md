# Crevane CRM - observability learning platform

Status: Phases 0-8 done (platform, Go services, Kafka, AI, frontend, dashboards, SLOs, reliability). Next: Phase 9 (CI/CD, GitOps, Terraform/AWS). See docs/learning/

## Telemetry flow
app --OTLP--> otel-agent (DaemonSet: k8s metadata, container logs, kubelet metrics)
    --> otel-gateway (tail sampling, batching) --> Tempo (traces) | Prometheus (metrics, OTLP) | Loki (logs)
Grafana reads all three, with trace<->log<->metric links preconfigured.

Apps send OTLP to `http://otel-agent.observability:4317` (gRPC) or `:4318` (HTTP).

## Run
    make obs-repos && make obs-up
    make grafana     # http://localhost:3000  admin/admin (local only)

Requires podman machine with >= 8 GiB (`podman machine set --memory 8192`).

## Run the CRM services (kind)
    make data-up && make secrets   # Postgres, Redis (+exporters), local secrets
    make svc-build svc-load svc-up # build images with podman, load into kind, helm install
    make gw-forward                # http://localhost:18080 ; login demo@example.com / demo-password
    make test                      # unit tests (race detector)

## Async layer (Phase 3)
    kubectl apply -f deploy/data/redpanda.yaml   # Redpanda + topic job (make data-up does this)
    make svc-build svc-load svc-up               # includes worker; services need KAFKA_BROKERS
Docs: docs/learning/phase3-async-kafka.md

## AI layer (Phase 4)
    make ai-secrets ai-data                  # pgvector Postgres + LiteLLM (mock model by default)
    make ai-build ai-load ai-up              # build the Python image, load into kind, deploy mock-llm/orchestrator/scorer
    make llm-real                            # optional: real Claude Haiku (export ANTHROPIC_API_KEY first)
Docs: docs/learning/phase4-ai-agents.md. Ask the copilot: POST /api/v1/ai/chat (also /ai/chat/stream for SSE).

## Frontend (Phase 5)
    make ingress-up                 # ingress-nginx with OTel + the /otlp browser-telemetry route
    make web-build web-load web-up  # build the Next.js image, load into kind, deploy
    make web-forward                # http://localhost:8080  (a fresh cluster from deploy/kind/kind-config.yaml maps 8080 natively)
    make web-test                   # typecheck + lint + vitest
    make vm-clock-sync              # local only: fixes podman-VM clock drift after the Mac sleeps
Docs: docs/learning/phase5-frontend-rum.md

## Dashboards, SLOs, alerting (Phases 6-7)
    make dashboards-up                  # render dashboards-as-code (Python) and load them into Grafana
    make slo-up alertsink-up            # Pyrra + 9 SLOs, and the local alert webhook receiver
    make obs-forward && make dash-check # execute every dashboard query against the real backends
    make slo-ui                         # Pyrra error-budget UI: http://localhost:9099
Docs: docs/learning/phase6-dashboards.md, phase7-slos.md, phase8-reliability.md, runbooks in docs/runbooks/.
Reliability: `make load-smoke|load-test|load-spike|load-soak|load-ai`, `make netpol-verify`, `make drill` / `make drill-reveal` (blind incident drills), `make drill-list`.

Architecture diagrams (HLD and workflows, application and observability): docs/architecture/README.md
