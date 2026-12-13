"""Workflow diagram 1: every user and system scenario in the application, as sequence panels."""
import pathlib

from diagram import C, MUTED, Diagram
from sequence import Panel

ASYNC, ERR, DATA = C["async"], C["alert"], C["data"]
U = ("user", "Browser", "lucide-globe", "#475569")
WEB = ("web", "web BFF", "nextjs", "#111827")
GW = ("gw", "gateway", "go", "#00add8")
ACC = ("acc", "accounts", "go", "#00add8")
PIP = ("pip", "pipeline", "go", "#00add8")
CAT = ("cat", "catalog", "go", "#00add8")
WRK = ("wrk", "worker", "go", "#00add8")
PG = ("pg", "PostgreSQL", "postgresql", "#336791")
RD = ("rd", "Redis", "redis", "#dc382d")
KF = ("kf", "Redpanda", "lucide-radio", "#e2401b")
ORC = ("orc", "orchestrator", "langchain", "#7c3aed")
SCR = ("scr", "ai-scorer", "python", "#7c3aed")
LLM = ("llm", "LiteLLM", "litellm", "#7c3aed")
MOCK = ("mock", "model", "lucide-flask-conical", "#7c3aed")
VEC = ("vec", "pgvector", "postgresql", "#336791")

W = 1900
d = Diagram(W, 5000, "Crevane CRM: application workflows",
            "Five scenarios, one panel each. Solid = synchronous call, dashed orange = Kafka event, red = failure path, dashed grey = response.")
y = 100

# ============================================================ 1. sign in and read
p = Panel(d, 40, y, W - 80, "1 · Sign in and read a list (cache-aside)", [U, WEB, GW, RD, ACC, CAT, PG],
          "Cookie holds the JWT; the browser never sees it. Rate limits are enforced at the gateway, per tenant.")
p.msg("user", "web", "POST /api/auth/login")
p.msg("web", "gw", "POST /api/v1/auth/login", note="rate limit by client IP (20/min)")
p.msg("gw", "pg", "verify bcrypt hash", DATA)
p.msg("gw", "web", "200 + signed JWT", ret=True)
p.msg("web", "user", "Set-Cookie: httpOnly, SameSite", ret=True)
p.gap(6)
p.msg("user", "web", "GET products page")
p.msg("web", "gw", "GET /api/v1/products", note="attaches Bearer JWT from the cookie")
p.msg("gw", "rd", "INCR tenant counter", DATA, note="429 if over limit; fails OPEN if Redis is down")
p.msg("gw", "cat", "forward request")
y0 = p.mark()
p.msg("cat", "rd", "GET product:{id}", DATA)
p.msg("rd", "cat", "hit: return value", ret=True)
p.msg("cat", "pg", "miss: SELECT, then SET in Redis", DATA, note="Redis error never fails the request, it falls back to Postgres")
p.region(y0, "cache-aside", "#f0fdfa", "#0f766e")
p.msg("cat", "user", "200 JSON, rendered by Next.js", ret=True)
y = p.finish() + 22

# ============================================================ 2. write path
p = Panel(d, 40, y, W - 80, "2 · Create a deal (synchronous write, asynchronous fan-out)", [U, GW, PIP, ACC, PG, KF, WRK],
          "The API answers as soon as Postgres commits. Everything after that is eventually consistent and can fail without failing the user.")
p.msg("user", "gw", "POST /api/v1/deals", note="JWT verified, tenant_id from claims")
p.msg("gw", "pip", "forward")
p.msg("pip", "acc", "GET /accounts/{id}", note="verify the account exists. Timeout, retries on GET, circuit breaker")
p.msg("acc", "pip", "200 or 404", ret=True)
y0 = p.mark()
p.msg("pip", "pg", "BEGIN, INSERT deal, INSERT outbox row, COMMIT", DATA, note="state change and event are atomic: no dual write")
p.region(y0, "one transaction", "#f0fdfa", "#0f766e")
p.msg("pip", "user", "201 Created", ret=True)
p.gap(6)
y0 = p.mark()
p.msg("pip", "pg", "relay polls outbox (250 ms, SKIP LOCKED)", ASYNC, note="trace context was stored with the row")
p.msg("pip", "kf", "produce crm.deals  key=deal_id", ASYNC, note="same key, same partition, ordered per deal")
p.region(y0, "async · outbox relay", "#fff7ed", "#c2410c")
y0 = p.mark()
p.msg("kf", "wrk", "poll record", ASYNC)
p.msg("wrk", "pg", "INSERT processed_events ... ON CONFLICT DO NOTHING", ASYNC, note="0 rows means a duplicate: skip. Idempotent")
p.msg("wrk", "pg", "INSERT activity (+ notification), COMMIT", ASYNC)
p.msg("wrk", "kf", "commit offset", ASYNC, ret=True)
p.region(y0, "async · consumer (at-least-once)", "#fff7ed", "#c2410c")
y = p.finish() + 22

