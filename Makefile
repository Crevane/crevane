# Crevane CRM - local developer workflow (kind + podman)
SHELL := /bin/bash
export KIND_EXPERIMENTAL_PROVIDER ?= podman
# Name of your kind cluster (a fresh one from deploy/kind/kind-config.yaml is created as `crevane`).
KIND_CLUSTER ?= kind
OBS_NS := observability
OBS_DIR := deploy/observability

.PHONY: obs-repos obs-up obs-down obs-status grafana prometheus
obs-repos:
	helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
	helm repo add grafana https://grafana.github.io/helm-charts
	helm repo add open-telemetry https://open-telemetry.github.io/opentelemetry-helm-charts
	helm repo update

obs-up: ## Install the full observability platform
	kubectl create ns $(OBS_NS) --dry-run=client -o yaml | kubectl apply -f -
	helm upgrade -i kps prometheus-community/kube-prometheus-stack -n $(OBS_NS) -f $(OBS_DIR)/kube-prometheus-stack.values.yaml --version 96.2.1 --wait --timeout 8m
	helm upgrade -i tempo grafana/tempo -n $(OBS_NS) -f $(OBS_DIR)/tempo.values.yaml --version 1.24.4 --wait
	helm upgrade -i loki grafana/loki -n $(OBS_NS) -f $(OBS_DIR)/loki.values.yaml --version 7.7.0 --wait
	helm upgrade -i otel-gateway open-telemetry/opentelemetry-collector -n $(OBS_NS) -f $(OBS_DIR)/otel-gateway.values.yaml --version 0.184.3 --wait
	helm upgrade -i otel-agent open-telemetry/opentelemetry-collector -n $(OBS_NS) -f $(OBS_DIR)/otel-agent.values.yaml --version 0.184.3 --wait

obs-down:
	-helm uninstall otel-agent otel-gateway loki tempo kps -n $(OBS_NS)

obs-status:
	kubectl get pods -n $(OBS_NS)

grafana: ## http://localhost:3000 (admin/admin)
	kubectl -n $(OBS_NS) port-forward svc/kps-grafana 3000:80

prometheus: ## http://localhost:9090
	kubectl -n $(OBS_NS) port-forward svc/kps-prometheus 9090:9090

# ---- Go services (Phase 2) ----
SERVICES := gateway accounts pipeline catalog worker
VERSION ?= 0.2.0
CHART := deploy/helm/crevane-service

.PHONY: test lint build-% load-% deploy-% data-up svc-build svc-load svc-up svc-down gw-forward traffic seed-demo
test:
	go vet ./... && go test ./... -race -count=1

build-%:
	podman build -q --build-arg SERVICE=$* --build-arg VERSION=$(VERSION) -t crevane/$*:$(VERSION) .

load-%: ## Load a locally built image into the kind node
	podman save -o /tmp/crevane-$*.tar localhost/crevane/$*:$(VERSION) && kind load image-archive /tmp/crevane-$*.tar --name $(KIND_CLUSTER) && rm -f /tmp/crevane-$*.tar

deploy-%:
	helm upgrade --install $* $(CHART) -n crevane -f deploy/helm/values/local/$*.yaml

data-up: ## Postgres + Redis + Redpanda (+exporters). Secrets are created by `make secrets`.
	kubectl apply -f deploy/data/postgres.yaml -f deploy/data/redis.yaml -f deploy/data/redpanda.yaml

secrets: ## Local-only secrets (never committed). Idempotent; keeps an existing JWT secret.
	kubectl -n crevane get secret crevane-jwt >/dev/null 2>&1 || kubectl -n crevane create secret generic crevane-jwt --from-literal=secret="$$(openssl rand -hex 32)"
	kubectl -n crevane create secret generic crevane-redis --from-literal=url="redis://redis.crevane:6379/0" --dry-run=client -o yaml | kubectl apply -f -
	for s in $(SERVICES); do kubectl -n crevane create secret generic db-$$s --from-literal=url="postgres://postgres:local-dev-only-change-me@postgres.crevane:5432/$$s?sslmode=disable" --dry-run=client -o yaml | kubectl apply -f -; done

