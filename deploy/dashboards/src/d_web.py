from lib import *

V = 'web_span_calls_total{web_vital_name!=""}'


def good_ratio(name):
    return f'sum(increase(web_span_calls_total{{web_vital_name="{name}", web_vital_rating="good"}}[$__range])) / sum(increase(web_span_calls_total{{web_vital_name="{name}"}}[$__range]))'


def build():
    # "No samples yet" must read as "no data", not "0% good" (which would look like an outage).
    p = []
    p.append(text("Reading Web Vitals",
                  "Vitals are judged at the **75th percentile per page**, and each sample is rated *good / needs-improvement / poor* by fixed thresholds "
                  "(LCP 2.5s, INP 200ms, CLS 0.1). The SLI that scales is **% of good samples**. These come from **100% of browser spans** (computed in the collector before tail sampling), "
                  "so they are unbiased, unlike the sampled traces. LCP/INP/CLS are reported when a page is hidden or interacted with, so they appear after you navigate away.", 0, 0, 24, 4))
    p.append(row("Share of 'good' experiences (higher is better)", 4))
    for i, (n, th) in enumerate([("LCP", "Largest Contentful Paint: when the main content is visible"), ("INP", "Interaction to Next Paint: responsiveness"), ("CLS", "Cumulative Layout Shift: visual stability"),
                                 ("FCP", "First Contentful Paint"), ("TTFB", "Time To First Byte: server + network")]):
        p.append(stat(f"{n} good", good_ratio(n), i * 4, 5, w=4, unit="percentunit", decimals=0, desc=th,
                      thresholds=[{"color": "red", "value": None}, {"color": "orange", "value": 0.75}, {"color": "green", "value": 0.9}]))
    p.append(stat("Page views (range)", 'sum(increase(web_span_calls_total{span_name="documentLoad"}[$__range]))', 20, 5, w=4))
    p.append(timeseries("Vital samples by rating", 'sum by (web_vital_name, web_vital_rating) (rate(web_span_calls_total{web_vital_name!=""}[$__rate_interval]))', 0, 9, 12, unit="ops", stack=True))
    p.append(timeseries("Poor samples by vital", 'sum by (web_vital_name) (increase(web_span_calls_total{web_vital_name!="", web_vital_rating="poor"}[$__interval]))', 12, 9, 12, stack=True,
                        desc="A burst here after a deploy points at a frontend regression. Click through to the traces below."))
    p.append(row("Browser-observed request latency (what users actually wait for)", 17))
    p.append(timeseries("Fetch latency percentiles (browser view)", [
        target('histogram_quantile(0.5, sum by (le) (rate(web_span_duration_milliseconds_bucket{span_name=~"GET|POST|PUT"}[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(web_span_duration_milliseconds_bucket{span_name=~"GET|POST|PUT"}[$__rate_interval])))', "p95", "B"),
        target('histogram_quantile(0.99, sum by (le) (rate(web_span_duration_milliseconds_bucket{span_name=~"GET|POST|PUT"}[$__rate_interval])))', "p99", "C")], 0, 18, 12, unit="ms",
        desc="Includes network, ingress and the BFF. Compare with the gateway's server-side latency to see how much time is spent outside our services."))
    p.append(timeseries("Browser requests by status (from spans)", 'sum by (status_code) (rate(web_span_calls_total{span_name=~"GET|POST|PUT"}[$__rate_interval]))', 12, 18, 12, unit="ops"))
    p.append(timeseries("Page load time percentiles", [
        target('histogram_quantile(0.5, sum by (le) (rate(web_span_duration_milliseconds_bucket{span_name="documentLoad"}[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(web_span_duration_milliseconds_bucket{span_name="documentLoad"}[$__rate_interval])))', "p95", "B")], 0, 26, 12, unit="ms"))
    p.append(timeseries("JavaScript errors", 'sum(rate(web_span_calls_total{span_name=~"js-error.*"}[$__rate_interval])) or vector(0)', 12, 26, 12, unit="ops",
                        desc="Unhandled errors, rejected promises and React render errors."))
    p.append(row("Drill into individual sessions", 34))
    p.append(traces_table("Poor vitals (Tempo)", '{ resource.service.name = "web-browser" && span.web_vital.rating = "poor" }', 0, 35, 12, 9))
    p.append(traces_table("Browser JS errors (Tempo)", '{ resource.service.name = "web-browser" && name =~ "js-error.*" }', 12, 35, 12, 9))
    return dashboard("crevane-web", "Crevane / Frontend Web Vitals", p, [], ["frontend", "rum"], time_from="now-6h", desc="Real-user experience: Core Web Vitals, browser-side latency and JS errors.")
