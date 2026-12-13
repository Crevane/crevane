#!/usr/bin/env bash
# Proves NetworkPolicies work in BOTH directions: required paths still succeed, forbidden paths are blocked.
# Uses ephemeral curl pods labelled like real workloads, so each probe is evaluated exactly as that workload would be.
set -u
NS=crevane; pass=0; fail=0
probe() { # name, source-pod-label(name), target-url, expect(allow|deny)
  local name=$1 src=$2 url=$3 expect=$4 pod="probe-$RANDOM"
  # Compliant with the namespace's PodSecurity "restricted" profile: we test the network, we do not weaken the guardrails.
  if ! kubectl -n $NS apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata: {name: $pod, labels: {app.kubernetes.io/name: $src}}
spec:
  automountServiceAccountToken: false
  terminationGracePeriodSeconds: 0
  securityContext: {runAsNonRoot: true, runAsUser: 65534, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: c
      image: docker.io/curlimages/curl
      command: [sleep, "120"]
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
YAML
  then echo "  ERROR cannot create probe pod"; fail=$((fail+1)); return; fi
  kubectl -n $NS wait --for=condition=ready pod/"$pod" --timeout=90s >/dev/null 2>&1
  local code; code=$(kubectl -n $NS exec "$pod" -- curl -s -o /dev/null -m 4 -w '%{http_code}' "$url" 2>/dev/null); code=${code:-000}
  kubectl -n $NS delete pod "$pod" --now --wait=false >/dev/null 2>&1
  local got=deny; [ "$code" != "000" ] && got=allow
  if [ "$got" = "$expect" ]; then pass=$((pass+1)); printf "  PASS  %-52s %s (http %s)\n" "$name" "$expect" "$code"
  else fail=$((fail+1)); printf "  FAIL  %-52s expected %s, got %s (http %s)\n" "$name" "$expect" "$got" "$code"; fi
}
echo "Allowed edges (must work):"
probe "web -> gateway"                    web      http://gateway/healthz            allow
probe "gateway -> accounts"               gateway  http://accounts/healthz           allow
probe "gateway -> pipeline"               gateway  http://pipeline/healthz           allow
probe "pipeline -> accounts"              pipeline http://accounts/healthz           allow
probe "ai-orchestrator -> gateway"        ai-orchestrator http://gateway/healthz     allow
echo "Forbidden edges (must be blocked):"
probe "web -> accounts (skips gateway)"   web      http://accounts/healthz           deny
probe "web -> pipeline"                   web      http://pipeline/healthz           deny
probe "catalog -> accounts"               catalog  http://accounts/healthz           deny
probe "worker -> pipeline"                worker   http://pipeline/healthz           deny
probe "ai-scorer -> accounts (agent pivot)" ai-scorer http://accounts/healthz         deny
probe "ai-orchestrator -> pipeline (direct)" ai-orchestrator http://pipeline/healthz deny
probe "accounts -> litellm (not an AI caller)" accounts http://litellm:4000/health/liveliness deny
probe "unlabelled pod -> gateway"         intruder http://gateway/healthz            deny
echo "result: $pass passed, $fail failed"; [ $fail -eq 0 ]