svc-build: ; $(foreach s,$(SERVICES),$(MAKE) build-$(s) &&) true
svc-load:  ; $(foreach s,$(SERVICES),$(MAKE) load-$(s) &&) true
svc-up:    ; $(foreach s,$(SERVICES),$(MAKE) deploy-$(s) &&) true
svc-down:  ; -helm uninstall $(SERVICES) -n crevane

gw-forward: ## http://localhost:18080 -> gateway
	kubectl -n crevane port-forward svc/gateway 18080:80

traffic: ## 60s of synthetic CRM traffic (needs gw-forward)
	scripts/traffic.sh 60

seed-demo: ## Realistic demo data through the public API (needs gw-forward)
	scripts/seed-demo.py

# ---- AI layer (Phase 4) ----
AI_VERSION ?= 0.1.5
AI_SERVICES := mock-llm ai-orchestrator ai-scorer

.PHONY: ai-test ai-build ai-load ai-up ai-data llm-real llm-mock ai-forward
ai-test:
	cd ai && uv run --no-sync pytest -q

ai-build:
	podman build -q -t crevane/ai:$(AI_VERSION) ai

ai-load:
	podman save -o /tmp/crevane-ai.tar localhost/crevane/ai:$(AI_VERSION) && kind load image-archive /tmp/crevane-ai.tar --name $(KIND_CLUSTER) && rm -f /tmp/crevane-ai.tar

ai-data: ## pgvector Postgres + LiteLLM gateway (secrets: see `make ai-secrets`)
	kubectl apply -f deploy/data/postgres-ai.yaml
	kubectl -n crevane create configmap litellm-config --from-file=config.yaml=deploy/ai/litellm-config.yaml --dry-run=client -o yaml | kubectl apply -f -
	sed "s/{{CONFIG_SHA}}/$$(shasum deploy/ai/litellm-config.yaml | cut -c1-12)/" deploy/ai/litellm.yaml | kubectl apply -f -

ai-secrets: ## Local secrets for the AI layer. Idempotent; never overwrites an existing master key.
	kubectl -n crevane get secret litellm-secrets >/dev/null 2>&1 || kubectl -n crevane create secret generic litellm-secrets \
	  --from-literal=master-key="sk-$$(openssl rand -hex 24)" \
	  --from-literal=database-url="postgresql://postgres:local-dev-only-change-me@postgres-ai.crevane:5432/litellm?sslmode=disable"
	kubectl -n crevane create secret generic db-ai --from-literal=url="postgresql://postgres:local-dev-only-change-me@postgres-ai.crevane:5432/ai?sslmode=disable" --dry-run=client -o yaml | kubectl apply -f -

ai-up:
	$(foreach s,$(AI_SERVICES),helm upgrade --install $(s) $(CHART) -n crevane -f deploy/helm/values/local/$(s).yaml --set image.tag=$(AI_VERSION) &&) true

llm-real: ## Switch agents to real Claude Haiku via LiteLLM. Needs ANTHROPIC_API_KEY exported in YOUR shell (never stored in git).
	@test -n "$$ANTHROPIC_API_KEY" || (echo "export ANTHROPIC_API_KEY first"; exit 1)
	kubectl -n crevane create secret generic llm-keys --from-literal=anthropic="$$ANTHROPIC_API_KEY" --dry-run=client -o yaml | kubectl apply -f -
	kubectl -n crevane rollout restart deploy/litellm
	helm upgrade --install ai-orchestrator $(CHART) -n crevane -f deploy/helm/values/local/ai-orchestrator.yaml --set image.tag=$(AI_VERSION) --set env.LLM_MODEL=real-fast
	helm upgrade --install ai-scorer $(CHART) -n crevane -f deploy/helm/values/local/ai-scorer.yaml --set image.tag=$(AI_VERSION) --set env.LLM_MODEL=real-fast

