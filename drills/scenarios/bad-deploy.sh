TITLE="Bad rollout (image cannot start)"
SYMPTOM="No user-visible impact at all, but a deploy is stuck."
INJECT_DESC="catalog is updated to an image tag that does not exist."
SIGNALS="kube_deployment_status_replicas_unavailable > 0 and observed generation lagging; new pod in ErrImageNeverPull / ImagePullBackOff; old pods keep serving (maxUnavailable: 0), so the SLOs stay green. This is why rollout health needs its OWN alert."
FIND="K8s USE dashboard / kubectl get pods,rs; kubectl describe pod for the events."
ROOT_CAUSE="Wrong image tag. Rolling update with maxUnavailable=0 plus readiness gating protected users."
MITIGATION="kubectl rollout undo (or fix the tag); in CI verify the image exists before deploy; progressive delivery (Argo Rollouts) in the AWS phase."
RUNBOOK="docs/runbooks/gateway-availability.md"
inject() { kubectl -n $NS set image deploy/catalog app=localhost/crevane/catalog:0.9.9-bad >/dev/null; }
fix()    { kubectl -n $NS rollout undo deploy/catalog >/dev/null; }
