# One PostgreSQL instance hosts the per-service databases (gateway, accounts, pipeline, catalog, worker, ai, litellm), which mirrors
# the kind setup. Creating the databases and roles inside the instance is done by a migration job, not by Terraform.

resource "aws_security_group" "this" {
  name_prefix = "${var.name}-rds-"
  description = "PostgreSQL for ${var.name}. Only the EKS nodes may connect."
  vpc_id      = var.vpc_id

  tags = merge(var.tags, { Name = "${var.name}-rds" })

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_ingress_rule" "from_nodes" {
  security_group_id            = aws_security_group.this.id
  referenced_security_group_id = var.allowed_security_group_id
  from_port                    = 5432
  to_port                      = 5432
  ip_protocol                  = "tcp"
  description                  = "PostgreSQL from the EKS node security group"
}

module "db" {
  source  = "terraform-aws-modules/rds/aws"
  version = "~> 7.0"

  identifier = var.name

  engine               = "postgres"
  engine_version       = var.engine_version
  family               = "postgres${var.engine_major_version}"
  major_engine_version = var.engine_major_version
  instance_class       = var.instance_class

  allocated_storage     = 20
  max_allocated_storage = 100 # storage autoscaling ceiling
  storage_type          = "gp3"
  storage_encrypted     = true

  db_name = "postgres"
  # The master password is generated and rotated by RDS in Secrets Manager. It never appears in Terraform state or in a variable.
  username                    = "crevane_admin"
  manage_master_user_password = true
  port                        = 5432

  multi_az               = var.multi_az
  db_subnet_group_name   = var.db_subnet_group_name
  vpc_security_group_ids = [aws_security_group.this.id]
  publicly_accessible    = false

  iam_database_authentication_enabled = true

  backup_retention_period    = var.backup_retention_days
  copy_tags_to_snapshot      = true
  deletion_protection        = var.deletion_protection
  skip_final_snapshot        = !var.deletion_protection
  apply_immediately          = false
  auto_minor_version_upgrade = true

  performance_insights_enabled          = true
  performance_insights_retention_period = 7
  monitoring_interval                   = 60
  create_monitoring_role                = true
  enabled_cloudwatch_logs_exports       = ["postgresql", "upgrade"]

  # Log what operators need when a database is slow, without logging every statement.
  parameters = [
    { name = "log_min_duration_statement", value = "500" },
    { name = "log_lock_waits", value = "1" },
    { name = "idle_in_transaction_session_timeout", value = "60000" },
    { name = "rds.force_ssl", value = "1" },
  ]

  tags = var.tags
}
