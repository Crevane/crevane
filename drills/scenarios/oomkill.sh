TITLE="Memory limit too low (OOMKilled)"
SYMPTOM="Right after a deploy, requests that need the accounts service fail or time out; its pods keep restarting."
INJECT_DESC="accounts memory limit is cut to 9Mi, below its working set."
SIGNALS="kube_pod_container_status_last_terminated_reason{reason=\"OOMKilled\"} and restart counter climb; CrashLoopBackOff; container memory sits at the limit just before each kill; the pods pass readiness at idle, so the rollout completes and REPLACES the healthy pods before the first real request kills them: a full outage of that dependency, not a degradation."
FIND="kubectl get pods (restarts), kubectl describe pod (Last State: OOMKilled), K8s USE dashboard memory vs limit."
ROOT_CAUSE="Limit below actual working set. Always size limits from observed p99 memory plus headroom."
MITIGATION="Roll back or raise the limit; add a memory-vs-limit alert so you see 85% before 100%; make readiness exercise a real code path, and use canary/progressive delivery so a bad limit hits 10% of pods, not all."
RUNBOOK="docs/runbooks/gateway-availability.md"
inject() { kubectl -n $NS set resources deploy/accounts -c app --requests=memory=8Mi --limits=memory=9Mi >/dev/null; }
fix()    { kubectl -n $NS set resources deploy/accounts -c app --requests=memory=64Mi --limits=memory=128Mi >/dev/null; }
