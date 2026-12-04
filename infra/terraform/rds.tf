# Base de datos de policy-sale: RDS PostgreSQL Multi-AZ, cifrada con KMS.
# Fragmento de diseño (P-20): no se ha aplicado ni validado contra una cuenta de AWS.
# Contexto: docs/operacion/operacion-en-aws.md (sección 1) y ADR-0007.

# Clave propia (CMK): cifra el disco, los respaldos y el secreto de la contraseña.
resource "aws_kms_key" "rds" {
  description             = "${var.name}: cifrado de RDS, respaldos y secreto del administrador"
  enable_key_rotation     = true
  deletion_window_in_days = 30
  tags                    = var.tags
}

resource "aws_kms_alias" "rds" {
  name          = "alias/${var.name}-rds"
  target_key_id = aws_kms_key.rds.key_id
}

resource "aws_db_subnet_group" "this" {
  name       = "${var.name}-datos"
  subnet_ids = var.data_subnet_ids
  tags       = var.tags
}

# Solo las tareas de aplicación llegan a la base, por el puerto 5432.
resource "aws_security_group" "rds" {
  name_prefix = "${var.name}-rds-"
  description = "Acceso a PostgreSQL solo desde la aplicacion"
  vpc_id      = var.vpc_id
  tags        = var.tags

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_ingress_rule" "desde_aplicacion" {
  security_group_id            = aws_security_group.rds.id
  referenced_security_group_id = var.app_security_group_id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
  description                  = "PostgreSQL desde las tareas de aplicacion"
}

resource "aws_db_instance" "this" {
  identifier = "${var.name}-postgres"

  engine         = "postgres"
  engine_version = var.engine_version
  instance_class = var.instance_class

  allocated_storage     = var.allocated_storage_gb
  max_allocated_storage = var.max_allocated_storage_gb
  storage_type          = "gp3"

  db_name  = var.db_name
  username = var.master_username

  # Sin secretos en el código: RDS genera la contraseña y la guarda en Secrets Manager,
  # cifrada con la CMK. La aplicación necesita kms:Decrypt sobre esa clave para leerla.
  manage_master_user_password   = true
  master_user_secret_kms_key_id = aws_kms_key.rds.arn

  # Cifrado en reposo con la CMK (también cubre respaldos y réplica en espera).
  storage_encrypted = true
  kms_key_id        = aws_kms_key.rds.arn

  # Alta disponibilidad: réplica síncrona en otra zona y conmutación automática.
  multi_az = true

  db_subnet_group_name   = aws_db_subnet_group.this.name
  vpc_security_group_ids = [aws_security_group.rds.id]
  publicly_accessible    = false

  # Respaldos automáticos con restauración a un punto en el tiempo.
  backup_retention_period = var.backup_retention_days
  backup_window           = "07:00-08:00" # UTC (02:00-03:00 en Bogota)
  maintenance_window      = "sun:08:30-sun:09:30"
  copy_tags_to_snapshot   = true

  # Protección contra borrados accidentales. Al eliminar la instancia se borran también los
  # respaldos automáticos; el snapshot final es manual y no expira: debe borrarse dentro de la
  # ventana de retención (sección 4 de Operación en AWS, habeas data).
  deletion_protection       = true
  skip_final_snapshot       = false
  final_snapshot_identifier = "${var.name}-postgres-final"
  delete_automated_backups  = true

  auto_minor_version_upgrade      = true
  enabled_cloudwatch_logs_exports = ["postgresql", "upgrade"]

  tags = var.tags
}
