from lib import *

HTTP = 'http_server_request_duration_seconds'
SEL = 'job=~"crevane/($service)"'
ERR = f'{SEL}, http_response_status_code=~"5.."'


def build():
    p = []
    p.append(row("Golden signals: is this service healthy right now?", 0))
    p.append(stat("Request rate", f'sum(rate({HTTP}_count{{{SEL}}}[$__rate_interval]))', 0, 1, unit="reqps", desc="Traffic: requests per second."))
    p.append(stat("Error ratio (5xx)", f'sum(rate({HTTP}_count{{{ERR}}}[$__rate_interval])) / sum(rate({HTTP}_count{{{SEL}}}[$__rate_interval]))', 4, 1, unit="percentunit", decimals=2,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.01}, {"color": "red", "value": 0.05}],
                  desc="Errors: share of requests that failed on OUR side. 4xx are caller mistakes and are excluded on purpose."))
    p.append(stat("p95 latency", f'histogram_quantile(0.95, sum by (le) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval])))', 8, 1, unit="s", decimals=3,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.25}, {"color": "red", "value": 1}],
                  desc="Duration: 95% of requests are faster than this. Percentiles, never averages."))
    p.append(stat("p99 latency", f'histogram_quantile(0.99, sum by (le) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval])))', 12, 1, unit="s", decimals=3,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.5}, {"color": "red", "value": 2}]))
    p.append(stat("In flight", f'sum(http_server_active_requests{{{SEL}}}) or vector(0)', 16, 1, desc="Saturation hint: requests being served right now."))
    # Apps push OTLP, so they have no `up` series; readiness from kube-state-metrics is the equivalent.
    p.append(stat("Pods ready", 'count(kube_pod_status_ready{namespace="crevane", pod=~"($service)-[a-z0-9]+-[a-z0-9]+", condition="true"} == 1) or vector(0)', 20, 1,
                  thresholds=[{"color": "red", "value": None}, {"color": "green", "value": 1}]))

    p.append(row("Rate, Errors, Duration over time", 5))
    p.append(timeseries("Requests by route", f'sum by (job, http_route) (rate({HTTP}_count{{{SEL}}}[$__rate_interval]))', 0, 6, 8, unit="reqps",
                        desc="Route is the TEMPLATE (/deals/{id}), never the raw path: bounded cardinality."))
    p.append(timeseries("Errors by status", f'sum by (http_response_status_code) (rate({HTTP}_count{{{SEL}, http_response_status_code=~"[45].."}}[$__rate_interval]))', 8, 6, 8, unit="reqps", stack=True))
    p.append(timeseries("Latency percentiles", [
        target(f'histogram_quantile(0.50, sum by (le) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval])))', "p50", "A"),
        target(f'histogram_quantile(0.95, sum by (le) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval])))', "p95", "B"),
        target(f'histogram_quantile(0.99, sum by (le) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval])))', "p99", "C")], 16, 6, 8, unit="s",
        thresholds=[{"color": "transparent", "value": None}, {"color": "red", "value": 1}],
        desc="Exemplar-ready: bucket boundaries match the SLO thresholds (100ms/250ms/500ms/1s/2.5s)."))

    p.append(row("Slowest and most error-prone routes (find the culprit)", 14))
    p.append(table("Routes ranked by p95 latency", [target(
        f'topk(10, histogram_quantile(0.95, sum by (le, job, http_route) (rate({HTTP}_bucket{{{SEL}}}[$__rate_interval]))))', "", instant=True, format="table")], 0, 15, 12, 8))
    p.append(table("Routes ranked by error ratio", [target(
        f'topk(10, sum by (job, http_route) (rate({HTTP}_count{{{ERR}}}[$__rate_interval])) / sum by (job, http_route) (rate({HTTP}_count{{{SEL}}}[$__rate_interval])))', "", instant=True, format="table")], 12, 15, 12, 8))

    p.append(row("Saturation: what runs out first?", 23))
    p.append(timeseries("Postgres pool: acquired vs max", [
        target('sum by (job) (pgxpool_acquired_connections{job=~"crevane/($service)"})', "{{job}} in use", "A"),
        target('max by (job) (pgxpool_max_connections{job=~"crevane/($service)"})', "{{job}} max", "B")], 0, 24, 8,
        desc="A pool pinned at max means requests queue for a connection: latency climbs long before errors appear."))
    p.append(timeseries("Postgres pool: time spent waiting for a connection", f'sum by (job) (rate(pgxpool_empty_acquire_wait_time_nanoseconds_total{{job=~"crevane/($service)"}}[$__rate_interval])) / 1e9', 8, 24, 8, unit="s",
                        desc="Seconds of waiting per second. >0 means callers had to wait for a free connection (pool exhaustion)."))
    p.append(timeseries("Go runtime: goroutines and heap", [
        target('sum by (job) (go_goroutine_count{job=~"crevane/($service)"})', "{{job}} goroutines", "A"),
        target('sum by (job) (go_memory_used_bytes{job=~"crevane/($service)"})', "{{job}} heap bytes", "B")], 16, 24, 8,
        desc="Rising goroutines that never fall = leak. Heap near the container limit = OOMKill risk."))

    p.append(row("Pivot to traces and logs (same labels everywhere)", 32))
    p.append(traces_table("Slowest recent traces (Tempo)", '{ resource.service.name =~ "$service" && duration > 250ms }', 0, 33, 12, 9))
    p.append(traces_table("Recent error traces (Tempo)", '{ resource.service.name =~ "$service" && status = error }', 12, 33, 12, 9))
    p.append(logs("Error logs (Loki), click a trace_id to jump to the trace", '{k8s_namespace_name="crevane", service_name=~"$service"} | json | level=~"ERROR|WARN"', 0, 42))
    v = [var_query("service", 'label_values(http_server_request_duration_seconds_count{job=~"crevane/.*"}, job)', "Service", regex='/crevane\\/(.*)/', include_all=True)]
    return dashboard("crevane-red", "Crevane / Service RED", p, v, ["red", "service"], desc="Rate, Errors, Duration per service, with saturation and one-click pivots to traces and logs.")
