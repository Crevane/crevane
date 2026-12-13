variable "name" {
  type = string
}

variable "oidc_provider_arn" {
  description = "ARN of the EKS cluster's OIDC provider."
  type        = string
}

variable "workload_namespace" {
  type    = string
  default = "crevane"
}

variable "kafka_service_accounts" {
  description = "Service accounts that publish or consume events."
  type        = list(string)
  default     = ["accounts", "pipeline", "worker", "ai-scorer"]
}

variable "kafka_topics" {
  type    = list(string)
  default = ["crm.accounts", "crm.leads", "crm.deals", "crm.dlq"]
}

variable "msk_cluster_arn" {
  type = string
}

variable "readable_secret_arns" {
  description = "Extra Secrets Manager ARNs External Secrets may read (for example the RDS master secret)."
  type        = list(string)
  default     = []
}

variable "ecr_repository_arns" {
  type = list(string)
}

variable "github_repository" {
  description = "owner/name allowed to push images."
  type        = string
}

variable "create_github_oidc_provider" {
  description = "Create the GitHub OIDC provider. Set false if the account already has one (only one may exist per account)."
  type        = bool
  default     = true
}

variable "tags" {
  type    = map(string)
  default = {}
}
