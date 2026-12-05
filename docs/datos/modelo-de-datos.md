# Modelo de datos

> Fuente: wiki del proyecto, página `/Arquitectura/Modelo-de-datos`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

Base PostgreSQL del orquestador. El servicio de emisión no tiene base de datos propia. El diagrama entidad-relación está en la página 3 del archivo `.drawio` de diagramas; este texto lo resume y fija las reglas.

## Tablas
| Tabla | Propósito | Columnas clave |
|---|---|---|
| `ORDERS` | La orden de póliza | `id`, `status`, `plate_encrypted`, `plate_hash`, `plate_masked`, `document_encrypted`, `document_hash`, `vehicle_year`, `city_code`, `customer_ref`, `policy_number`, `external_ref`, `version`, `correlation_id` |
| `QUOTES` | Cotizaciones de una orden | `order_id`, `provider_quote_id`, `premium`, `currency`, `valid_until` |
| `PAYMENTS` | Pagos de una orden | `order_id`, `provider_payment_id` (único), `status`, `amount`, `currency` |
| `WEBHOOK_EVENTS` | Avisos de la pasarela | `payment_id`, `status`, `occurred_at`, `processed` |
| `ORDER_EVENTS` | Línea de tiempo: cada transición | `order_id`, `type`, `from_status`, `to_status`, `third_party_response`, `correlation_id` |
| `OUTBOX_MESSAGES` | Cola de mensajes pendientes | `order_id`, `type`, `payload`, `status`, `attempts`, `next_attempt_at` |
| `DEAD_LETTERS` | Mensajes que agotaron los reintentos | `outbox_id`, `reason`, `failed_at` |
| `IDEMPOTENCY_KEYS` | Claves de idempotencia | `key` (PK), `request_hash`, `order_id`, `response_snapshot` |
| `OPERATORS` | Operadores de la consola | `username` (único), `credential_hash` |
| `OPS_ACTIONS` | Acciones de los operadores | `order_id`, `operator_id`, `action`, `reason` |
| `DELETION_REQUESTS` | Solicitudes de supresión de datos personales (habeas data, CU-10; solo diseño, no se construye) | `id`, `document_hash`, `received_at`, `due_at`, `status` (RECEIVED, EXECUTED, REJECTED), `executed_at`, `reason` |

## Reglas
- Placa y documento se guardan cifrados; el hash con clave sirve para buscar y la máscara para mostrar y para los logs (ADR-0007). `customer_ref` es el hash con clave del documento.
- `ORDERS.version` es el bloqueo optimista de la orden.
- Cada cambio de estado y su mensaje de outbox se guardan en la misma transacción (ADR-0001).
- Las restricciones de unicidad las aplica la base: la clave de idempotencia es la llave primaria y `provider_payment_id` es único (ADR-0006).
- La credencial del operador se guarda solo como `credential_hash`.
- Una orden nunca retrocede de estado (ver el diagrama de estados).
- `DELETION_REQUESTS` guarda `document_hash` (hash con clave), no el documento, para poder reaplicar el borrado si se restaura un respaldo. El flujo está en [Operación en AWS](../operacion/operacion-en-aws.md), sección 4.

## Migraciones y datos de prueba
- Las migraciones se versionan en `orchestrator/migrations/` (hoy vacía). Herramienta y forma de aplicarlas: por definir.
- Datos de prueba locales: un operador inicial sembrado desde variables de entorno (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)). Otros datos de prueba: por definir.

## Pendiente
- Tiempo de conservación de las claves de idempotencia y purga de la outbox (ADR-0001, ADR-0006).
- Herramienta de migraciones.
