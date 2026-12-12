from lib import *


def build():
    p = []
    p.append(text("What matters", "**Lag** says how far behind a consumer is; **event age** says how stale users' data is (the SLI). "
                  "A consumer can have zero lag and still be stuck on an empty topic, and a busy consumer can have lag but fresh data: read them together. "
                  "Produced vs consumed rate tells you which side of the queue is the bottleneck.", 0, 0, 24, 3))
    p.append(row("Consumer health: is the async pipeline keeping up?", 3))
    p.append(stat("Total consumer lag", 'sum(crevane_consumer_lag{group=~"$group"})', 0, 4, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 50}, {"color": "red", "value": 500}]))
    p.append(stat("Event age p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_consumer_event_age_seconds_bucket{group=~"$group"}[$__rate_interval])))', 4, 4, unit="s", decimals=2,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 5}, {"color": "red", "value": 30}], desc="Time from event creation to consumption. This is what the user feels."))
    p.append(stat("Dead-lettered (1h)", 'sum(increase(crevane_consumer_dead_lettered_total{group=~"$group"}[1h])) or vector(0)', 8, 4,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}, {"color": "red", "value": 10}]))
    p.append(stat("Outbox backlog", 'sum(crevane_outbox_pending)', 12, 4, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 20}, {"color": "red", "value": 200}],
                  desc="Committed-but-unpublished events. Growing = the relay or broker is down; data is safe in Postgres."))
    p.append(stat("Outbox publish delay p95", 'histogram_quantile(0.95, sum by (le) (rate(crevane_outbox_publish_delay_seconds_bucket[$__rate_interval])))', 16, 4, unit="s", decimals=2))
    p.append(stat("Workers busy", 'sum(crevane_consumer_inflight)', 20, 4, desc="Partitions being processed now. Pinned at the worker count = saturated consumer: scale out."))
    p.append(timeseries("Lag by topic", 'sum by (topic) (crevane_consumer_lag{group=~"$group"})', 0, 8, 8, stack=True))
    p.append(timeseries("Records by result", 'sum by (result) (rate(crevane_consumer_records_total{group=~"$group"}[$__rate_interval]))', 8, 8, 8, unit="ops",
                        desc="ok / retry_exhausted / permanent. Anything but ok deserves a look."))
    p.append(timeseries("Retries and dead-letters", [target('sum(rate(crevane_consumer_retries_total{group=~"$group"}[$__rate_interval])) or vector(0)', "retries/s", "A"),
                                                     target('sum(rate(crevane_consumer_dead_lettered_total{group=~"$group"}[$__rate_interval])) or vector(0)', "DLQ/s", "B")], 16, 8, 8, unit="ops"))
    p.append(timeseries("Handler duration percentiles", [
        target('histogram_quantile(0.5, sum by (le) (rate(crevane_consumer_process_duration_seconds_bucket{group=~"$group"}[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(crevane_consumer_process_duration_seconds_bucket{group=~"$group"}[$__rate_interval])))', "p95", "B"),
        target('histogram_quantile(0.99, sum by (le) (rate(crevane_consumer_process_duration_seconds_bucket{group=~"$group"}[$__rate_interval])))', "p99", "C")], 0, 16, 8, unit="s"))
    p.append(timeseries("Event age percentiles", [
        target('histogram_quantile(0.5, sum by (le) (rate(crevane_consumer_event_age_seconds_bucket{group=~"$group"}[$__rate_interval])))', "p50", "A"),
        target('histogram_quantile(0.95, sum by (le) (rate(crevane_consumer_event_age_seconds_bucket{group=~"$group"}[$__rate_interval])))', "p95", "B")], 8, 16, 8, unit="s"))
    p.append(timeseries("Outbox backlog and publish rate", [target('sum by (job) (crevane_outbox_pending)', "pending {{job}}", "A"),
                                                           target('sum by (job) (rate(crevane_outbox_published_total[$__rate_interval]))', "published/s {{job}}", "B")], 16, 16, 8))
    p.append(row("Broker (Redpanda)", 24))
    p.append(timeseries("Produced vs fetched (records/s)", [target('sum by (redpanda_topic) (rate(redpanda_kafka_records_produced_total{redpanda_topic=~"crm.*"}[$__rate_interval]))', "produced {{redpanda_topic}}", "A"),
                                                          target('sum by (redpanda_topic) (rate(redpanda_kafka_records_fetched_total{redpanda_topic=~"crm.*"}[$__rate_interval]))', "fetched {{redpanda_topic}}", "B")], 0, 25, 12, unit="ops"))
    p.append(timeseries("Request latency by handler (p99)", 'histogram_quantile(0.99, sum by (le, handler) (rate(redpanda_kafka_handler_latency_seconds_bucket[$__rate_interval])))', 12, 25, 12, unit="s"))
    p.append(timeseries("Unavailable partitions", 'sum(redpanda_cluster_unavailable_partitions)', 0, 33, 8, desc="Anything > 0 means data is unreachable."))
    p.append(timeseries("Redpanda CPU busy", 'sum(rate(redpanda_cpu_busy_seconds_total[$__rate_interval]))', 8, 33, 8, unit="percentunit"))
    p.append(traces_table("Slow or failed consumer spans (Tempo)", '{ span.messaging.system = "kafka" && (status = error || duration > 500ms) }', 16, 33, 8, 8))
    v = [var_query("group", 'label_values(crevane_consumer_lag, group)', "Consumer group")]
    return dashboard("crevane-kafka", "Crevane / Kafka & async pipeline", p, v, ["kafka", "async"], desc="Consumer lag, event freshness, outbox, DLQ and broker health.")
