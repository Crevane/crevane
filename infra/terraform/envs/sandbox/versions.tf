terraform {
  required_version = ">= 1.9"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
  }

  # Remote state. The bucket and lock table do not exist yet; create them once (see ../../README.md, "Bootstrap"),
  # then uncomment. Until then Terraform uses local state, which is fine for validate and plan but never for a shared apply.
  #
  # backend "s3" {
  #   bucket       = "crevane-tfstate-<account-id>"
  #   key          = "sandbox/terraform.tfstate"
  #   region       = "ap-south-1"
  #   use_lockfile = true
  #   encrypt      = true
  # }
}

provider "aws" {
  region = var.region

  default_tags {
    tags = {
      Project     = "crevane"
      Environment = var.environment
      ManagedBy   = "terraform"
      Repository  = "github.com/Crevane/crevane"
    }
  }
}
