"""Tiny dashboards-as-code toolkit: Python builds Grafana dashboard JSON; `make dashboards` renders ConfigMaps the Grafana sidecar loads.
Design rules baked in here (the reasons are the interview material):
  * every dashboard has the same top-to-bottom story: health stat row -> RED -> saturation -> drill-down links
  * latency is always a percentile from histogram buckets (never an average), shown as p50/p95/p99
  * error rate is a RATIO (errors / total), not a count, so it is meaningful at any traffic level
  * panels link to Tempo/Loki with the same labels, so you can pivot metric -> trace -> log in one click
"""
from __future__ import annotations

import json

PROM = {"type": "prometheus", "uid": "prometheus"}
TEMPO = {"type": "tempo", "uid": "tempo"}
LOKI = {"type": "loki", "uid": "loki"}

_id = 0


def _next() -> int:
    global _id
    _id += 1
    return _id


def target(expr: str, legend: str = "", ref: str = "A", ds=PROM, instant: bool = False, **kw) -> dict:
    t = {"datasource": ds, "expr": expr, "legendFormat": legend, "refId": ref, "instant": instant}
    t.update(kw)
    return t


def _panel(kind: str, title: str, targets: list, x: int, y: int, w: int, h: int, desc: str = "", **extra) -> dict:
    p = {"id": _next(), "type": kind, "title": title, "description": desc, "datasource": targets[0]["datasource"] if targets else PROM,
         "targets": targets, "gridPos": {"x": x, "y": y, "w": w, "h": h}}
    p.update(extra)
    return p


def stat(title, expr, x, y, w=4, h=4, unit="short", desc="", thresholds=None, decimals=None, legend=""):
    steps = thresholds or [{"color": "green", "value": None}]
    fc = {"defaults": {"unit": unit, "thresholds": {"mode": "absolute", "steps": steps}, "decimals": decimals}, "overrides": []}
    return _panel("stat", title, [target(expr, legend, instant=True)], x, y, w, h, desc, fieldConfig=fc,
                  options={"reduceOptions": {"calcs": ["lastNotNull"]}, "colorMode": "background", "graphMode": "area", "textMode": "value"})


def timeseries(title, targets, x, y, w=12, h=8, unit="short", desc="", stack=False, thresholds=None, minimum=None, maximum=None, links=None):
    if isinstance(targets, str):
        targets = [target(targets)]
    custom = {"lineWidth": 2, "fillOpacity": 18 if stack else 8, "showPoints": "never", "spanNulls": True}
    if stack:
        custom["stacking"] = {"mode": "normal"}
    defaults = {"unit": unit, "custom": custom}
    if minimum is not None:
        defaults["min"] = minimum
    if maximum is not None:
        defaults["max"] = maximum
    if thresholds:
        defaults["thresholds"] = {"mode": "absolute", "steps": thresholds}
        custom["thresholdsStyle"] = {"mode": "line"}
    extra = {"fieldConfig": {"defaults": defaults, "overrides": []},
             "options": {"legend": {"displayMode": "table", "placement": "bottom", "calcs": ["lastNotNull", "max"]}, "tooltip": {"mode": "multi", "sort": "desc"}}}
    if links:
        extra["fieldConfig"]["defaults"]["links"] = links
    return _panel("timeseries", title, targets, x, y, w, h, desc, **extra)


def table(title, targets, x, y, w=12, h=8, desc="", overrides=None):
    return _panel("table", title, targets, x, y, w, h, desc, fieldConfig={"defaults": {}, "overrides": overrides or []},
                  options={"showHeader": True}, transformations=[{"id": "organize", "options": {"excludeByName": {"Time": True}}}])


def row(title, y):
    return {"id": _next(), "type": "row", "title": title, "collapsed": False, "gridPos": {"x": 0, "y": y, "w": 24, "h": 1}, "panels": []}


def text(title, md, x, y, w=24, h=3):
    return {"id": _next(), "type": "text", "title": title, "gridPos": {"x": x, "y": y, "w": w, "h": h}, "options": {"mode": "markdown", "content": md}}


def logs(title, expr, x, y, w=24, h=9):
    return _panel("logs", title, [target(expr, ds=LOKI)], x, y, w, h, options={"showTime": True, "wrapLogMessage": True, "enableLogDetails": True, "sortOrder": "Descending"})


def traces_table(title, traceql, x, y, w=24, h=8):
    return _panel("table", title, [{"datasource": TEMPO, "queryType": "traceql", "query": traceql, "refId": "A", "limit": 20, "tableType": "traces"}], x, y, w, h)


def var_query(name, query, label=None, multi=True, include_all=True, ds=PROM, regex=""):
    v = {"name": name, "label": label or name, "type": "query", "datasource": ds, "query": {"query": query, "refId": f"{name}-q"},
         "refresh": 2, "multi": multi, "includeAll": include_all, "sort": 1, "regex": regex}
    if include_all:
        v["allValue"] = ".*"
        v["current"] = {"selected": True, "text": "All", "value": "$__all"}
    return v


def dashboard(uid, title, panels, variables=None, tags=None, refresh="30s", desc="", links=None, time_from="now-1h") -> dict:
    return {"uid": uid, "title": title, "description": desc, "tags": ["crevane"] + (tags or []), "timezone": "browser", "schemaVersion": 39,
            "version": 1, "editable": True, "graphTooltip": 1, "refresh": refresh, "time": {"from": time_from, "to": "now"},
            "templating": {"list": variables or []}, "annotations": {"list": [{"builtIn": 1, "datasource": {"type": "grafana", "uid": "-- Grafana --"}, "enable": True, "hide": True, "iconColor": "rgba(0, 211, 255, 1)", "name": "Annotations & Alerts", "type": "dashboard"}]},
            "links": links or [], "panels": panels}


def explore_trace_link(traceql: str) -> str:
    q = json.dumps({"datasource": "tempo", "queries": [{"refId": "A", "queryType": "traceql", "query": traceql}], "range": {"from": "now-1h", "to": "now"}}, separators=(",", ":"))
    return "/explore?left=" + q


def configmap(name: str, uid: str, dash: dict) -> str:
    body = json.dumps(dash, indent=1)
    indented = "\n".join("    " + line for line in body.splitlines())
    return f"""apiVersion: v1
kind: ConfigMap
metadata:
  name: {name}
  namespace: observability
  labels:
    grafana_dashboard: "1"
    app.kubernetes.io/part-of: crevane
  annotations:
    grafana_folder: "Crevane"
data:
  {uid}.json: |
{indented}
"""
