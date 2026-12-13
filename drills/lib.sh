# Shared helpers for drill scenarios. Sourced, never executed.
NS=crevane
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

# Chaos rules live inside each pod's memory, so a Deployment with N replicas needs the rule applied to every pod.
chaos_all() { # <deployment> <json-rule>
  local d=$1 rule=$2 port=19990 pod
  for pod in $(kubectl -n $NS get pods -l app.kubernetes.io/name="$d" -o name); do
    kubectl -n $NS port-forward "$pod" $port:8080 >/dev/null 2>&1 & local pf=$!
    for _ in $(seq 1 20); do curl -s -o /dev/null -m 1 localhost:$port/healthz && break; sleep 0.5; done
    curl -s -m 5 -X POST localhost:$port/internal/chaos -d "$rule" >/dev/null || echo "WARN: chaos call failed for $pod"
    kill $pf 2>/dev/null; wait $pf 2>/dev/null; sleep 0.3
  done
}

mock_llm() { # <json-faults>  (mock-llm is a single replica)
  local port=19991
  kubectl -n $NS port-forward svc/mock-llm $port:80 >/dev/null 2>&1 & local pf=$!
  for _ in $(seq 1 20); do curl -s -o /dev/null -m 1 localhost:$port/healthz && break; sleep 0.5; done
  curl -s -m 5 -X POST localhost:$port/admin/faults -H 'content-type: application/json' -d "$1" >/dev/null || echo "WARN: mock-llm call failed"
  kill $pf 2>/dev/null; wait $pf 2>/dev/null
}
