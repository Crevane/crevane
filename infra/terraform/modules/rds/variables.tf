variable "name" {
  type = string
}

variable "vpc_id" {
  type = string
}

variable "db_subnet_group_name" {
  type = string
}

variable "allowed_security_group_id" {
  description = "Security group allowed to connect on 5432 (the EKS node security group)."
  type        = string
}

variable "engine_version" {
  description = "PostgreSQL version. Includes pgvector support from 15.2 and later."
  type        = string
  default     = "17.12"
}

variable "engine_major_version" {
  type    = string
  default = "17"
}

variable "instance_class" {
  type = string
}

variable "multi_az" {
  type    = bool
  default = false
}

variable "backup_retention_days" {
  type    = number
  default = 7
}

variable "deletion_protection" {
  description = "Protect against accidental deletion. Turn off only to tear a sandbox down."
  type        = bool
  default     = true
}

variable "tags" {
  type    = map(string)
  default = {}
}
