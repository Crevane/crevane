"""Workflow diagram 2: how telemetry is produced, moved, stored, turned into alerts and then used to debug. Four panels."""
import pathlib

from diagram import C, MUTED, Diagram
from sequence import Panel

SL = "#64748b"
TR, MT, LG, AL, ASYNC = C["trace"], C["metric"], C["log"], C["alert"], C["async"]
BR = ("br", "Browser", "lucide-globe", "#475569")
GW = ("gw", "gateway", "go", "#00add8")
SV = ("sv", "service", "go", "#00add8")
AG = ("ag", "OTel agent", "opentelemetry-mono", "#4f62ad")
GY = ("gy", "OTel gateway", "opentelemetry-mono", "#4f62ad")
TM = ("tm", "Tempo", "tempo", "#f9a825")
LK = ("lk", "Loki", "loki", "#f5a800")
PR = ("pr", "Prometheus", "prometheus", "#e6522c")
PY = ("py", "Pyrra", "lucide-timer", "#2563eb")
AM = ("am", "Alertmanager", "alertmanager", "#e6522c")
SN = ("sn", "alertsink", "go", "#00add8")
ENG = ("eng", "On-call", "lucide-user", "#475569")
GR = ("gr", "Grafana", "grafana", "#f46800")
RB = ("rb", "Runbook", "lucide-book-open", "#475569")

W = 1900
d = Diagram(W, 5000, "Crevane CRM: observability workflows",
            "How one request becomes metrics, a trace and logs, how those become an alert, and how an engineer follows the signals back to a cause.")
y = 100

# ============================================================ 1. telemetry lifecycle
p = Panel(d, 40, y, W - 80, "1 · One request, three signals", [BR, GW, SV, AG, GY, TM, LK, PR],
          "Everything is correlated by the W3C trace context: the same trace_id is on the span and in every log line.")
p.msg("br", "gw", "fetch with traceparent header", TR, note="browser span is the ROOT of the trace")
p.msg("gw", "sv", "forward, trace context propagated", TR)
y0 = p.mark()
p.msg("sv", "sv", "span + RED metric + log line", SL)
p.region(y0, "inside the service, SDK", "#f8fafc", "#64748b")
p.msg("sv", "ag", "OTLP/gRPC: spans, metrics, logs", SL, note="batched, to the agent on the same node")
p.msg("ag", "ag", "enrich: pod, namespace, node", SL)
p.msg("ag", "gy", "OTLP/gRPC", SL)
y0 = p.mark()
p.msg("gy", "gy", "tail-sample the whole trace", TR, note="keep: errors, > 1 s, LLM > 1000 tokens, 25% of the rest")
p.region(y0, "decision after 10 s", "#faf5ff", "#7c3aed")
p.msg("gy", "tm", "kept traces", TR)
p.msg("gy", "pr", "metrics (OTLP, 100% of traffic)", MT, note="RED metrics are never sampled, only traces are")
p.msg("gy", "lk", "logs, with trace_id as a field", LG)
p.msg("tm", "pr", "service-graph metrics (remote write)", MT, dash="6 3")
p.msg("pr", "pr", "scrape exporters and kubelet (30 s)", MT)
p.msg("br", "gy", "RUM spans via /otlp (separate path)", TR, note="span_metrics/web turns 100% of browser spans into metrics BEFORE sampling")
y = p.finish() + 22

# ============================================================ 2. SLO and alert
p = Panel(d, 40, y, W - 80, "2 · From a metric to a page (SLO burn-rate alerting)", [PR, PY, AM, SN, ENG, RB],
          "The page fires on user impact (error budget burn), never on a cause such as CPU. Slow burns become tickets.")
