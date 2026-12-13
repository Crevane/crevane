"""HLD 1: the application (what runs in the crevane namespace and how data moves). Observability is a separate diagram.

Every arrow corresponds to an edge allowed in deploy/policies/crevane-netpol.yaml.
"""
import pathlib

from diagram import C, MUTED, Diagram

PURPLE = "#7c3aed"
d = Diagram(1920, 960, "Crevane CRM: application architecture (HLD)",
            "Classic Go microservices and an agentic AI layer in one Kubernetes namespace. Telemetry is left out on purpose, see hld-observability.")

# ---------------------------------------------------------------- zones
d.group(40, 100, 1840, 112, "Clients and edge", "lucide-globe")
d.group(40, 236, 1840, 548, "Kubernetes · namespace crevane", "kubernetes", stroke="#326ce5", label_color="#326ce5")
d.rect(80, 404, 1130, 210, fill="#fcfdff", stroke="#cbd5e1", r=8, dash="5 4")
d.text(94, 422, "CLASSIC SERVICES · Go", 10, 700, MUTED, spacing="0.8")
d.rect(1262, 400, 590, 354, fill="#faf5ff", stroke="#d8b4fe", r=8, dash="5 4")
d.text(1276, 418, "AGENTIC AI · Python", 10, 700, PURPLE, spacing="0.8")

# ---------------------------------------------------------------- clients and edge
user = d.node(70, 134, 150, 60, "Sales user", "", "lucide-user", "#475569")
ui = d.node(270, 134, 170, 60, "Next.js UI", "in the browser", "nextjs", "#111827")
ing = d.node(490, 134, 190, 60, "ingress-nginx", "edge router", "nginx", "#009639")
k6 = d.node(820, 134, 170, 60, "k6", "load tests", "k6", "#7d64ff", tag="TEST", dash="4 3")

# ---------------------------------------------------------------- request path
web = d.node(490, 276, 190, 62, "web (BFF)", "Next.js server", "nextjs", "#111827")
gw = d.node(800, 272, 210, 66, "gateway", "JWT, rate limit, routing", "go", "#00add8")
gdb = d.node(1070, 283, 150, 44, "gateway db", "", "postgresql", "#336791")

# ---------------------------------------------------------------- classic services and their databases
acc = d.node(100, 436, 190, 58, "accounts", "accounts, contacts", "go", "#00add8")
pip = d.node(360, 436, 190, 58, "pipeline", "leads, deals, stages", "go", "#00add8")
wrk = d.node(620, 436, 190, 58, "worker", "activity feed", "go", "#00add8", tag="CONSUMER")
cat = d.node(880, 436, 190, 58, "catalog", "products, quotes", "go", "#00add8")
adb = d.node(100, 530, 130, 44, "accounts db", "", "postgresql", "#336791")
pdb = d.node(360, 530, 130, 44, "pipeline db", "", "postgresql", "#336791")
wdb = d.node(620, 530, 130, 44, "worker db", "", "postgresql", "#336791")
cdb = d.node(880, 530, 130, 44, "catalog db", "", "postgresql", "#336791")
rds = d.node(1030, 530, 140, 44, "Redis", "", "redis", "#dc382d")

kfk = d.node(100, 650, 1140, 64, "Redpanda (Kafka API)", "topics: crm.accounts  crm.leads  crm.deals  crm.dlq", "lucide-radio", "#e2401b", tag="EVENT BUS")

# ---------------------------------------------------------------- AI layer
scr = d.node(1300, 436, 220, 58, "ai-scorer", "scores new leads", "python", PURPLE, tag="CONSUMER")
orc = d.node(1560, 436, 260, 58, "ai-orchestrator", "LangGraph copilot, RAG", "langchain", PURPLE)
llm = d.node(1360, 548, 340, 56, "LiteLLM proxy", "single egress for every model call", "litellm", PURPLE)
mock = d.node(1360, 664, 140, 56, "mock-llm", "default, $0", "lucide-flask-conical", PURPLE, dash="4 3")
pgv = d.node(1620, 664, 200, 56, "postgres + pgvector", "RAG chunks, spend", "postgresql", "#336791")
ant = d.node(1440, 816, 220, 60, "Anthropic API", "opt-in: make llm-real", "anthropic", "#d97757", tag="EXTERNAL", dash="4 3")

