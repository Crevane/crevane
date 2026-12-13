TITLE="Database lock contention and pool exhaustion"
SYMPTOM="Deals/pipeline requests hang, then time out; pipeline pods may flap unready; gateway reports upstream errors."
INJECT_DESC="A session takes an ACCESS EXCLUSIVE lock on the pipeline 'deals' table and sleeps (a forgotten migration/transaction)."
SIGNALS="Pipeline latency p99 saturates at the timeout; pgxpool acquired/idle connections collapse and 'acquire wait' grows; Postgres dashboard shows a lock wait and one long idle-in-transaction/active session; pipeline availability + latency SLOs burn; traces show spans stuck in the DB call."
FIND="Data dashboard: connections and lock waits. Then pg_stat_activity / pg_locks to find the blocker."
ROOT_CAUSE="Long-held exclusive lock blocks all queries on a hot table; pool saturates because every connection is waiting."
MITIGATION="Terminate the blocking backend (pg_terminate_backend), add lock_timeout/statement_timeout and idle_in_transaction_session_timeout, run migrations with lock_timeout."
RUNBOOK="docs/runbooks/pipeline-latency.md"
inject() {
  kubectl -n $NS exec postgres-0 -- psql -U postgres -d pipeline -c "BEGIN; LOCK TABLE deals IN ACCESS EXCLUSIVE MODE; SELECT pg_sleep(3600);" >/dev/null 2>&1 &
  echo $! > "$STATE/dblock.pid"
}
fix() {
  kubectl -n $NS exec postgres-0 -- psql -U postgres -d pipeline -qc "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE '%pg_sleep(3600)%' AND pid <> pg_backend_pid();" >/dev/null 2>&1
  [ -f "$STATE/dblock.pid" ] && kill "$(cat "$STATE/dblock.pid")" 2>/dev/null; rm -f "$STATE/dblock.pid"; true
}
