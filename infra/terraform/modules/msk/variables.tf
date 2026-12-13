variable "name" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "private_subnet_ids" {
  description = "One subnet per broker AZ. The number of brokers must be a multiple of the number of subnets."
  type        = list(string)
}

variable "allowed_security_group_id" {
  description = "Security group allowed to connect on 9098 (the EKS node security group)."
  type        = string
}

variable "kafka_version" {
  type    = string
  default = "3.8.x"
}

variable "broker_count" {
  description = "Total brokers. Must be a multiple of the subnet count."
  type        = number
}

variable "instance_type" {
  type = string
}

variable "volume_size_gb" {
  type    = number
  default = 20
}

variable "tags" {
  type    = map(string)
  default = {}
}

variable "log_retention_days" {
  description = "Broker log retention. 14 for a sandbox; use 365 in production."
  type        = number
  default     = 14
}