llm-mock: ## Back to the free mock model (default)
	helm upgrade --install ai-orchestrator $(CHART) -n crevane -f deploy/helm/values/local/ai-orchestrator.yaml --set image.tag=$(AI_VERSION)
	helm upgrade --install ai-scorer $(CHART) -n crevane -f deploy/helm/values/local/ai-scorer.yaml --set image.tag=$(AI_VERSION)

# ---- Frontend + ingress (Phase 5) ----
WEB_VERSION ?= 0.1.3
.PHONY: web-test web-build web-load web-up web-forward ingress-up
web-test:
	cd web && npx tsc --noEmit && npx eslint src && npx vitest run

web-build:
	podman build -q --build-arg APP_VERSION=$(WEB_VERSION) -t crevane/web:$(WEB_VERSION) web

web-load:
	podman save -o /tmp/crevane-web.tar localhost/crevane/web:$(WEB_VERSION) && kind load image-archive /tmp/crevane-web.tar --name $(KIND_CLUSTER) && rm -f /tmp/crevane-web.tar

web-up:
	helm upgrade --install web $(CHART) -n crevane -f deploy/helm/values/local/web.yaml --set image.tag=$(WEB_VERSION)

ingress-up: ## ingress-nginx (with OTel tracing) + the browser telemetry route
	helm upgrade --install ingress-nginx ingress-nginx/ingress-nginx -n ingress-nginx --create-namespace --version 4.15.1 -f deploy/observability/ingress-nginx.values.yaml --wait
	kubectl apply -f deploy/observability/otlp-ingress.yaml

web-forward: ## http://localhost:8080 -> ingress. (A fresh cluster created with deploy/kind/kind-config.yaml maps 8080 natively.)
	kubectl -n ingress-nginx port-forward svc/ingress-nginx-controller 8080:80

.PHONY: vm-clock-sync
vm-clock-sync: ## Local only: the podman VM clock drifts while the Mac sleeps, skewing browser-vs-server span times. Resync to the Mac.
	podman machine ssh "sudo -n date -u -s @$$(date -u +%s) >/dev/null && date -u +%FT%TZ"

# ---- Dashboards, SLOs, alerting (Phases 6-7) ----
.PHONY: dashboards dashboards-up dash-check slo-up slo-ui alertsink-up obs-forward
dashboards: ## Render Grafana dashboards from Python into deploy/dashboards/generated
	python3 deploy/dashboards/src/build.py

dashboards-up: dashboards ## Apply them (Grafana's sidecar loads ConfigMaps labelled grafana_dashboard=1)
	kubectl apply -f deploy/dashboards/generated/

dash-check: ## Execute every panel query against Prometheus/Loki/Tempo. Needs `make obs-forward`
	python3 scripts/check-dashboard.py crevane-red service=gateway
	python3 scripts/check-dashboard.py crevane-k8s-use namespace=crevane
	python3 scripts/check-dashboard.py crevane-kafka group=worker-activity
	python3 scripts/check-dashboard.py crevane-data
	python3 scripts/check-dashboard.py crevane-llm 'model=.*'
	python3 scripts/check-dashboard.py crevane-web
	python3 scripts/check-dashboard.py crevane-slo

slo-up: ## Pyrra (controller + UI) and the SLO objects. Alertmanager routing is part of `make obs-up`.
	kubectl apply --server-side -f deploy/slo/00-crd.yaml
	kubectl apply -f deploy/slo/10-pyrra.yaml -f deploy/slo/20-slos.yaml

slo-ui: ## Pyrra UI with per-SLO error-budget graphs: http://localhost:9099
	kubectl -n observability port-forward svc/pyrra-api 9099:9099

