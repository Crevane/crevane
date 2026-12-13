variable "name_prefix" {
  description = "Repository namespace, e.g. crevane gives crevane/gateway."
  type        = string
}

variable "repositories" {
  type = list(string)
}

variable "force_delete" {
  description = "Allow deleting a repository that still contains images. Sandbox only."
  type        = bool
  default     = false
}

variable "tags" {
  type    = map(string)
  default = {}
}
