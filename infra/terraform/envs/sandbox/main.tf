locals {
  name = "crevane-${var.environment}"

  images = ["gateway", "accounts", "pipeline", "catalog", "worker", "alertsink", "ai", "web"]
}

module "network" {
  source = "../../modules/network"

  name               = local.name
  vpc_cidr           = var.vpc_cidr
  az_count           = var.az_count
  single_nat_gateway = true # sandbox cost posture; see docs/aws-swap.md
}

module "eks" {
  source = "../../modules/eks"

  name                = local.name
  kubernetes_version  = var.kubernetes_version
  vpc_id              = module.network.vpc_id
  private_subnet_ids  = module.network.private_subnet_ids
  public_access_cidrs = var.cluster_public_access_cidrs
  node_instance_types = var.node_instance_types
  node_desired_size   = var.node_desired_size
  node_max_size       = var.node_max_size
}

module "rds" {
  source = "../../modules/rds"

  name                      = "${local.name}-pg"
  vpc_id                    = module.network.vpc_id
  db_subnet_group_name      = module.network.database_subnet_group_name
  allowed_security_group_id = module.eks.node_security_group_id
  instance_class            = var.db_instance_class
  multi_az                  = var.db_multi_az
  deletion_protection       = false # sandbox only: lets `terraform destroy` finish. Production sets this to true.
}

module "msk" {
  source = "../../modules/msk"

  name                      = local.name
  vpc_id                    = module.network.vpc_id
  private_subnet_ids        = module.network.private_subnet_ids
  allowed_security_group_id = module.eks.node_security_group_id
  broker_count              = var.az_count # one broker per AZ is the smallest valid layout
  instance_type             = var.msk_instance_type
}

module "ecr" {
  source = "../../modules/ecr"

  name_prefix  = "crevane"
  repositories = local.images
  force_delete = true # sandbox only
}

module "irsa" {
  source = "../../modules/irsa"

  name                 = local.name
  oidc_provider_arn    = module.eks.oidc_provider_arn
  msk_cluster_arn      = module.msk.cluster_arn
  ecr_repository_arns  = module.ecr.repository_arns
  github_repository    = var.github_repository
  readable_secret_arns = [module.rds.master_user_secret_arn]
}
