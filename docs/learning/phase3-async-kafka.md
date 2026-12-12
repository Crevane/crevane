# Phase 3: Async, Kafka and the outbox - what to look at

Flow: HTTP request -> service tx (state + outbox row) -> outbox relay -> Redpanda topic -> worker consumer -> activities/notifications.
Topics: crm.accounts, crm.leads, crm.deals (3 partitions, key = aggregate id), crm.dlq.

## One trace across HTTP, DB, Kafka and the consumer
Tempo: `{ name =~ ".*publish.*" }` -> open one. You see
`gateway -> accounts: POST /accounts -> INSERT/COMMIT -> outbox relay -> crm.accounts publish -> worker: crm.accounts receive -> process -> INSERT`.
The trace id is stored in the outbox row (`traceparent` column), which is how it survives the async gap.

## Metrics (Prometheus)
| Question | PromQL |
|---|---|
| Is the consumer keeping up? | `sum by (topic) (crevane_consumer_lag)` |
| How stale is data for users? (freshness SLI) | `histogram_quantile(0.95, sum by (le) (rate(crevane_consumer_event_age_seconds_bucket[5m])))` |
| Is the outbox backing up? | `crevane_outbox_pending`, `histogram_quantile(0.95, sum by (le,job) (rate(crevane_outbox_publish_delay_seconds_bucket[5m])))` |
| Processing results | `sum by (result) (rate(crevane_consumer_records_total[5m]))` (ok / retry_exhausted / permanent) |
| Retries / poison | `rate(crevane_consumer_retries_total[5m])`, `sum by (topic) (crevane_consumer_dead_lettered_total)` |
| Worker saturation | `crevane_consumer_inflight` vs CONSUMER_WORKERS |
| Duplicates skipped (idempotency working) | `crevane_worker_duplicates_total` |
| Broker health | `redpanda_kafka_request_latency_seconds_*`, `redpanda_kafka_under_replicated_replicas` |

## Failure drills you can run now
    kubectl -n crevane port-forward svc/worker 18082:80 &
    # transient dependency failure -> retries with backoff, then DLQ
    curl -XPOST localhost:18082/internal/chaos -d '{"path_prefix":"worker/notify","error_rate":0.7}'
    # slow consumer -> lag builds, then drains after reset
    curl -XPOST localhost:18082/internal/chaos -d '{"path_prefix":"worker/notify","latency_ms":600}'
    curl -XPOST localhost:18082/internal/chaos -d '{}'          # reset
    # poison message -> straight to DLQ, partition not blocked
    echo 'not json' | kubectl -n crevane exec -i redpanda-0 -- rpk topic produce crm.deals -X brokers=redpanda.crevane:9092
    # inspect DLQ with reasons
    kubectl -n crevane exec redpanda-0 -- rpk topic consume crm.dlq -o start --format json -X brokers=redpanda.crevane:9092

## Design choices to be able to explain (interview material)
- Dual-write problem and why the transactional outbox solves it; relay is at-least-once -> consumers are idempotent.
- Idempotency ledger (`processed_events`) in the SAME tx as the effects; duplicates are counted, not errors.
- Key = aggregate id -> per-entity ordering; one goroutine per partition; commit offsets only after the poll batch is done.
- Retry classes: transient (backoff + jitter, bounded) vs permanent (immediate DLQ). DLQ keeps original bytes + reason headers.
- Lag is measured from the group's committed offsets (kadm), not from the consumer's own view, and exported per partition.
- Event age (event time -> processing start) is what users feel; lag alone can hide a stuck-but-empty topic.
- Metric label safety: unknown event types are mapped to "other" so producers can't blow up cardinality.
- Graceful shutdown: stop polling, finish in-flight, commit, then exit (verified: restart mid-stream lost/duplicated nothing).