# ================================================================ flows
# client -> edge -> web -> gateway
d.arrow([(user["r"], user["cy"]), (ui["l"], ui["cy"])], C["sync"])
d.arrow([(ui["r"], ui["cy"]), (ing["l"], ing["cy"])], C["sync"], label="HTTPS", at=(465, ui["cy"] - 16))
d.arrow([(ing["cx"], ing["b"]), (web["cx"], web["t"])], C["sync"], label="pages, /api", at=(ing["cx"] + 50, 244))
d.arrow([(web["r"], web["cy"]), (gw["l"], gw["cy"])], C["sync"], label="REST + SSE\nBearer JWT", at=(740, web["cy"] - 26))
d.arrow([(k6["cx"], k6["b"]), (gw["cx"], gw["t"])], "#7d64ff", dash="5 4", label="API load\n(port-forward)", at=(k6["cx"] + 58, 236))
d.arrow([(gw["r"], gw["cy"]), (gdb["l"], gdb["cy"])], C["data"], label="SQL", at=(1040, gw["cy"] - 14))

# gateway -> services (REST bus)
BUS = 372
d.line(gw["cx"], gw["b"], gw["cx"], BUS, C["sync"], 1.6)
d.line(acc["cx"], BUS, orc["cx"], BUS, C["sync"], 1.6)
d.gap(1110, BUS)
for t in (acc, pip, wrk, cat):
    d.arrow([(t["cx"], BUS), (t["cx"], t["t"])], C["sync"])
d.arrow([(scr["cx"], scr["t"]), (scr["cx"], BUS)], C["sync"], label="PUT score", at=(scr["cx"], BUS - 14))
d.arrow([(orc["cx"], BUS), (orc["cx"], orc["t"])], C["sync"], both=True, label="chat, tool calls (user JWT)", at=(orc["cx"] - 10, BUS - 14))
d.pill(150, BUS, "REST", C["sync"])

d.arrow([(pip["l"], pip["cy"]), (acc["r"], acc["cy"])], C["sync"], label="check account", at=(325, pip["cy"] - 14))

# gateway -> redis (rate limit), catalog -> redis (cache)
d.arrow([(1000, gw["b"]), (1000, 360), (1110, 360), (1110, rds["t"])], C["data"], label="rate limit", at=(1055, 360))
d.arrow([(cat["r"] - 40, cat["b"]), (cat["r"] - 40, rds["t"] - 0)], C["data"], label="cache", at=(cat["r"] - 62, 512))

# service -> own database
for s, db in ((acc, adb), (pip, pdb), (wrk, wdb), (cat, cdb)):
    d.arrow([(db["l"] + 40, s["b"]), (db["l"] + 40, db["t"])], C["data"])

# events: outbox relay publishes, consumers read
for s in (acc, pip):
    d.arrow([(s["r"] - 20, s["b"]), (s["r"] - 20, kfk["t"])], C["async"], dash="6 3", label="publish", at=(s["r"] - 20, 620))
d.arrow([(wrk["r"] - 20, kfk["t"]), (wrk["r"] - 20, wrk["b"])], C["async"], dash="6 3", label="consume", at=(wrk["r"] - 20, 620))
d.arrow([(kfk["r"], kfk["cy"]), (1276, kfk["cy"]), (1276, scr["cy"]), (scr["l"], scr["cy"])], C["async"], dash="6 3", label="lead.created", at=(1276, 600))

# AI
d.arrow([(scr["cx"] + 30, scr["b"]), (scr["cx"] + 30, llm["t"])], C["sync"], label="score prompt", at=(scr["cx"] + 30, 523))
d.arrow([(orc["cx"] - 70, orc["b"]), (orc["cx"] - 70, llm["t"])], C["sync"], label="completions", at=(orc["cx"] - 70, 523))
d.arrow([(orc["r"] - 50, orc["b"]), (orc["r"] - 50, pgv["t"])], C["data"], label="vector search", at=(orc["r"] - 50, 600))
d.arrow([(1670, llm["b"]), (1670, pgv["t"])], C["data"], label="spend,\nkeys", at=(1698, 632))
d.arrow([(1430, llm["b"]), (1430, mock["t"])], C["sync"])
d.arrow([(1540, llm["b"]), (1540, ant["t"])], C["egress"], label="HTTPS egress\n(only path out)", at=(1540, 790))

# ================================================================ legend
d.legend(40, 806, [
    ("line", "Synchronous request (REST, SSE)", C["sync"], None),
    ("line", "Event on Kafka (outbox, at-least-once)", C["async"], "6 3"),
    ("line", "Datastore access", C["data"], None),
    ("line", "Leaves the cluster", C["egress"], None),
    ("line", "Test traffic", "#7d64ff", "5 4"),
    ("box", "Dashed box: optional or test component", "#64748b", "4 3"),
], cols=2, col_w=330)
d.text(40, 936, "Each service owns its database; cross-service reads go through APIs. Edges match deploy/policies/crevane-netpol.yaml. Redpanda has no official logo in the icon sets, so a generic radio glyph is used.", 10.5, 400, MUTED, italic=True)

d.save(pathlib.Path(__file__).resolve().parent.parent / "hld-application.svg")