# ============================================================ 3. copilot
p = Panel(d, 40, y, W - 80, "3 · Ask the AI copilot (agent loop with guardrails)", [U, GW, ORC, LLM, MOCK, VEC],
          "The agent calls CRM tools with the caller's own JWT, so it can never see more than the user. Every loop is bounded.")
p.msg("user", "gw", "POST /api/v1/ai/chat/stream (SSE)")
p.msg("gw", "orc", "forward, streaming unbuffered")
p.msg("orc", "orc", "input check: 4000 chars max", ERR)
y0 = p.mark()
p.msg("orc", "llm", "chat completion (alias: fast)", note="system prompt marks tool output as untrusted data")
p.msg("llm", "mock", "OpenAI-compatible call")
p.msg("mock", "llm", "tool_call: pipeline_summary", ret=True)
p.msg("llm", "orc", "tool_call", ret=True)
p.msg("orc", "gw", "GET /api/v1/pipeline/summary", note="user's JWT. Stream sends a status event to the UI")
p.msg("orc", "vec", "similarity search (playbook questions)", C["data"], note="only when the model asks the knowledge-base tool")
p.region(y0, "loop: at most 6 steps and 12 000 tokens", "#faf5ff", "#7c3aed")
p.msg("orc", "llm", "final completion with tool results")
p.msg("orc", "user", "token events, then done {steps, tokens, outcome}", ret=True)
p.note("orc", "Guardrails, each counted as a metric:\n  max_steps  ·  token_budget  ·  input_length", width=250, side="left")
p.gap(14)
p.msg("orc", "user", "limit hit: apologetic answer, outcome=step_limit / token_budget", ERR, note="the run is stopped, not retried")
p.msg("llm", "orc", "provider error: 502 'temporarily unavailable'", ERR, note="CRM pages are unaffected")
y = p.finish() + 22

# ============================================================ 4. lead scoring
p = Panel(d, 40, y, W - 80, "4 · A new lead gets scored by the model (event-driven AI)", [U, GW, PIP, PG, KF, SCR, LLM],
          "Scoring is asynchronous, so a slow or failing model never slows lead creation.")
p.msg("user", "gw", "POST /api/v1/leads")
p.msg("gw", "pip", "forward")
p.msg("pip", "pg", "INSERT lead + outbox, COMMIT", DATA)
p.msg("pip", "user", "201 Created", ret=True)
p.msg("pip", "kf", "publish lead.created (via outbox)", ASYNC)
y0 = p.mark()
p.msg("kf", "scr", "consume lead.created", ASYNC)
p.msg("scr", "llm", "score this lead as JSON 0-100")
p.msg("llm", "scr", "completion", ret=True)
p.msg("scr", "scr", "validate against schema", note="model output is untrusted")
p.region(y0, "retry up to 3 times with backoff", "#fff7ed", "#c2410c")
p.msg("scr", "gw", "PUT /api/v1/leads/{id}/score", note="a set, not an increment, so redelivery is safe")
p.msg("gw", "pip", "forward")
p.msg("pip", "kf", "publish lead.scored (via outbox)", ASYNC)
p.msg("scr", "kf", "to crm.dlq", ERR, note="invalid output, or retries exhausted")
y = p.finish() + 22

# ============================================================ 5. failure handling
p = Panel(d, 40, y, W - 80, "5 · What happens when something breaks", [U, GW, PIP, ACC, KF, WRK],
          "Each failure mode and the design choice that contains it.")
p.msg("user", "gw", "request when accounts is slow or down")
p.msg("gw", "pip", "forward")
y0 = p.mark()
p.msg("pip", "acc", "GET /accounts/{id}  attempt 1", note="timeout 2 s")
p.msg("pip", "acc", "retry with backoff + jitter (GET only)", ERR)
p.msg("pip", "acc", "breaker opens after repeated failures", ERR, note="then fail fast instead of piling up goroutines")
p.region(y0, "outbound call: timeout, retry, circuit breaker", "#fef2f2", "#dc2626")
p.msg("pip", "user", "502 / 503 with a stable error body", ERR)
p.gap(8)
y0 = p.mark()
p.msg("kf", "wrk", "record that cannot be processed", ASYNC)
p.msg("wrk", "wrk", "retry: backoff + jitter, 3 tries", ERR)
p.gap(10)
p.msg("wrk", "kf", "still failing or poison: to crm.dlq", ERR, note="partition keeps moving. Replay the DLQ after the fix")
p.region(y0, "consumer failure", "#fef2f2", "#dc2626")
p.msg("user", "gw", "burst above the tenant limit")
p.msg("gw", "user", "429 Too Many Requests + Retry-After", ERR, note="load shedding at the edge protects every backend")
y = p.finish() + 22

d.legend(40, y, [
    ("line", "Synchronous call", C["sync"], None),
    ("line", "Kafka event (dashed)", ASYNC, "6 3"),
    ("line", "Failure path", ERR, None),
    ("line", "Datastore access", DATA, None),
    ("line", "Response", MUTED, "4 3"),
], cols=3, col_w=300, title="Legend")
y += 112
d.h = int(y + 10)
d.save(pathlib.Path(__file__).resolve().parent.parent / "wf-application.svg")
