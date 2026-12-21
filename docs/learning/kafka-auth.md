# Kafka authentication: TLS and AWS IAM

Locally the clients talk plaintext to Redpanda. Amazon MSK in this repo accepts only TLS with IAM auth. One variable selects the mode, so the same image runs in both places.

| `KAFKA_SECURITY` | Transport | Authentication | Used for |
|---|---|---|---|
| `plaintext` (default) | none | none | local Redpanda |
| `tls` | TLS | none | brokers behind a private CA, and the test below |
| `iam` | TLS | SASL, AWS IAM | MSK (port 9098) |

Extra settings: `AWS_REGION` (required for `iam`) and `KAFKA_TLS_CA_FILE` (PEM bundle added to the system roots, for private CAs).

## How IAM auth works

There is no password. The client proves who it is with a signed request:

1. The pod has a Kubernetes service account annotated with an IAM role (IRSA). EKS projects a short-lived web identity token into the pod.
2. The AWS SDK exchanges that token with STS for temporary credentials and refreshes them before they expire.
3. On each new broker connection the client builds a SigV4-signed `kafka-cluster:Connect` request and sends it in the SASL handshake. The broker asks IAM to verify it and checks the role's policy for each later action.

Go uses franz-go's `AWS_MSK_IAM` mechanism. Python uses SASL/OAUTHBEARER: the "token" is the same kind of signed URL, produced by `aws-msk-iam-sasl-signer-python`, and aiokafka asks the provider for a fresh one whenever it needs it.

## What the policy has to allow

| Action | Resource | Why |
|---|---|---|
| `Connect`, `DescribeCluster` | cluster | open a connection, fetch metadata |
| `WriteDataIdempotently` | cluster | idempotent producers (franz-go's default, and `enable_idempotence=True` in the scorer). Without it the producer fails even though `WriteData` is granted |
| `DescribeTopic`, `ReadData`, `WriteData` | the four CRM topics | produce and consume |
| `DescribeGroup`, `AlterGroup` | consumer groups | join a group, commit offsets |

Topics are not created by the applications. MSK has `auto.create.topics.enable=false`, same as the local setup, so a typo fails loudly.

## What was proven, and what was not

| Claim | Evidence |
|---|---|
| Plaintext still works locally | the whole stack runs unchanged; no option is added when the variable is unset |
| Go produces and consumes over TLS | `make kafka-tls-test` against a throwaway TLS Redpanda with a self-signed certificate |
| Python produces and consumes over TLS | same run |
| A wrong CA, or plaintext against a TLS port, is rejected | the same run and a manual check |
| IAM requests are signed from the provider's credentials, and credential errors surface | Go unit tests; Python signs a real token from env credentials |
| The IAM policy is syntactically valid and least-privilege | `terraform validate`, checkov |
| **A real MSK accepts the handshake** | **not tested.** Only MSK implements IAM auth, and nothing was applied |

If the first connection fails on AWS, check in this order: the security group allows 9098 from the nodes, the role annotation matches the service account, the policy ARNs use the real cluster UUID, and `AWS_REGION` is set.

## Interview angles

- **Why IAM rather than SCRAM or mTLS?** No secret to store or rotate, access follows the same IAM roles and audit trail as everything else, and per-topic permissions are written as normal policies.
- **What breaks when credentials expire?** Each new connection is signed with whatever credentials the SDK holds at that moment, and the SDK refreshes them before expiry. If the IRSA setup is broken, expect connect errors at pod start or whenever a connection is re-established (for example after a broker restart), rather than a slow decay. This is reasoning from how the signing works, not something observed on MSK.
- **How would you notice an auth failure?** Publishing stops while the broker looks healthy. `crevane.outbox.publish_failures` increases and `crevane.outbox.pending` grows on the producer side; `crevane.consumer.lag` grows on the consumer side. The Kafka lag drill exercises the consumer half of that picture.
- **Why can the producer be idempotent but still fail?** Idempotence is a separate permission on MSK (`WriteDataIdempotently`). That mismatch is easy to miss in review because the policy looks complete.

## Run it

```bash
make kafka-tls-test        # Go and Python over real TLS; creates and deletes the `scratch` namespace
```

Code: `internal/platform/kafka/security.go`, `ai/src/crevane_ai/common/kafka_security.py`. Cloud wiring: `deploy/helm/values/aws/`, `infra/terraform/modules/irsa`.
