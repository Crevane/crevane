from lib import *


def build():
    p = []
    p.append(row("Postgres", 0))
    p.append(stat("Connections", 'sum(pg_stat_activity_count)', 0, 1, desc="Server-side connections across all databases (limit is max_connections=100)."))
    p.append(stat("Cache hit ratio", 'sum(pg_stat_database_blks_hit) / (sum(pg_stat_database_blks_hit) + sum(pg_stat_database_blks_read))', 4, 1, unit="percentunit", decimals=2,
                  thresholds=[{"color": "red", "value": None}, {"color": "orange", "value": 0.9}, {"color": "green", "value": 0.97}], desc="Below ~97% the working set no longer fits in memory."))
    p.append(stat("Deadlocks (1h)", 'sum(increase(pg_stat_database_deadlocks[1h]))', 8, 1, thresholds=[{"color": "green", "value": None}, {"color": "red", "value": 1}]))
    p.append(stat("Transactions/s", 'sum(rate(pg_stat_database_xact_commit[$__rate_interval])) + sum(rate(pg_stat_database_xact_rollback[$__rate_interval]))', 12, 1, unit="ops"))
    p.append(stat("Rollback ratio", 'sum(rate(pg_stat_database_xact_rollback[$__rate_interval])) / (sum(rate(pg_stat_database_xact_commit[$__rate_interval])) + sum(rate(pg_stat_database_xact_rollback[$__rate_interval])))', 16, 1, unit="percentunit", decimals=2,
                  thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.02}, {"color": "red", "value": 0.1}]))
    p.append(stat("Oldest xact (s)", 'max(pg_stat_activity_max_tx_duration)', 20, 1, unit="s", thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 30}, {"color": "red", "value": 300}],
                  desc="A long-open transaction blocks vacuum and holds locks."))
    p.append(timeseries("Connections by database", 'sum by (datname) (pg_stat_activity_count)', 0, 5, 8, stack=True))
    p.append(timeseries("Row operations", [target('sum(rate(pg_stat_database_tup_returned[$__rate_interval]))', "returned", "A"), target('sum(rate(pg_stat_database_tup_inserted[$__rate_interval]))', "inserted", "B"),
                                           target('sum(rate(pg_stat_database_tup_updated[$__rate_interval]))', "updated", "C"), target('sum(rate(pg_stat_database_tup_deleted[$__rate_interval]))', "deleted", "D")], 8, 5, 8, unit="ops"))
    p.append(timeseries("App connection pools (acquired / max)", [target('sum by (job) (pgxpool_acquired_connections)', "{{job}} in use", "A"), target('max by (job) (pgxpool_max_connections)', "{{job}} max", "B")], 16, 5, 8))
    p.append(timeseries("Pool wait time (s per s)", 'sum by (job) (rate(pgxpool_empty_acquire_wait_time_nanoseconds_total[$__rate_interval])) / 1e9', 0, 13, 12, unit="s",
                        desc="The leading indicator of connection-pool exhaustion."))
    p.append(timeseries("Query span duration p95 by service (traces)", 'histogram_quantile(0.95, sum by (le, client) (rate(traces_service_graph_request_client_seconds_bucket{server="postgres.crevane"}[$__rate_interval])))', 12, 13, 12, unit="s",
                        desc="From Tempo service graphs: how long each service's calls to Postgres take."))
    p.append(row("Redis", 21))
    p.append(stat("Hit ratio (cache)", 'sum(rate(crevane_cache_requests_total{result="hit"}[$__rate_interval])) / sum(rate(crevane_cache_requests_total{result=~"hit|miss"}[$__rate_interval]))', 0, 22, unit="percentunit", decimals=1,
                  thresholds=[{"color": "red", "value": None}, {"color": "orange", "value": 0.5}, {"color": "green", "value": 0.8}]))
    p.append(stat("Memory used", 'redis_memory_used_bytes', 4, 22, unit="bytes"))
    p.append(stat("Memory vs maxmemory", 'redis_memory_used_bytes / redis_memory_max_bytes', 8, 22, unit="percentunit", decimals=0, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 0.8}, {"color": "red", "value": 0.95}]))
    p.append(stat("Evicted keys (1h)", 'increase(redis_evicted_keys_total[1h])', 12, 22, thresholds=[{"color": "green", "value": None}, {"color": "orange", "value": 1}]))
    p.append(stat("Clients", 'redis_connected_clients', 16, 22))
    p.append(stat("Ops/s", 'rate(redis_commands_processed_total[$__rate_interval])', 20, 22, unit="ops"))
    p.append(timeseries("Cache lookups by result", 'sum by (result) (rate(crevane_cache_requests_total[$__rate_interval]))', 0, 26, 8, stack=True, unit="ops",
                        desc="hit / miss / error. 'error' means Redis failed and we degraded to the database."))
    p.append(timeseries("Rate-limit decisions", 'sum by (result) (rate(crevane_ratelimit_decisions_total[$__rate_interval]))', 8, 26, 8, unit="ops",
                        desc="allowed / limited / error_fail_open."))
    p.append(timeseries("Redis memory and evictions", [target('redis_memory_used_bytes', "used", "A"), target('rate(redis_evicted_keys_total[$__rate_interval]) * 1e6', "evictions (scaled)", "B")], 16, 26, 8, unit="bytes"))
    return dashboard("crevane-data", "Crevane / Postgres & Redis", p, [], ["postgres", "redis"], desc="Database and cache health, including client-side pool saturation.")
