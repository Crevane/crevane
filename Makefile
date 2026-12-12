# Crevane CRM - local developer workflow (kind + podman)
SHELL := /bin/bash
export KIND_EXPERIMENTAL_PROVIDER ?= podman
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

.PHONY: test lint build-% load-% deploy-% data-up svc-build svc-load svc-up svc-down gw-forward traffic
test:
	go vet ./... && go test ./... -race -count=1

build-%:
	podman build -q --build-arg SERVICE=$* --build-arg VERSION=$(VERSION) -t crevane/$*:$(VERSION) .

load-%: ## Load a locally built image into the kind node
	podman save -o /tmp/crevane-$*.tar localhost/crevane/$*:$(VERSION) && kind load image-archive /tmp/crevane-$*.tar --name kind && rm -f /tmp/crevane-$*.tar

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
