output "endpoint" {
  description = "Direccion de conexion de la base."
  value       = aws_db_instance.this.address
}

output "master_secret_arn" {
  description = "ARN del secreto (Secrets Manager) con la contrasena del administrador."
  value       = aws_db_instance.this.master_user_secret[0].secret_arn
}

output "kms_key_arn" {
  description = "ARN de la clave KMS que cifra la base, los respaldos y el secreto."
  value       = aws_kms_key.rds.arn
}

output "security_group_id" {
  description = "Grupo de seguridad de la base."
  value       = aws_security_group.rds.id
}
