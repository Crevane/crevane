#!/usr/bin/env python3
"""Run every panel query of a generated dashboard directly against Prometheus/Loki/Tempo and report panels that error or return no data.
Needs port-forwards: prometheus :19090, loki :13100, tempo :13200 (see scripts/pf.sh). Usage: check-dashboard.py <uid> [var=value ...]"""
import json, subprocess, sys, time, urllib.parse, pathlib

uid = sys.argv[1]
VARS = dict(a.split("=", 1) for a in sys.argv[2:])
path = pathlib.Path(__file__).resolve().parent.parent / "deploy/dashboards/generated" / f"{uid}.yaml"
import yaml  # PyYAML: the generated file is a ConfigMap whose data value is the dashboard JSON
dash = json.loads(next(iter(yaml.safe_load(path.read_text())["data"].values())))


def sub(s: str) -> str:
    for k, v in VARS.items():
        s = s.replace(f"${{{k}}}", v).replace(f"${k}", v)
    return s.replace("$__rate_interval", "2m").replace("$__interval", "1m").replace("$__range", "1h").replace("$__all", ".*")


def get(url: str, **params):
    out = subprocess.run(["curl", "-s", "-m", "25", "-G", url] + [x for k, v in params.items() for x in ("--data-urlencode", f"{k}={v}")], capture_output=True, text=True).stdout
    try:
        return json.loads(out)
    except Exception:
        return {"status": "error", "error": out[:120] or "no response"}


def run(t):
    ds = t["datasource"]["type"]
    now = int(time.time())
    if ds == "prometheus":
        r = get("http://localhost:19090/api/v1/query", query=sub(t["expr"]))
        if r.get("status") != "success":
            return "error", r.get("error", "?")
        return ("data" if r["data"]["result"] else "empty"), ""
    if ds == "loki":
        r = get("http://localhost:13100/loki/api/v1/query_range", query=sub(t["expr"]), limit=3, start=(now - 3600) * 10**9, end=now * 10**9)
        if r.get("status") != "success":
            return "error", str(r)[:120]
        return ("data" if r["data"]["result"] else "empty"), ""
    if ds == "tempo":
        r = get("http://localhost:13200/api/search", q=sub(t["query"]), limit=3, start=now - 3600, end=now + 60)
        if "traces" not in r and "error" in r:
            return "error", str(r)[:120]
        return ("data" if r.get("traces") else "empty"), ""
    return "skip", ""


ok = empty = bad = 0
for p in dash["panels"]:
    if p["type"] in ("row", "text") or not p.get("targets"):
        continue
    results = [run(t) for t in p["targets"]]
    errs = [m for s, m in results if s == "error"]
    if errs:
        bad += 1; print(f"  ERROR  {p['title']!r}: {errs[0]}")
    elif not any(s == "data" for s, _ in results):
        empty += 1; print(f"  empty  {p['title']!r}")
    else:
        ok += 1
print(f"{uid}: {ok} panels with data, {empty} empty, {bad} errors")
sys.exit(1 if bad else 0)