alertsink-up: ## Local Alertmanager webhook receiver
	podman build -q --build-arg SERVICE=alertsink --build-arg VERSION=0.1.0 -t crevane/alertsink:0.1.0 .
	podman save -o /tmp/crevane-alertsink.tar localhost/crevane/alertsink:0.1.0 && kind load image-archive /tmp/crevane-alertsink.tar --name $(KIND_CLUSTER) && rm -f /tmp/crevane-alertsink.tar
	helm upgrade --install alertsink $(CHART) -n observability -f deploy/helm/values/local/alertsink.yaml

obs-forward: ## Prometheus :19090, Loki :13100, Tempo :13200 for dash-check and ad-hoc queries
	scripts/pf.sh observability kps-prometheus 19090:9090 /-/ready
	scripts/pf.sh observability loki 13100:3100 /ready
	scripts/pf.sh observability tempo 13200:3200 /ready

# ---- Reliability ----
.PHONY: interview interview-check
interview: ## Mock interview: random questions from docs/interview (ARGS="-n 5 -s E" to narrow)
	python3 scripts/mock-interview.py $(ARGS)
interview-check: ## Run every query in the interview cheat sheet against the live backends (needs obs port-forwards)
	python3 scripts/check-cheatsheet.py

.PHONY: kafka-tls-test
kafka-tls-test: ## Prove the Go and Python Kafka clients speak TLS to a real broker (scratch namespace, cleaned up)
	./scripts/kafka-tls-test.sh

.PHONY: load-smoke load-test load-spike load-soak load-ai
load-smoke: ## 30s sanity check of the k6 scripts (needs `make gw-forward`)
	k6 run loadtest/smoke.js
load-test: ## 9 min ramp to ~80 rps and hold (watch HPA + RED/USE boards)
	k6 run loadtest/load.js
load-spike: ## 5x spike past the rate limit; 429s are expected, 5xx are not
	k6 run loadtest/spike.js
load-soak: ## 30 min steady load to hunt leaks (override: make load-soak DURATION=2h RPS=40)
	k6 run -e DURATION=$(or $(DURATION),30m) -e RPS=$(or $(RPS),25) loadtest/soak.js
load-ai: ## Copilot load against the MOCK model ($0)
	k6 run loadtest/ai.js
.PHONY: netpol-apply netpol-verify
netpol-apply: ## Zero-trust NetworkPolicies for the crevane namespace
	kubectl apply -f deploy/policies/crevane-netpol.yaml
netpol-verify: ## Prove allowed edges work and forbidden edges are blocked (13 probes)
	scripts/netpol-verify.sh
.PHONY: drill drill-reveal drill-fix drill-list drill-run
drill-list: ## List incident drills
	drills/drill.sh list
drill: ## BLIND drill: inject a random fault and hide which one. Then investigate in Grafana.
	drills/drill.sh start
drill-reveal: ## Reveal what was injected + how to find it, then revert
	drills/drill.sh reveal
drill-run: ## Non-blind: make drill-run S=slow-llm
	drills/drill.sh run $(S)
drill-fix: ## Revert any active drill and stop its background load
	drills/drill.sh fix

# ---- GitOps (Phase 9) ----
.PHONY: argocd-up argocd-apps argocd-ui argocd-status
ARGOCD_CHART_VERSION ?= 10.20.9
argocd-up: ## Slim Argo CD on the cluster (about 270 MiB)
	helm repo add argo https://argoproj.github.io/argo-helm >/dev/null 2>&1 || true
	kubectl create ns argocd --dry-run=client -o yaml | kubectl apply -f -
	helm upgrade --install argocd argo/argo-cd -n argocd --version $(ARGOCD_CHART_VERSION) -f deploy/argocd/install/values.yaml --wait --timeout 6m
argocd-apps: ## Hand Argo CD the project and the root app; it creates one Application per service from Git. Needs the ghcr-pull secret if packages are private
	kubectl apply -f deploy/argocd/project.yaml -f deploy/argocd/root.yaml
argocd-status: ## Sync and health of every Application
	kubectl -n argocd get applications.argoproj.io
argocd-ui: ## http://localhost:8081 (initial admin password: kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d)
	kubectl -n argocd port-forward svc/argocd-server 8081:80

