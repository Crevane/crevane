from lib import *

# Each SLO: (slug, display name, target, error-ratio expression for "right now", burn-rate metric family)
H = "http_server_request_duration_seconds"
M = "http_server_duration_milliseconds"
SLOS = [
    ("gateway-availability", "Gateway availability", 0.995, H),
    ("gateway-latency", "Gateway latency (p95 < 500ms)", 0.95, H),
    ("pipeline-availability", "Pipeline availability", 0.999, H),
    ("pipeline-latency", "Pipeline latency (p99 < 250ms)", 0.99, H),
    ("event-freshness", "Event freshness (< 5s)", 0.99, "crevane_consumer_event_age_seconds"),
    ("event-processing-success", "Event processing success", 0.995, "crevane_consumer_records"),
    ("copilot-availability", "Copilot availability", 0.99, M),
    ("copilot-run-health", "Copilot run health", 0.97, "crevane_agent_runs"),
    ("lead-scoring-quality", "Lead scoring quality", 0.98, "crevane_scorer_leads"),
]


# Totals per SLO, used to tell "healthy, no errors yet" (burn = 0) from "no traffic at all" (no data).
TOTALS = {
    "event-processing-success": 'crevane_consumer_records_total{group="worker-activity"}',
    "copilot-availability": 'http_server_duration_milliseconds_count{job="crevane/ai-orchestrator",http_target="/ai/chat"}',
    "copilot-run-health": 'crevane_agent_runs_total{outcome!="blocked"}',
    "lead-scoring-quality": 'crevane_scorer_leads_total{result!="skipped"}',
}


def burn(slug, fam, win):
    raw = f'max({fam}:burnrate{win}{{slo="{slug}"}})'
    tot = TOTALS.get(slug)
    if not tot:
        return raw
    # A ratio's numerator is an empty vector until the first error exists, so burnrate has NO series (not 0). Fall back to 0 only while traffic exists.
    return f'({raw} or (sum(rate({tot}[{win}])) > bool 0) * 0)'


def build():
    p = []
    p.append(text("How to use this board",
                  "**Burn rate** = how many times faster than sustainable the error budget is being spent (1 = exactly exhausted at the end of the window). "
                  "A page needs a high burn over a long window **and** a short one. This board shows the burn rate over the paging windows for every SLO, "
                  "the alerts that are firing, and the **notifications actually delivered** by Alertmanager. For full budget graphs per SLO open **Pyrra** (`make slo-ui`).", 0, 0, 24, 4))
    p.append(row("Are we burning budget right now?  (green < 1 sustainable, orange 1-7 ticket, red > 7 page)", 4))
    for i, (slug, name, tgt, fam) in enumerate(SLOS):
        x, y = (i % 3) * 8, 5 + (i // 3) * 4
        # the 1h burn rate: the long window of the fastest paging alert
        p.append(stat(name, f'{burn(slug, fam, "1h")} / (1 - {tgt})', x, y, w=8, unit="none", decimals=1,
                      thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}, {"color": "red", "value": 7}],
                      desc=f"Target {tgt*100:g}%. Value = 1h burn rate (x budget). No data = no traffic in the window."))
    p.append(row("Burn rate over time (paging windows)", 17))
    for i, (slug, name, tgt, fam) in enumerate(SLOS[:6]):
        pass
    p.append(timeseries("Short window (5m): is it happening NOW?", [target(f'{burn(s, f, "5m")} / (1 - {t})', n, chr(65 + i)) for i, (s, n, t, f) in enumerate(SLOS) if f in (H, M, 'crevane_consumer_records', 'crevane_agent_runs', 'crevane_scorer_leads')], 0, 18, 12, unit="none",
                        thresholds=[{"color": "transparent", "value": None}, {"color": "red", "value": 14}],
                        desc="Burn rate over 5 minutes. Resets fast after a fix, which is why alerts require it."))
    p.append(timeseries("Long window (1h): is it SUSTAINED?", [target(f'{burn(s, f, "1h")} / (1 - {t})', n, chr(65 + i)) for i, (s, n, t, f) in enumerate(SLOS) if f in (H, M, 'crevane_consumer_records', 'crevane_agent_runs', 'crevane_scorer_leads')], 12, 18, 12, unit="none",
                        thresholds=[{"color": "transparent", "value": None}, {"color": "red", "value": 14}],
                        desc="Burn rate over 1 hour. A page fires when BOTH this and the 5m window exceed 14."))
    p.append(row("Live SLIs (what users experience right now)", 26))
    p.append(timeseries("Gateway error ratio vs budget", [
        target(f'sum(rate({H}_count{{job="crevane/gateway",http_route=~"/api/v1/.*",http_response_status_code=~"5.."}}[$__rate_interval])) / sum(rate({H}_count{{job="crevane/gateway",http_route=~"/api/v1/.*"}}[$__rate_interval]))', "error ratio", "A"),
        target('vector(0.005)', "budget (0.5%)", "B")], 0, 27, 8, unit="percentunit", minimum=0))
    p.append(timeseries("Pipeline error ratio vs budget", [
        target(f'sum(rate({H}_count{{job="crevane/pipeline",http_response_status_code=~"5.."}}[$__rate_interval])) / sum(rate({H}_count{{job="crevane/pipeline"}}[$__rate_interval]))', "error ratio", "A"),
        target('vector(0.001)', "budget (0.1%)", "B")], 8, 27, 8, unit="percentunit", minimum=0))
    p.append(timeseries("Share of events fresher than 5s", 'sum(rate(crevane_consumer_event_age_seconds_bucket{group="worker-activity",le="5"}[$__rate_interval])) / sum(rate(crevane_consumer_event_age_seconds_count{group="worker-activity"}[$__rate_interval]))', 16, 27, 8, unit="percentunit", maximum=1))
    p.append(row("Alerts", 35))
    p.append(table("Alerts firing or pending (Prometheus)", [target('sum by (alertname, slo, severity, long, alertstate) (ALERTS{alertname=~"ErrorBudgetBurn|SLOMetricAbsent",alertstate=~"firing|pending"})', "", instant=True, format="table")], 0, 36, 12, 8))
    p.append(timeseries("Notifications delivered by Alertmanager", 'sum by (integration) (increase(alertmanager_notifications_total[$__interval]))', 12, 36, 6, unit="short",
                        desc="Delivery matters as much as detection: an alert that fires but is never delivered is an outage you don't know about."))
    p.append(timeseries("Failed notifications", 'sum(increase(alertmanager_notifications_failed_total[$__interval])) or vector(0)', 18, 36, 6, thresholds=[{"color": "transparent", "value": None}, {"color": "red", "value": 1}]))
    p.append(logs("Alert notifications received (Loki: alertsink)", '{k8s_namespace_name="observability", k8s_container_name="app"} | json | msg=~"alert (firing|resolved)"', 0, 44, 24, 8))
    return dashboard("crevane-slo", "Crevane / SLOs & error budgets", p, [], ["slo", "alerting"], desc="Burn rates, live SLIs and alert delivery for every SLO.", time_from="now-3h")
