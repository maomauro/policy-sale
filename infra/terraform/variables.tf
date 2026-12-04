variable "name" {
  description = "Prefijo de los recursos (por ejemplo, policy-sale-prod)."
  type        = string
}

variable "vpc_id" {
  description = "VPC donde vive la base de datos."
  type        = string
}

variable "data_subnet_ids" {
  description = "Subredes privadas de datos, una por zona de disponibilidad (mínimo dos)."
  type        = list(string)

  validation {
    condition     = length(var.data_subnet_ids) >= 2
    error_message = "Multi-AZ exige subredes en al menos dos zonas de disponibilidad."
  }
}

variable "app_security_group_id" {
  description = "Grupo de seguridad de las tareas de aplicación: es el único origen permitido hacia la base."
  type        = string
}

variable "engine_version" {
  description = "Versión mayor de PostgreSQL. RDS aplica las menores (auto_minor_version_upgrade)."
  type        = string
  default     = "17"
}

variable "instance_class" {
  description = "Clase de la instancia. Valor supuesto: el tamaño definitivo se confirma con el costo anual (P-21)."
  type        = string
  default     = "db.t4g.medium"
}

variable "allocated_storage_gb" {
  description = "Almacenamiento inicial en GB. Valor supuesto: se confirma en P-21."
  type        = number
  default     = 50
}

variable "max_allocated_storage_gb" {
  description = "Tope del autoescalado de almacenamiento en GB."
  type        = number
  default     = 200
}

variable "db_name" {
  description = "Nombre de la base de datos inicial."
  type        = string
  default     = "policy_sale"
}

variable "master_username" {
  description = "Usuario administrador. La contraseña NO se define aquí: la genera y la guarda RDS en Secrets Manager."
  type        = string
  default     = "ps_admin"
}

variable "backup_retention_days" {
  description = "Días de retención de los respaldos automáticos (0 a 35). Debe coincidir con la sección 4 de Operación en AWS."
  type        = number
  default     = 7
}

variable "tags" {
  description = "Etiquetas comunes."
  type        = map(string)
  default     = {}
}
