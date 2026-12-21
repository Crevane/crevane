# Terraform: Crevane on AWS (sandbox)

Infrastructure for running Crevane on AWS in `ap-south-1`. **This has been validated, linted and security-scanned, but never planned or applied against a real account.** `terraform plan` needs AWS credentials (it reads availability zones and the caller identity), and nothing here has been created.

## What it builds

| Module | Resources | Replaces on kind |
|---|---|---|
| `network` | VPC, 2 AZs, public / private / database subnets, **one** NAT gateway, flow logs | the kind node network |
| `eks` | EKS (v1.35, check the supported versions before applying), managed node group on Graviton (`t4g.large`, arm64), IRSA, KMS-encrypted secrets, control-plane logs, add-ons (CoreDNS, VPC CNI with network policy, kube-proxy, EBS CSI, Pod Identity agent) | kind cluster |
| `rds` | PostgreSQL 17, single AZ, encrypted, IAM auth, generated master password in Secrets Manager, Performance Insights | `postgres` StatefulSet |
| `msk` | Kafka 3.8, one broker per AZ, TLS + IAM auth only, KMS-encrypted, broker logs and Prometheus exporters | Redpanda (services switch with `KAFKA_SECURITY=iam`, see below) |
| `ecr` | 8 repositories, immutable tags, scan on push, KMS encryption, lifecycle policy | GHCR (kept as the release source) |
| `irsa` | Least-privilege roles: Kafka client, External Secrets, Prometheus remote write, and a GitHub Actions role that can push to ECR from release tags only | static credentials (none on kind) |

Redis (rate limits, cache) and the AI Postgres (pgvector) are not in this first version. See *Not covered*.

## Cost (sandbox posture)

Estimates for `ap-south-1`, on-demand, 730 hours a month. **Check the AWS Pricing Calculator for current numbers**; these are order-of-magnitude figures for planning, not quotes.

| Item | Approx. USD / month |
|---|---|
| EKS control plane | 73 |
| 2 x t4g.large nodes | 95 |
| NAT gateway (one) + data processing | 40 to 60 |
| RDS db.t4g.medium single AZ + 20 GB | 60 |
| MSK 2 x kafka.t3.small + 20 GB each | 90 to 110 |
| CloudWatch logs, KMS keys, ECR | 10 to 20 |
| **Total, running 24x7** | **about 370 to 420** |

The two biggest levers: `terraform destroy` when you are not using it, and running for a few hours instead of a month (a four-hour session costs a few dollars). `deletion_protection = false` and `force_delete = true` are set on purpose so a sandbox can be torn down. **Flip them for any real environment.**

## Run it (when you decide to)

```sh
cd infra/terraform/envs/sandbox
terraform init -backend=false           # local state is fine for a throwaway sandbox
terraform plan -var 'cluster_public_access_cidrs=["<your-ip>/32"]'
# review the plan, then, deliberately:
terraform apply -var 'cluster_public_access_cidrs=["<your-ip>/32"]'
$(terraform output -raw configure_kubectl)
```

Before sharing the sandbox with anyone, create the S3 state bucket and enable the commented `backend "s3"` block in `versions.tf`.

## Checks (all run in CI)

```sh
terraform fmt -recursive -check
terraform -chdir=envs/sandbox init -backend=false && terraform -chdir=envs/sandbox validate
tflint --recursive                      # AWS ruleset
checkov --config-file .checkov.yaml -d .
```

`.checkov.yaml` lists every accepted finding with its reason. Anything new fails the build.

## Decisions worth knowing

- **Secrets never touch Terraform.** RDS generates and rotates the master password in Secrets Manager (`manage_master_user_password`). External Secrets copies it into Kubernetes.
- **No static AWS keys anywhere.** Pods use IRSA. GitHub Actions uses OIDC, and the trust policy only allows `repo:Crevane/crevane:ref:refs/tags/v*`, so forks and branches cannot assume the role.
- **API endpoint is closed by default.** `cluster_public_access_cidrs` defaults to empty, so the cluster is private unless you open it to your own IP.
- **Graviton nodes** match the multi-arch images published since v0.2.1 and are cheaper.
- **IMDSv2 only, hop limit 1**, so a compromised pod cannot read the node's credentials.
- **One NAT gateway** is a single point of failure for egress. Production sets `single_nat_gateway = false`.

## Not covered (honest list)

- **Kafka IAM auth is coded but never handshaken with a real MSK.** The clients support it (`KAFKA_SECURITY=iam`) and TLS is proven against a real broker, but only MSK implements IAM auth. Topics are not created by Terraform: MSK has auto-create off, so create `crm.accounts`, `crm.leads`, `crm.deals` and `crm.dlq` before the first deploy. Details in `docs/aws-swap.md`.
- **Redis**: ElastiCache is the natural replacement and is not written yet.
- **AI database**: pgvector needs the `vector` extension on RDS (supported, enable with `CREATE EXTENSION`). A second RDS instance, or a second database on this one, is a follow-up.
- **Observability backends**: the decision between self-hosted Tempo/Loki/Prometheus and managed services (AMP, AMG, CloudWatch, X-Ray) is in `docs/aws-swap.md`. Only the IAM role for Prometheus remote write exists here.
- **Ingress and TLS**: no ALB controller, ACM certificate or Route 53 records yet.
- **Argo CD on EKS** and the External Secrets and ALB controller installs are Kubernetes-side work.
