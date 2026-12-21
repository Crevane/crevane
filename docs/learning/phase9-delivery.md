# Phase 9: delivery (CI, supply chain, GitOps, infrastructure as code)

Goal: get from "it runs on my laptop" to "it is built, scanned, signed, published and deployed from Git, and the cloud environment is described as code". Everything below was run for real except the AWS part, which is validated but not applied.

## 1. CI as a set of gates

Nine jobs run on every pull request (the image job is a matrix of 8, so 16 checks in all). The first four gate correctness; the rest gate what you ship.

| Job | Fails when |
|---|---|
| Go, Python, Web | tests, vet, race detector, typecheck or lint fail |
| Generated files | `deploy/dashboards/generated` or the architecture SVGs are out of date with their Python sources |
| Kubernetes manifests | `helm lint` fails, or **kubeconform** finds an object that is invalid against the Kubernetes or CRD schemas |
| Workflow lint | actionlint (which also runs shellcheck on `run:` steps) finds a problem |
| Security scan | Trivy finds a fixable HIGH/CRITICAL vulnerability, a secret or a misconfiguration |
| Terraform | `fmt`, `validate`, tflint (AWS ruleset) or checkov fail |
| Images | an image does not build, or has a fixable HIGH/CRITICAL CVE. A CycloneDX SBOM is attached |

**A gate you have never seen fail proves nothing.** Each one was run both ways: a deliberately bad manifest made kubeconform and Trivy fail, and an unignored finding made Trivy exit 1.

What the new scanners found in code that had been "fine":

- **The web image carried 22 HIGH findings**, all in `tar` bundled inside **npm**. The server only runs `node`, so npm was removed from the runtime image. Less surface, and the image still serves `/healthz`.
- **The AI image had fixable CVEs in libc, openssl and zstd.** The base tag lags upstream patches; the Dockerfile now applies OS updates.
- **The data tier and LiteLLM run with a writable root filesystem** (KSV-0014). That is accepted, not fixed, and recorded in `.trivyignore.yaml` with the reason. An exception without a reason is just a hidden bug.

Two lessons from the CI's own failures:

- A new job was **not a required check**, so a red kubeconform run merged anyway (PR 27). Branch protection only enforces what you list. The ruleset now requires every job that gates correctness.
- The first kubeconform step listed directories by hand, so a new folder was silently skipped. It now scans all of `deploy/` and excludes by pattern, so coverage grows without editing the job (69 to 100 resources).

## 2. Publishing images

A `v*` tag builds the 8 images, scans each, pushes to GHCR, attests build provenance and records the **digest** of every image in `image-digests.txt` on the release.

- **Tags are labels; digests are identities.** A tag can be moved to different bytes. Deploys reference `image@sha256:...`, so what CI scanned is exactly what runs. The Helm chart accepts `image.digest`, which wins over the tag.
- `scripts/pin-digests.py` turns a release's digests into one values file per service, and refuses to write a partial set.

The first real tag exposed two bugs that no dry run could:

1. **The digest file was not attached to the release.** The job inherited `contents: read`, and an `|| echo` fallback hid the denied upload. Least privilege cuts both ways: grant the one job the one permission it needs, and never swallow a failure.
2. **The images were amd64 only, and the cluster is arm64.** containerd reported `no match for platform in manifest`. Releases are now multi-arch. The Go build cross-compiles natively (`--platform=$BUILDPLATFORM`) instead of running the toolchain under QEMU.

The lesson: a dry run proves the build and the scan; it cannot prove the push, the attestation or the platform. Cut a real tag early, on a throwaway version.

## 3. GitOps with Argo CD

```
Git (main)  ──watches──▶  root Application  ──creates──▶  10 service Applications  ──render Helm──▶  cluster
```

- **App of apps.** One hand-applied object (`root`) creates every service Application from `deploy/argocd/apps`. Adding a service is a pull request.
- **AppProject as a blast-radius limit.** It names the one repo and the namespaces Argo may touch, and forbids cluster-scoped resources. The first sync of `alertsink` failed with `InvalidSpecError` because it lives in `observability`, which the project did not allow. The guard worked; the config was incomplete.
- **Sync waves** start backends before the gateway and web.
- **Resources:** a slim install (Dex and notifications off) uses about 270 MiB, which matters on an 8 GiB laptop VM.

Proven on the live cluster, not assumed:

| Test | Result |
|---|---|
| Change an env var on the gateway with `kubectl set env` | **Reverted by Argo in about 8 seconds** (self-heal) |
| Remove the PDB from the Application's desired state | The PDB was **deleted** (prune), then restored when the change was undone |
| Check running pods | All 15 pods of the 10 services run `ghcr.io/crevane/...@sha256:...`, pulled with a private-registry secret |
| Use the app | Login, the pipeline summary and the AI copilot work on the GitOps-deployed images |

Why `replicas` is ignored in the diff: the HPA owns it. Without that, Argo and the HPA fight forever.

## 4. Terraform for AWS

`infra/terraform` describes a sandbox: VPC, EKS on Graviton, RDS, MSK, ECR and least-privilege IAM. **It was validated and scanned, never planned or applied.** `plan` needs real credentials because it reads the caller identity and the availability zones.

What the tools caught:

- `validate` found a wrong module output name (`iam_role_arn` instead of `arn`).
- The EKS and RDS version defaults were checked against AWS docs, and the EKS default was **wrong**: 1.33 is no longer on standard support.
- Trivy flagged MSK as unencrypted at rest. It now uses a customer-managed key.
- checkov raised 19 findings. Real ones were fixed (customer-managed keys for ECR and logs). The rest are listed with a reason in `.checkov.yaml`, so anything new fails the build.

Security decisions worth being able to explain:

- **No secrets in state.** RDS generates the master password in Secrets Manager.
- **No static AWS keys.** Pods use **IRSA**; GitHub Actions uses **OIDC**, and the trust policy only allows `repo:Crevane/crevane:ref:refs/tags/v*`, so forks and branches cannot assume the role.
- **IMDSv2 with hop limit 1**, so a compromised pod cannot read the node's credentials.
- **The API endpoint is closed by default.**

A gap found while writing the swap guide: MSK accepts TLS with IAM auth only, and the Go and Python Kafka clients spoke plaintext. A comment in the module claimed "no code change"; it was wrong and has been corrected. The clients now support `KAFKA_SECURITY=iam` (see [Kafka authentication](kafka-auth.md)). See [aws-swap.md](../aws-swap.md) for the remaining gaps.

## 5. Interview material

- **Tag vs digest.** Why pin by digest? What does a provenance attestation prove and what does it not?
- **Why must a required check be listed?** What happened to PR 27?
- **GitOps drift.** What is the difference between self-heal and prune? Why ignore `spec.replicas` with an HPA?
- **IRSA vs static keys vs node role.** Why does a hop limit of 1 on IMDS matter?
- **Terraform without credentials.** What can you prove with `validate`, tflint and checkov, and what only `plan` and `apply` can prove?
- **What would you do next?** ElastiCache, ingress and TLS, a real MSK handshake, and real alert routing, in that order.

## Commands

```sh
kubectl -n argocd get applications          # Synced / Healthy per service
scripts/pin-digests.py <ver> image-digests.txt deploy/helm/values/release/v<ver>
cd infra/terraform && terraform fmt -recursive -check && checkov --config-file .checkov.yaml -d .
```
