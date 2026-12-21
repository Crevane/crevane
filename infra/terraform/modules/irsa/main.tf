# IAM Roles for Service Accounts: a pod gets AWS permissions through its Kubernetes service account, with no static keys.
# EKS signs a token for the service account; AWS STS trusts the cluster's OIDC provider and exchanges it for temporary credentials.
# Each role is bound to ONE namespace and service account and carries only the permissions that workload needs.

data "aws_caller_identity" "current" {}
data "aws_region" "current" {}

locals {
  account_id = data.aws_caller_identity.current.account_id
  region     = data.aws_region.current.region
}

# Workloads that talk to Kafka on MSK with IAM auth: the services that publish or consume events.
module "kafka_client" {
  source  = "terraform-aws-modules/iam/aws//modules/iam-role-for-service-accounts"
  version = "~> 6.0"

  name = "${var.name}-kafka-client"

  oidc_providers = {
    main = {
      provider_arn               = var.oidc_provider_arn
      namespace_service_accounts = [for s in var.kafka_service_accounts : "${var.workload_namespace}:${s}"]
    }
  }

  tags = var.tags
}

data "aws_iam_policy_document" "kafka_client" {
  statement {
    sid = "ConnectToCluster"
    # WriteDataIdempotently: the franz-go producer is idempotent by default and the scorer's aiokafka producer enables it,
    # and MSK authorizes that separately from WriteData on the cluster resource.
    actions   = ["kafka-cluster:Connect", "kafka-cluster:DescribeCluster", "kafka-cluster:WriteDataIdempotently"]
    resources = [var.msk_cluster_arn]
  }
  statement {
    sid     = "ReadWriteCrmTopics"
    actions = ["kafka-cluster:DescribeTopic", "kafka-cluster:ReadData", "kafka-cluster:WriteData"]
    # Topic ARNs replace ":cluster/" with ":topic/" and append the topic name.
    resources = [for t in var.kafka_topics : "${replace(var.msk_cluster_arn, ":cluster/", ":topic/")}/${t}"]
  }
  statement {
    sid       = "ConsumerGroups"
    actions   = ["kafka-cluster:AlterGroup", "kafka-cluster:DescribeGroup"]
    resources = ["${replace(var.msk_cluster_arn, ":cluster/", ":group/")}/*"]
  }
}

resource "aws_iam_policy" "kafka_client" {
  name        = "${var.name}-kafka-client"
  description = "Connect to the MSK cluster and read or write the CRM topics only."
  policy      = data.aws_iam_policy_document.kafka_client.json
  tags        = var.tags
}

resource "aws_iam_role_policy_attachment" "kafka_client" {
  role       = module.kafka_client.name
  policy_arn = aws_iam_policy.kafka_client.arn
}

# External Secrets Operator reads the RDS master secret (and app secrets) from Secrets Manager into Kubernetes Secrets.
module "external_secrets" {
  source  = "terraform-aws-modules/iam/aws//modules/iam-role-for-service-accounts"
  version = "~> 6.0"

  name = "${var.name}-external-secrets"

  oidc_providers = {
    main = {
      provider_arn               = var.oidc_provider_arn
      namespace_service_accounts = ["external-secrets:external-secrets"]
    }
  }

  tags = var.tags
}

data "aws_iam_policy_document" "external_secrets" {
  statement {
    sid       = "ReadCrevaneSecrets"
    actions   = ["secretsmanager:GetSecretValue", "secretsmanager:DescribeSecret"]
    resources = concat(var.readable_secret_arns, ["arn:aws:secretsmanager:${local.region}:${local.account_id}:secret:crevane/*"])
  }
}

resource "aws_iam_policy" "external_secrets" {
  name   = "${var.name}-external-secrets"
  policy = data.aws_iam_policy_document.external_secrets.json
  tags   = var.tags
}

resource "aws_iam_role_policy_attachment" "external_secrets" {
  role       = module.external_secrets.name
  policy_arn = aws_iam_policy.external_secrets.arn
}

# Prometheus remote write to Amazon Managed Service for Prometheus, if used (docs/aws-swap.md). Scoped to this account's workspaces.
module "prometheus_writer" {
  source  = "terraform-aws-modules/iam/aws//modules/iam-role-for-service-accounts"
  version = "~> 6.0"

  name = "${var.name}-prometheus-writer"

  oidc_providers = {
    main = {
      provider_arn               = var.oidc_provider_arn
      namespace_service_accounts = ["observability:prometheus"]
    }
  }

  tags = var.tags
}

data "aws_iam_policy_document" "prometheus_writer" {
  statement {
    sid       = "RemoteWrite"
    actions   = ["aps:RemoteWrite", "aps:GetSeries", "aps:GetLabels", "aps:GetMetricMetadata"]
    resources = ["arn:aws:aps:${local.region}:${local.account_id}:workspace/*"]
  }
}

resource "aws_iam_policy" "prometheus_writer" {
  name   = "${var.name}-prometheus-writer"
  policy = data.aws_iam_policy_document.prometheus_writer.json
  tags   = var.tags
}

resource "aws_iam_role_policy_attachment" "prometheus_writer" {
  role       = module.prometheus_writer.name
  policy_arn = aws_iam_policy.prometheus_writer.arn
}

# GitHub Actions pushes images to ECR with short-lived OIDC credentials: no AWS keys stored in GitHub.
resource "aws_iam_openid_connect_provider" "github" {
  count          = var.create_github_oidc_provider ? 1 : 0
  url            = "https://token.actions.githubusercontent.com"
  client_id_list = ["sts.amazonaws.com"]
  tags           = var.tags
}

data "aws_iam_policy_document" "github_trust" {
  statement {
    actions = ["sts:AssumeRoleWithWebIdentity"]
    principals {
      type        = "Federated"
      identifiers = ["arn:aws:iam::${local.account_id}:oidc-provider/token.actions.githubusercontent.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "token.actions.githubusercontent.com:aud"
      values   = ["sts.amazonaws.com"]
    }
    # Only release tags of this exact repository can assume the role, not forks and not arbitrary branches.
    condition {
      test     = "StringLike"
      variable = "token.actions.githubusercontent.com:sub"
      values   = ["repo:${var.github_repository}:ref:refs/tags/v*"]
    }
  }
}

resource "aws_iam_role" "github_ecr_push" {
  name               = "${var.name}-github-ecr-push"
  assume_role_policy = data.aws_iam_policy_document.github_trust.json
  tags               = var.tags

  depends_on = [aws_iam_openid_connect_provider.github]
}

data "aws_iam_policy_document" "github_ecr_push" {
  statement {
    sid       = "AuthToken"
    actions   = ["ecr:GetAuthorizationToken"]
    resources = ["*"] # this action does not support resource-level permissions
  }
  statement {
    sid = "PushToCrevaneRepositories"
    actions = [
      "ecr:BatchCheckLayerAvailability", "ecr:InitiateLayerUpload", "ecr:UploadLayerPart", "ecr:CompleteLayerUpload",
      "ecr:PutImage", "ecr:BatchGetImage", "ecr:GetDownloadUrlForLayer",
    ]
    resources = var.ecr_repository_arns
  }
}

resource "aws_iam_role_policy" "github_ecr_push" {
  name   = "push-images"
  role   = aws_iam_role.github_ecr_push.id
  policy = data.aws_iam_policy_document.github_ecr_push.json
}
