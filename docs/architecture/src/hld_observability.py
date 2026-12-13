"""HLD 2: the observability platform. Left to right: where signals are born, how they are collected and processed, where they are stored,
and how people and alerts consume them. Colour = signal type, identical across all diagrams."""
import pathlib

from diagram import C, MUTED, Diagram

SLATE = "#64748b"
d = Diagram(2000, 990, "Crevane CRM: observability and monitoring architecture (HLD)",
            "OpenTelemetry end to end. Services push OTLP, infrastructure and data stores are scraped. Colour shows the signal type.")

# ------------------------------------------------------------------ columns
d.group(40, 100, 340, 722, "1 · Signal sources", "lucide-activity")
d.group(450, 100, 500, 722, "2 · Collect and process", "opentelemetry-mono", stroke="#4f62ad", label_color="#4f62ad")
d.group(1020, 100, 330, 722, "3 · Store", "lucide-database")
d.group(1420, 100, 540, 722, "4 · Query, alert, respond", "lucide-gauge")

# ------------------------------------------------------------------ 1. sources
d.text(60, 140, "PUSH · OTLP", 10, 700, MUTED, spacing="0.8")
brw = d.node(60, 150, 300, 56, "Browser (RUM)", "web vitals, fetch and click spans", "lucide-globe", "#475569")
web = d.node(60, 218, 300, 56, "web BFF", "Next.js, @vercel/otel", "nextjs", "#111827")
ing = d.node(60, 286, 300, 56, "ingress-nginx", "OTel module, JSON access logs", "nginx", "#009639")
go = d.node(60, 354, 300, 56, "Go services", "gateway, accounts, pipeline,\ncatalog, worker, alertsink", "go", "#00add8")
py = d.node(60, 422, 300, 56, "Python services", "ai-orchestrator, ai-scorer, mock-llm", "python", "#3776ab")
lit = d.node(60, 490, 300, 56, "LiteLLM", "traces + spend and token metrics", "litellm", "#7c3aed")
d.text(60, 576, "WRITE · STDOUT", 10, 700, MUTED, spacing="0.8")
cnt = d.node(60, 586, 300, 56, "Container logs", "JSON with trace_id on every line", "lucide-file-text", "#0e7490")
d.text(60, 672, "PULL · SCRAPED", 10, 700, MUTED, spacing="0.8")
dat = d.node(60, 682, 300, 56, "Data tier exporters", "postgres, redis, redpanda", "postgresql", "#336791")
k8s = d.node(60, 750, 300, 56, "Kubernetes", "kubelet, kube-state, node-exporter", "kubernetes", "#326ce5")

# ------------------------------------------------------------------ 2. collectors
agt = d.node(474, 150, 452, 150, "OTel Collector · agent", "DaemonSet, one per node, hostPort 4317 / 4318", "opentelemetry-mono", "#4f62ad", tag="TIER 1", top=True)
d.chips(492, 212, ["memory_limiter", "k8s_attributes", "resource/cluster", "batch"])
d.text(492, 262, "receivers: otlp (grpc, http + CORS), filelog, kubelet_stats", 10.5, 400, MUTED)
d.text(492, 280, "adds pod, namespace, node and cluster attributes", 10.5, 400, MUTED)

gwy = d.node(474, 366, 452, 262, "OTel Collector · gateway", "Deployment, central tier, OTLP :4317", "opentelemetry-mono", "#4f62ad", tag="TIER 2", top=True)
d.chips(492, 428, ["memory_limiter", "tail_sampling", "batch"])
d.text(492, 476, "tail_sampling keeps", 10.5, 700, "#3730a3")
d.text(492, 494, "every error  ·  every trace slower than 1 s\nevery LLM run over 1000 output tokens  ·  25% of the rest", 10.5, 400, MUTED)
d.rect(492, 546, 416, 66, fill="#faf5ff", stroke="#e9d5ff", r=5)
d.text(504, 564, "span_metrics/web connector", 10.5, 700, "#6d28d9")
d.text(504, 580, "Browser RED and Web Vitals computed from 100% of spans\nBEFORE sampling, so they are not skewed to errors.", 10, 400, MUTED)

pst = d.node(474, 662, 452, 144, "Prometheus scrape", "ServiceMonitor and PodMonitor discovery", "prometheus", "#e6522c", top=True)
d.text(492, 724, "litellm, postgres, redis, redpanda, kube-state-metrics, kubelet,\nnode-exporter, ingress-nginx, alertmanager, grafana,\nand both OTel collectors (self-metrics)", 10.5, 400, MUTED)

# ------------------------------------------------------------------ 3. storage
lok = d.node(1044, 160, 282, 90, "Loki", "logs, filesystem store, 24h", "loki", "#f5a800")
tmp = d.node(1044, 290, 282, 90, "Tempo", "traces + service-graph generator\n24h, 2Gi volume", "tempo", "#f9a825")
prm = d.node(1044, 440, 282, 116, "Prometheus", "metrics TSDB, 24h\nOTLP + remote-write receiver\nexemplars enabled", "prometheus", "#e6522c")
slo = d.node(1044, 620, 282, 96, "Pyrra", "9 SLOs become recording rules\nand multi-window burn-rate alerts", "lucide-timer", "#2563eb")

