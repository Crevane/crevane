TITLE="Consumer stopped (Kafka lag)"
SYMPTOM="Everything looks healthy synchronously, but derived data (activity feed) stops updating."
INJECT_DESC="worker Deployment scaled to 0."
SIGNALS="Consumer-group lag grows linearly while traffic continues; event-freshness SLO burns; worker target/pods disappear; NO errors anywhere (silence is the symptom)."
FIND="Kafka dashboard: lag slope + 'messages consumed/s' = 0. kubectl get deploy worker."
ROOT_CAUSE="No consumer instances running."
MITIGATION="Restore replicas, find why they went away (deploy, eviction, quota); lag drains by itself because commits are at-least-once and handlers idempotent."
RUNBOOK="docs/runbooks/event-freshness.md"
inject() { kubectl -n $NS scale deploy/worker --replicas=0 >/dev/null; }
fix()    { kubectl -n $NS scale deploy/worker --replicas=1 >/dev/null; }
