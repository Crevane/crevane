TITLE="Network policy removed (timeouts, not errors)"
SYMPTOM="Account endpoints hang and time out; everything else works."
INJECT_DESC="The NetworkPolicy that admits traffic to the accounts service is deleted, so default-deny now drops it silently."
SIGNALS="Latency at the CALLER hits its timeout (no fast 'connection refused'); accounts own request metrics fall to ~0 because nothing arrives; gateway/pipeline client spans to accounts time out; retries visible in client retry metric."
FIND="Compare caller-side vs callee-side: callers show errors/timeouts, callee shows zero traffic and is healthy. That asymmetry means the network, not the service."
ROOT_CAUSE="Missing allow rule under default-deny. A DROP looks like a timeout; a REJECT looks like 'connection refused'."
MITIGATION="Re-apply the policy (kubectl apply -f deploy/policies/crevane-netpol.yaml); manage policies via GitOps so deletions are reverted automatically."
RUNBOOK="docs/runbooks/gateway-availability.md"
inject() { kubectl -n $NS delete networkpolicy accounts >/dev/null; }
fix()    { kubectl apply -f "$ROOT/deploy/policies/crevane-netpol.yaml" >/dev/null 2>&1; }
