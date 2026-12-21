# Changelog

All notable changes are recorded here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- **Kafka TLS and AWS IAM auth** for the Go services (franz-go) and the AI scorer (aiokafka), selected by `KAFKA_SECURITY=plaintext|tls|iam`. Local behaviour is unchanged. TLS is tested against a real broker (`make kafka-tls-test`); IAM signing is unit-tested but has never met a real MSK cluster.
- Chart: optional ServiceAccount (`serviceAccount.*`) for IRSA; `deploy/helm/values/aws/` overlays for the four Kafka services; CI renders and validates them.
- Terraform: the Kafka IAM policy now includes `kafka-cluster:WriteDataIdempotently`, required by the idempotent producers.
- **SRE interview kit** (`docs/interview`): concept notes, 72 questions with answers, 10 incident scenarios built from the drills, query cheat sheets checked against a live cluster (`make interview-check`), a system-design answer and a mock-interview runner (`make interview`).

### Fixed
- The RED dashboard's "Pods up" panel always read 0 because the apps push OTLP and have no `up` series; it now counts Ready pods.
- A TraceQL example in the phase 2 guide that returned no traces.

## [0.3.0] - 2026-12-13

GitOps and infrastructure as code.

### Added
- **Argo CD:** an app-of-apps (`deploy/argocd`) with a restrictive project, sync waves, automated sync with prune and self-heal, and digest-pinned images. Self-heal and prune were exercised on a live cluster. `make argocd-up argocd-apps`.
- **Terraform for AWS** (`infra/terraform`): VPC, EKS on Graviton, RDS PostgreSQL, MSK, ECR and least-privilege IAM (IRSA, GitHub OIDC). Formatted, validated, linted with tflint and scanned with checkov in CI. **Never planned or applied.**
- **Docs:** [AWS swap guide](docs/aws-swap.md) with the known gaps, and the [delivery guide](docs/learning/phase9-delivery.md).
- Dependabot grouping for the OpenTelemetry JS packages and GitHub Actions.

### Fixed
- Argo CD project did not allow the `observability` namespace used by `alertsink`.
- kubeconform no longer fails on the Argo CD Helm values file; the ruleset now requires every CI job that gates correctness.
- MSK module comment claimed services need no code change. They need TLS and IAM auth in their Kafka clients.

### Known limitations
- The services cannot connect to MSK yet (plaintext Kafka clients).
- Redis (ElastiCache), the AI database, ingress and TLS are not in the Terraform.

## [0.2.1] - 2026-12-13

### Fixed
- **Release images are now multi-arch (linux/amd64 and linux/arm64).** v0.2.0 published amd64 only, so a cluster on Apple Silicon could not pull them (`no match for platform in manifest`). Go images are cross-compiled natively instead of running the toolchain under QEMU.
- **Release pipeline:** the digest job now has permission to attach `image-digests.txt` to the release, and no longer hides a failure behind a fallback.

## [0.2.0] - 2026-12-13

Delivery: the project can now be built, scanned, published and deployed from Git.

### Added
- **CI:** helm lint, kubeconform against Kubernetes and CRD schemas (every manifest under `deploy/`), actionlint, a Trivy filesystem scan, a per-image Trivy scan and a CycloneDX SBOM per image.
- **Release pipeline:** a `v*` tag builds the 8 images, scans them, pushes to `ghcr.io/crevane/*`, attests build provenance and attaches `image-digests.txt` to the release.
- **Helm:** `image.digest` pins an image by digest; `scripts/pin-digests.py` turns a release's digests into a values overlay.
- **Repository:** `main` is protected by a ruleset (pull requests, linear history, required checks).

### Fixed
- **web image:** removed npm from the runtime image; it carried 22 HIGH findings in its bundled `tar`.
- **ai image:** apply OS security updates (libc, openssl, zstd).

## [0.1.0] - 2026-12-13

First public release. It is a learning and reference project: it runs on a local kind cluster, and the AWS deployment is not done yet.

### Added
- **Services (Go):** gateway, accounts, pipeline, catalog, worker and alertsink on a shared platform library (telemetry, HTTP server, outbox, Kafka consumer, auth, chaos hooks).
- **Events:** Redpanda with a transactional outbox, idempotent consumers, bounded retries and a dead-letter topic.
- **AI layer (Python):** a LangGraph copilot with guardrails and pgvector RAG, an event-driven lead scorer, LiteLLM as the model gateway, and a free mock model as the default.
- **Web:** Next.js app with a server-side BFF, cookie auth, and browser RUM with Web Vitals.
- **Observability:** two-tier OpenTelemetry Collector with tail sampling, Tempo, Loki, Prometheus, Grafana (7 dashboards as code), Pyrra with 9 SLOs, Alertmanager routing, and a collector self-monitoring alert set.
- **Reliability:** HPA and PodDisruptionBudgets, 19 zero-trust NetworkPolicies with an allow/deny proof script, k6 load scenarios, and 10 incident drills with a blind runner.
- **Docs:** architecture diagrams generated from code (two HLDs, two workflow diagrams), seven learning guides and eleven runbooks.
- **Project:** Apache-2.0 license, contributing guide, code of conduct, security policy, issue forms, CI and Dependabot.

### Known limitations
- Autoscaling is configured, but load on a laptop never made the HPA scale out.
- Local-only settings (demo credentials, chaos endpoints, insecure kubelet TLS) are listed in [SECURITY.md](SECURITY.md).
- AWS deployment (Terraform, GitOps) is planned, not done.

[0.3.0]: https://github.com/Crevane/crevane/releases/tag/v0.3.0
[0.2.1]: https://github.com/Crevane/crevane/releases/tag/v0.2.1
[0.2.0]: https://github.com/Crevane/crevane/releases/tag/v0.2.0
[0.1.0]: https://github.com/Crevane/crevane/releases/tag/v0.1.0
