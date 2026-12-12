#!/usr/bin/env bash
# Start a port-forward in the background and wait until it answers. Usage: scripts/pf.sh <ns> <svc> <local>:<remote> [health-path]
# Stale forwards (bound to a replaced pod) are the #1 cause of confusing curl failures after a rollout, so we always restart.
set -euo pipefail
ns=$1; svc=$2; ports=$3; path=${4:-/healthz}; local_port=${ports%%:*}
for pid in $(lsof -ti tcp:"$local_port" -sTCP:LISTEN 2>/dev/null || true); do kill "$pid"; done
kubectl -n "$ns" port-forward "svc/$svc" "$ports" >"/tmp/pf-$svc.log" 2>&1 &
for _ in $(seq 1 30); do
  if curl -s -o /dev/null --max-time 2 "http://localhost:$local_port$path"; then echo "ready: $svc -> localhost:$local_port"; exit 0; fi
  sleep 1
done
echo "port-forward to $svc did not become ready"; cat "/tmp/pf-$svc.log"; exit 1