# ------------------------------------------------------------------ 4. consume
gra = d.node(1444, 150, 492, 112, "Grafana", "7 dashboards as code. Metric, trace and log views\nlink to each other by trace_id and labels.", "grafana", "#f46800", top=True)
alm = d.node(1444, 500, 252, 92, "Alertmanager", "group, inhibit, route\ncritical pages, warning tickets", "alertmanager", "#e6522c")
snk = d.node(1736, 500, 200, 92, "alertsink", "logs, counts, serves alerts\nSlack/PagerDuty on AWS", "go", "#00add8")
eng = d.node(1444, 660, 492, 120, "Engineer on call", "alert  →  runbook  →  dashboard  →  trace  →  log  →  fix", "lucide-user", "#475569", top=True)
d.text(1464, 752, "docs/runbooks  ·  make drill (blind incident practice)", 10.5, 400, MUTED)

# ================================================================== FLOWS
# push: one trunk from every OTLP source into the agent
TRUNK = 412
for s in (brw, web, ing, go, py, lit):
    d.line(s["r"], s["cy"], TRUNK, s["cy"], SLATE, 1.4)
d.line(TRUNK, brw["cy"], TRUNK, lit["cy"], SLATE, 1.4)
d.arrow([(TRUNK, 225), (agt["l"], 225)], SLATE, sw=2.4, label="OTLP\ntraces · metrics · logs", at=(TRUNK + 0, 200)) if False else d.arrow([(TRUNK, 225), (agt["l"], 225)], SLATE, sw=2.4)
# container stdout -> agent filelog (up the left lane)
d.arrow([(cnt["r"], cnt["cy"]), (436, cnt["cy"]), (436, 272), (agt["l"], 272)], C["log"], label="filelog", at=(436, 560))
# scraped sources -> Prometheus scrape
d.arrow([(dat["r"], dat["cy"]), (pst["l"], dat["cy"])], C["metric"], dash="6 3", label="scrape", at=(412, dat["cy"] - 12))
d.arrow([(k8s["r"], k8s["cy"]), (pst["l"], k8s["cy"])], C["metric"], dash="6 3", label="scrape", at=(412, k8s["cy"] - 12))

# agent -> gateway
d.arrow([(agt["cx"], agt["b"]), (gwy["cx"], gwy["t"])], SLATE, sw=2.4, label="OTLP / gRPC", at=(agt["cx"] + 50, 333))
# gateway -> stores, three clean lanes in the gap
d.arrow([(gwy["r"], 430), (968, 430), (968, 205), (lok["l"], 205)], C["log"], label="logs", at=(968, 260))
d.arrow([(gwy["r"], 470), (992, 470), (992, 335), (tmp["l"], 335)], C["trace"], label="traces\nOTLP/gRPC", at=(992, 404), lpos=0.5) if False else d.arrow([(gwy["r"], 470), (992, 470), (992, 335), (tmp["l"], 335)], C["trace"], label="traces", at=(992, 400))
d.arrow([(gwy["r"], 510), (prm["l"], 510)], C["metric"], label="metrics\nOTLP/HTTP", at=(986, 496)) if False else d.arrow([(gwy["r"], 510), (prm["l"], 510)], C["metric"], label="metrics", at=(990, 524))
# prometheus scrape -> prometheus
d.arrow([(pst["r"], pst["cy"]), (1004, pst["cy"]), (1004, 540), (prm["l"], 540)], C["metric"], dash="6 3", label="samples", at=(1004, 640))
# tempo -> prometheus (service graph) and prometheus <-> pyrra
d.arrow([(tmp["cx"], tmp["b"]), (tmp["cx"], prm["t"])], C["metric"], dash="6 3", label="service-graph metrics\n(remote write)", at=(tmp["cx"] + 62, 410))
d.arrow([(prm["cx"], prm["b"]), (prm["cx"], slo["t"])], C["metric"], both=True, label="rules, burn rates", at=(prm["cx"] + 52, 588))

# stores -> grafana (query lanes)
d.arrow([(lok["r"], 205), (gra["l"], 205)], C["log"], label="LogQL", at=(1385, 195))
d.arrow([(tmp["r"], 335), (1372, 335), (1372, 232), (gra["l"], 232)], C["trace"], label="TraceQL", at=(1372, 290))
d.arrow([(prm["r"], 470), (1398, 470), (1398, 252), (gra["l"], 252)], C["metric"], label="PromQL", at=(1398, 360))
# prometheus -> alertmanager -> sink -> engineer
d.arrow([(prm["r"], 546), (1412, 546), (1412, alm["cy"]), (alm["l"], alm["cy"])][:2] + [(alm["l"], 546)], C["alert"], label="alert rules fire", at=(1385, 532))
d.arrow([(alm["r"], alm["cy"]), (snk["l"], snk["cy"])], C["alert"], label="webhook", at=(1716, alm["cy"] - 14))
d.arrow([(snk["cx"], snk["b"]), (snk["cx"], eng["t"])], C["alert"], label="page / ticket", at=(snk["cx"] + 42, 626))

# ------------------------------------------------------------------ legend
d.legend(40, 842, [
    ("line", "OTLP push (any signal)", SLATE, None),
    ("line", "Traces", C["trace"], None),
    ("line", "Metrics", C["metric"], None),
    ("line", "Logs", C["log"], None),
    ("line", "Scrape or derived metrics (pull)", C["metric"], "6 3"),
    ("line", "Alerts and notifications", C["alert"], None),
], cols=3, col_w=300, title="Legend: line colour = signal type")
d.text(1000, 876, "Metric names differ by language: Go services emit http_server_request_duration_seconds, Python services emit\nhttp_server_duration_milliseconds. Dashboards and SLOs account for both. Retention is 24h because this is a local lab.", 10.5, 400, MUTED, italic=True)

d.save(pathlib.Path(__file__).resolve().parent.parent / "hld-observability.svg")
