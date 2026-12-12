# Crevane CRM - observability learning platform

Status: Phase 2 done (Go services + Postgres + Redis). See docs/learning/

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
    make gw-forward                # http://localhost:18080 ; login demo@crevane.dev / demo-password
    make test                      # unit tests (race detector)
