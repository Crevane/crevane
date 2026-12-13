# Telemetry pipeline health

**Alerts:** `CollectorGatewayDown` (critical), `CollectorExportFailing`, `CollectorQueueNearlyFull` (warning) | **Owner:** platform | **Drill:** `make drill-run S=telemetry-blackout`

## Why this matters
When this breaks, your applications are probably FINE but you cannot see them. Every other alert and SLO depends on this path, so it is the one failure that makes all other signals untrustworthy. Dashboards flatlining is not evidence that traffic stopped.

## 1. Triage
- First prove the apps are alive without telemetry: `curl` the gateway through the ingress or port-forward. Healthy responses plus flat dashboards means a pipeline problem.
- Which tier? `kubectl -n observability get ds,deploy | grep otel`. Agent (per node) or gateway (central)?

## 2. Diagnose
1. `up{job="observability/otel-collectors"}` per pod; absent means the pod is gone.
2. `sum by (exporter) (rate(otelcol_exporter_send_failed_spans_total[5m]))`: which backend is rejecting data (Tempo, Loki, Prometheus)?
3. `otelcol_exporter_queue_size / otelcol_exporter_queue_capacity`: above 0.8 means backpressure; at 1.0 data is being dropped.
4. `otelcol_processor_refused_spans_total` (memory_limiter): the collector is protecting itself from OOM by refusing data.
5. Backend health: Tempo/Loki pod restarts and memory (Kubernetes USE board). Tempo and Loki are the usual OOM victims on a small node.

## 3. Mitigate
- Collector gone: `kubectl -n observability scale deploy/otel-gateway --replicas=1` or `rollout restart`.
- Backend overloaded: fix or scale the backend first. Scaling the collector in front of a dead backend only grows the queue.
- Sustained overload: tail sampling already keeps errors and slow traces; raise sampling aggressiveness for the baseline before dropping anything blindly.

## 4. Verify
Targets are `up`, send-failed rate is 0, queues drain, and a fresh request shows a trace in Tempo within about 30s.

## 5. Prevent
- Alert on absence (`absent()`), not just on bad values.
- Keep one black-box probe that does not use the pipeline.
- Size collector `memory_limiter` below the container limit so it refuses data instead of being OOMKilled.
