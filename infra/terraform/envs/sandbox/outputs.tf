output "cluster_name" {
  value = module.eks.cluster_name
}

output "configure_kubectl" {
  description = "Run this after apply to get cluster credentials."
  value       = "aws eks update-kubeconfig --region ${var.region} --name ${module.eks.cluster_name}"
}

output "rds_address" {
  value = module.rds.address
}

output "rds_master_secret_arn" {
  value = module.rds.master_user_secret_arn
}

output "kafka_bootstrap_brokers_iam" {
  value = module.msk.bootstrap_brokers_sasl_iam
}

output "ecr_repository_urls" {
  value = module.ecr.repository_urls
}

output "role_arns" {
  description = "Annotate the matching Kubernetes service accounts with these (eks.amazonaws.com/role-arn)."
  value = {
    kafka_client      = module.irsa.kafka_client_role_arn
    external_secrets  = module.irsa.external_secrets_role_arn
    prometheus_writer = module.irsa.prometheus_writer_role_arn
    github_ecr_push   = module.irsa.github_ecr_push_role_arn
  }
}
