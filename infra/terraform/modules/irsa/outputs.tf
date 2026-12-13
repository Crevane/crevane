output "kafka_client_role_arn" {
  value = module.kafka_client.arn
}

output "external_secrets_role_arn" {
  value = module.external_secrets.arn
}

output "prometheus_writer_role_arn" {
  value = module.prometheus_writer.arn
}

output "github_ecr_push_role_arn" {
  value = aws_iam_role.github_ecr_push.arn
}
