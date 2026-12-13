output "bootstrap_brokers_sasl_iam" {
  description = "Value for KAFKA_BROKERS (TLS + IAM auth, port 9098)."
  value       = aws_msk_cluster.this.bootstrap_brokers_sasl_iam
}

output "cluster_arn" {
  value = aws_msk_cluster.this.arn
}

output "cluster_name" {
  value = aws_msk_cluster.this.cluster_name
}
