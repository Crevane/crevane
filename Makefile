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
