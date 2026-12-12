from lib import *

# USE method (Brendan Gregg): for every resource, check Utilisation, Saturation, Errors.
NS = 'namespace=~"$namespace"'


def build():
    p = []
    p.append(text("How to read this", "**USE** = for each resource: **U**tilisation (how busy), **S**aturation (queueing / pressure, the early warning), **E**rrors. "
                  "Node memory *utilisation* can look fine while *pressure stall* (PSI) shows processes already waiting: check both.", 0, 0, 24, 3))
    p.append(row("Node: CPU, memory, disk", 3))
    p.append(stat("Node CPU utilisation", '1 - avg(rate(node_cpu_seconds_total{mode="idle"}[$__rate_interval]))', 0, 4, unit="percentunit", decimals=0,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.7}, {"color": "red", "value": 0.9}]))
    p.append(stat("Node memory utilisation", '1 - sum(node_memory_MemAvailable_bytes) / sum(node_memory_MemTotal_bytes)', 4, 4, unit="percentunit", decimals=0,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.8}, {"color": "red", "value": 0.92}]))
    p.append(stat("Memory pressure (PSI, waiting)", 'rate(node_pressure_memory_waiting_seconds_total[$__rate_interval])', 8, 4, unit="percentunit", decimals=2,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.05}, {"color": "red", "value": 0.2}],
                  desc="Saturation: share of time tasks stalled waiting for memory. Non-zero = the node is thrashing."))
    p.append(stat("Data disk used (/var)", '1 - sum(node_filesystem_avail_bytes{mountpoint="/var"}) / sum(node_filesystem_size_bytes{mountpoint="/var"})', 12, 4, unit="percentunit", decimals=0,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.75}, {"color": "red", "value": 0.9}]))
    p.append(stat("Clock offset", 'max(abs(node_timex_offset_seconds))', 16, 4, unit="s", decimals=3,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.05}, {"color": "red", "value": 0.5}],
                  desc="Clock skew corrupts traces (we saw a 47-minute 'span' when the VM clock drifted) and breaks token expiry."))
    p.append(stat("Pod restarts (1h)", f'sum(increase(kube_pod_container_status_restarts_total{{{NS}}}[1h]))', 20, 4,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}, {"color": "red", "value": 5}]))
    p.append(timeseries("CPU: utilisation vs load", [target('1 - avg(rate(node_cpu_seconds_total{mode="idle"}[$__rate_interval]))', "CPU used", "A"),
                                                     target('node_load1 / count(count by (cpu) (node_cpu_seconds_total))', "load1 per core (saturation)", "B")], 0, 8, 8, unit="percentunit",
                        desc="Utilisation near 100% is fine if load per core stays below 1. Load per core > 1 means runnable tasks are queueing."))
    p.append(timeseries("Memory: available vs pressure", [target('node_memory_MemAvailable_bytes', "available", "A"),
                                                         target('rate(node_pressure_memory_stalled_seconds_total[$__rate_interval]) * 1e9', "stalled (scaled)", "B")], 8, 8, 8, unit="bytes"))
    p.append(timeseries("Disk: IO busy time and pressure", [target('sum(rate(node_disk_io_time_seconds_total[$__rate_interval]))', "IO busy", "A"),
                                                          target('rate(node_pressure_io_waiting_seconds_total[$__rate_interval])', "IO waiting (PSI)", "B")], 16, 8, 8, unit="percentunit"))

    p.append(row("Workloads: per pod, in the crevane namespace", 16))
    p.append(timeseries("Memory working set vs limit (OOMKill risk)", [
        target(f'sum by (pod) (container_memory_working_set_bytes{{{NS}, container!="", container!="POD"}}) / sum by (pod) (kube_pod_container_resource_limits{{{NS}, resource="memory"}})', "{{pod}}", "A")], 0, 17, 12, unit="percentunit", maximum=1.2,
        thresholds=[{"color": "transparent", "value": None}, {"color": "orange", "value": 0.8}, {"color": "red", "value": 0.95}],
        desc="Ratio of real memory to the pod's limit. Approaching 1.0 means the kernel OOM-killer is next. Tempo hit this twice."))
    p.append(timeseries("CPU usage by pod (cores)", f'sum by (pod) (rate(container_cpu_usage_seconds_total{{{NS}, container!="", container!="POD"}}[$__rate_interval]))', 12, 17, 12, unit="short"))
    p.append(timeseries("Restarts (increase over 10m)", f'sum by (namespace, pod) (increase(kube_pod_container_status_restarts_total{{{NS}}}[10m]))', 0, 25, 8, stack=True,
                        desc="Errors for the pod resource. A climbing line is a crash loop."))
    p.append(table("Last termination reasons (OOMKilled, Error, ...)", [target(f'max by (namespace, pod, container, reason) (kube_pod_container_status_last_terminated_reason{{{NS}}} == 1)', "", instant=True, format="table")], 8, 25, 8, 8))
    p.append(table("Pods not Running/Succeeded", [target(f'sum by (namespace, pod, phase) (kube_pod_status_phase{{{NS}, phase!~"Running|Succeeded"}} == 1)', "", instant=True, format="table")], 16, 25, 8, 8))
    p.append(timeseries("Available replicas per deployment", f'sum by (deployment) (kube_deployment_status_replicas_available{{{NS}}})', 0, 33, 12))
    p.append(timeseries("Ingress controller: requests/s and connections", [target('sum(rate(nginx_ingress_controller_nginx_process_requests_total[$__rate_interval]))', "requests/s", "A"),
                                                            target('sum(nginx_ingress_controller_nginx_process_connections{state="active"})', "active connections", "B")], 12, 33, 12,
                        desc="Process-level view. Per-request status/latency come from ingress TRACES and the browser span-metrics (see Web Vitals dashboard); this ingress build exports no per-request series."))
    v = [var_query("namespace", 'label_values(kube_pod_info, namespace)', "Namespace", multi=True, include_all=True)]
    v[0]["current"] = {"selected": True, "text": ["crevane"], "value": ["crevane"]}
    v[0]["includeAll"] = True
    return dashboard("crevane-k8s-use", "Crevane / Kubernetes USE", p, v, ["use", "kubernetes"], desc="Utilisation, Saturation, Errors for nodes and workloads.")
