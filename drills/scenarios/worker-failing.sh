TITLE="Async consumer failing (retries and DLQ)"
SYMPTOM="Users see CRM writes succeed, but follow-up effects (activity feed / notifications) are missing or late."
INJECT_DESC="70% of the worker's notify step fails with 500. Only new-lead events notify; the runner generates a steady trickle of leads for this."
SIGNALS="Gateway/pipeline availability is GREEN (the failure is asynchronous!). Kafka dashboard: retries and dead-letter counts rise, event-processing-success SLO burns, event freshness degrades. Worker logs show retry attempts with the same trace_id as the original HTTP request."
FIND="Kafka dashboard first; then follow a trace across the Kafka hop to the worker span with the error."
ROOT_CAUSE="Downstream step of the consumer failing; the outbox + retry + DLQ design is containing it (no data loss)."
MITIGATION="Fix or roll back the failing step; replay the DLQ afterwards; consumers are idempotent so replay is safe."
RUNBOOK="docs/runbooks/event-processing-success.md"
inject() { chaos_all worker '{"path_prefix":"worker/notify","error_rate":0.7}'; }
fix()    { chaos_all worker '{}'; }
