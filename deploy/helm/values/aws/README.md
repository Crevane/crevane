# AWS values overlays

Layered after `../local/<service>.yaml`. Only the four services that talk to Kafka need one today. They switch the Kafka client to TLS + IAM and bind the pod to the `kafka-client` IRSA role from `infra/terraform`.

Placeholders to fill from `terraform output` before use:

| Placeholder | Source |
|---|---|
| `<ACCOUNT_ID>` | `aws sts get-caller-identity` |
| `<MSK_BOOTSTRAP_BROKERS_IAM>` | output `kafka_bootstrap_brokers_iam` |

The image comes from the local file plus the release overlay (`../release/<version>/`, digest-pinned), as the Argo CD Applications do.
