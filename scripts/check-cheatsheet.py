#!/usr/bin/env python3
"""Run every PromQL, LogQL and TraceQL query in docs/interview/04-cheat-sheets.md against the live backends.
A query passes if the backend accepts it. It is reported separately when it returns no data, because fault-only
series are legitimately empty on a healthy cluster. Needs the port-forwards listed at the top of that file."""
import json, pathlib, re, subprocess, sys, time

DOC = pathlib.Path(__file__).resolve().parent.parent / "docs/interview/04-cheat-sheets.md"
URL = {"promql": "http://localhost:19090/api/v1/query", "logql": "http://localhost:13100/loki/api/v1/query_range", "traceql": "http://localhost:13200/api/search"}


def get(url, **params):
    args = ["curl", "-s", "-m", "30", "-G", url]
    for k, v in params.items():
        args += ["--data-urlencode", f"{k}={v}"]
    out = subprocess.run(args, capture_output=True, text=True).stdout
    try:
        return json.loads(out)
    except ValueError:
        return {"status": "error", "error": out[:100] or "no response"}


def statements(block):
    """One query per non-comment line, joining continuation lines (a query continues while the next line is indented)."""
    cur = []
    for raw in block.splitlines():
        line = re.sub(r"\s+#.*$", "", raw) if not raw.lstrip().startswith("#") else ""
        if not line.strip():
            continue
        if cur and raw.startswith(" "):
            cur.append(line.strip())
        else:
            if cur:
                yield " ".join(cur)
            cur = [line.strip()]
    if cur:
        yield " ".join(cur)


def run(lang, q):
    now = int(time.time())
    if lang == "promql":
        r = get(URL[lang], query=q)
        if r.get("status") != "success":
            return "error", r.get("error", "?")
        return ("data" if r["data"]["result"] else "empty"), ""
    if lang == "logql":
        r = get(URL[lang], query=q.replace("<id>", "719e67e15d98f4c29fbc53b48f1fc66e"), limit=5, start=(now - 3600) * 10**9, end=now * 10**9)
        if r.get("status") != "success":
            return "error", str(r)[:120]
        return ("data" if r["data"]["result"] else "empty"), ""
    r = get(URL[lang], q=q, limit=5, start=now - 3600, end=now + 60)
    if "traces" not in r:
        return "error", str(r)[:120]
    return ("data" if r["traces"] else "empty"), ""


counts = {"data": 0, "empty": 0, "error": 0}
for lang, block in re.findall(r"```(promql|logql|traceql)\n(.*?)```", DOC.read_text(), re.S):
    for q in statements(block):
        status, msg = run(lang, q)
        counts[status] += 1
        if status != "data":
            print(f"  {status.upper():5} [{lang}] {q[:110]} {msg}")
print(counts)
sys.exit(1 if counts["error"] else 0)