p.msg("pr", "py", "request metrics feed recording rules", MT, note="SLO example: 99.5% of gateway requests succeed over 28 days")
p.msg("py", "pr", "burn-rate rules written back", MT, ret=True)
y0 = p.mark()
p.msg("pr", "pr", "evaluate: burn > 14x over 1 h AND 5 m", AL, note="two windows: long proves it is real, short proves it is still happening")
p.region(y0, "multi-window, multi-burn-rate", "#fef2f2", "#dc2626")
p.msg("pr", "am", "alert firing (severity=critical)", AL)
y0 = p.mark()
p.msg("am", "am", "group by alertname + slo, wait 10 s", AL)
p.msg("am", "am", "inhibit the matching warning", AL, note="one incident = one notification")
p.region(y0, "Alertmanager", "#f8fafc", "#64748b")
p.msg("am", "sn", "webhook: page", AL, note="warning severity goes to the ticket route instead")
p.msg("sn", "eng", "log line + counter + runbook link", AL, note="on AWS: Slack or PagerDuty")
p.msg("eng", "rb", "open runbook for this SLO", SL)
p.msg("pr", "am", "burn falls, alert resolves (send_resolved)", MT, ret=True)
y = p.finish() + 22

# ============================================================ 3. investigation
p = Panel(d, 40, y, W - 80, "3 · Investigate: metric, then trace, then log", [ENG, GR, PR, TM, LK],
          "Mitigate first, find the root cause after. Each hop is one click: the board links to Tempo, and Tempo links to Loki by trace_id.")
p.msg("eng", "gr", "open the SLO board and the service RED board", SL, note="symptom first: which route, which status, since when")
p.msg("gr", "pr", "PromQL: error ratio by route, p99 by route", MT)
p.msg("pr", "gr", "one route is red, latency or errors", MT, ret=True, note="the board also lists the slowest and the error traces for the same service")
p.msg("eng", "gr", "open a slow or error trace from that table", SL)
p.msg("gr", "tm", "TraceQL: service, status = error, duration", TR)
p.msg("tm", "gr", "waterfall: the deepest red span is the failing hop", TR, ret=True, note="compare with a healthy trace of the same route")
p.msg("eng", "gr", "'Logs for this span' link", SL)
p.msg("gr", "lk", "LogQL: trace_id = ... within span time ± 5 min", LG)
p.msg("lk", "gr", "the exact error line, with stack trace", LG, ret=True)
p.msg("eng", "eng", "mitigate: rollback, scale, shed load", AL, note="then verify: the short window clears and the alert resolves, about 5 to 10 min")
y = p.finish() + 22

# ============================================================ 4. blind spots
p = Panel(d, 40, y, W - 80, "4 · Who watches the watchers", [PR, GY, AG, AM, ENG],
          "The collectors are monitored too. If telemetry stops, nothing else can be trusted, so this has its own alerts.")
p.msg("pr", "gy", "scrape :8888 self-metrics (30 s)", MT, note="PodMonitor otel-collectors, both tiers")
p.msg("gy", "pr", "queue size, send_failed, refused spans", MT, ret=True)
y0 = p.mark()
p.msg("pr", "pr", "CollectorGatewayDown: absent(up == 1) for 2 m", AL, note="absent() because up==0 cannot fire once the target is gone")
p.msg("pr", "pr", "CollectorExportFailing / QueueNearlyFull > 80%", AL)
p.region(y0, "pipeline health rules", "#fef2f2", "#dc2626")
p.msg("pr", "am", "page: telemetry pipeline down", AL)
p.msg("am", "eng", "runbook: telemetry-pipeline.md", AL, note="first confirm the apps with a direct curl, because dashboards are flat")
p.msg("ag", "gy", "export fails: retries from the exporter queue", AL, note="default queue, not tuned here. memory_limiter refuses data before an OOM kill")
y = p.finish() + 22

d.legend(40, y, [
    ("line", "Trace signal", TR, None),
    ("line", "Metric signal", MT, None),
    ("line", "Log signal", LG, None),
    ("line", "OTLP, any signal", SL, None),
    ("line", "Alert path", AL, None),
    ("line", "Derived or returned (dashed)", MUTED, "4 3"),
], cols=3, col_w=300, title="Legend: line colour = signal type")
y += 112
d.h = int(y + 10)
d.save(pathlib.Path(__file__).resolve().parent.parent / "wf-observability.svg")
