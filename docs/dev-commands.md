# Command reference

Everything the old README listed per phase, in one place. Run `make help`-style discovery with `grep '##' Makefile`.

## Observability platform
    make obs-repos && make obs-up      # kube-prometheus-stack, Tempo, Loki, two OTel collector tiers
    make grafana                       # http://localhost:3000  admin/admin (local only)

## Services
    make data-up && make secrets       # Postgres, Redis, Redpanda (+exporters), local secrets
    make svc-build svc-load svc-up     # build with podman, load into kind, helm install
    make gw-forward                    # http://localhost:18080
    make seed-demo                     # realistic demo data through the public API
    make test                          # go vet + go test -race

## Async layer
    kubectl apply -f deploy/data/redpanda.yaml   # `make data-up` already does this
    # accounts and pipeline publish through the outbox; worker and ai-scorer consume

## AI layer
    make ai-secrets ai-data            # pgvector Postgres + LiteLLM (mock model by default)
    make ai-build ai-load ai-up        # Python image, then mock-llm, orchestrator, scorer
    make llm-real                      # optional: real Claude Haiku (export ANTHROPIC_API_KEY first)
    make llm-mock                      # back to the free mock

## Frontend and ingress
    make ingress-up                    # ingress-nginx with OTel + the /otlp browser-telemetry route
    make web-build web-load web-up
    make web-forward                   # http://localhost:8080
    make web-test                      # typecheck + lint + vitest
    make vm-clock-sync                 # local only: podman VM clock drifts when the Mac sleeps

## Dashboards, SLOs, alerting
    make dashboards-up                 # render dashboards-as-code and load them into Grafana
    make slo-up alertsink-up           # Pyrra + 9 SLOs, local alert webhook
    make obs-forward && make dash-check
    make slo-ui                        # http://localhost:9099

## Reliability
    make load-smoke | load-test | load-spike | load-soak | load-ai
    make netpol-apply netpol-verify    # zero-trust NetworkPolicies and a 13-probe allow/deny proof
    make drill-list | drill | drill-reveal | drill-run S=<name> | drill-fix

## Using a differently named kind cluster
    make svc-load KIND_CLUSTER=my-cluster

## GitOps (Argo CD) and delivery
    make argocd-up argocd-apps        # install Argo CD, then hand it the root app (it deploys every service from Git)
    make argocd-status                # Synced / Healthy per Application
    make argocd-ui                    # http://localhost:8081
    # private GHCR packages need a pull secret in both namespaces:
    kubectl create secret docker-registry ghcr-pull -n crevane --docker-server=ghcr.io --docker-username=<user> --docker-password="$GHCR_PULL_TOKEN"
    kubectl create secret docker-registry ghcr-pull -n observability --docker-server=ghcr.io --docker-username=<user> --docker-password="$GHCR_PULL_TOKEN"
    scripts/pin-digests.py <version> image-digests.txt deploy/helm/values/release/v<version>

## Interview kit
    make interview                       # 10 random questions with model answers
    make interview ARGS="-n 5 -s E"      # 5 questions from one section (SLOs and alerting)
    make interview-check                 # run every query in the cheat sheet against the live backends
