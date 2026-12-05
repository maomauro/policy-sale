# Modelo de datos

> Fuente: wiki del proyecto, página `/Arquitectura/Modelo-de-datos`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

Base PostgreSQL del orquestador. El servicio de emisión no tiene base de datos propia. El diagrama entidad-relación está en la página 3 del archivo `.drawio` de diagramas; este texto lo resume y fija las reglas.

> Nota (5 dic 2026): las columnas marcadas como *nueva* son decisiones de esta fecha. El diagrama entidad-relación (página 3) se actualiza en un cambio aparte; hasta entonces, este texto es el que manda.

## Tablas
La lista de columnas resume las columnas clave. Además, las tablas que cambian de estado llevan `created_at` y `updated_at`, y las inmutables solo `created_at`.

| Tabla | Propósito | Columnas clave |
|---|---|---|
| `ORDERS` | La orden de póliza | `id`, `status`, `plate_encrypted`, `plate_hash`, `plate_masked`, `document_encrypted`, `document_hash`, `vehicle_year`, `vehicle_type` (*nueva*), `city_code`, `customer_ref`, `policy_number`, `external_ref`, `version`, `correlation_id`, `created_at`, `updated_at` |
| `QUOTES` | Cotizaciones de una orden | `order_id`, `provider_quote_id`, `premium`, `currency`, `valid_until`, `created_at` (*nueva*) |
| `PAYMENTS` | Pagos de una orden | `order_id`, `provider_payment_id` (único), `status`, `amount`, `currency`, `created_at` y `updated_at` (*nuevas*) |
| `WEBHOOK_EVENTS` | Avisos de la pasarela | `order_id` (*nueva*), `provider_payment_id` (*nueva*), `provider_event_id` (*nueva*, único), `payment_id` (opcional: se enlaza cuando el pago existe), `status`, `occurred_at`, `received_at` (*nueva*), `processed` |
| `ORDER_EVENTS` | Línea de tiempo: cada transición y cada intento de reconciliación | `order_id`, `type` (incluye `RECONCILIATION_ATTEMPT`), `from_status`, `to_status`, `third_party_response`, `correlation_id`, `created_at` |
| `OUTBOX_MESSAGES` | Cola de mensajes pendientes | `order_id`, `type`, `payload`, `status`, `attempts`, `next_attempt_at`, `created_at` y `updated_at` (*nuevas*) |
| `DEAD_LETTERS` | Mensajes que agotaron los reintentos | `outbox_id`, `reason`, `failed_at` |
| `IDEMPOTENCY_KEYS` | Claves de idempotencia | `key` (PK), `request_hash`, `order_id`, `response_snapshot` |
| `OPERATORS` | Operadores de la consola | `username` (único), `credential_hash` |
| `OPS_ACTIONS` | Acciones de los operadores | `order_id`, `operator_id`, `action`, `reason` |
| `DELETION_REQUESTS` | Solicitudes de supresión de datos personales (habeas data, CU-10; solo diseño, no se construye) | `id`, `document_hash`, `received_at`, `due_at`, `status` (RECEIVED, EXECUTED, REJECTED), `executed_at`, `reason` |

## Reglas
- Placa y documento se guardan cifrados; el hash con clave sirve para buscar y la máscara para mostrar y para los logs (ADR-0007). `customer_ref` es el hash con clave del documento.
- `ORDERS.version` es el bloqueo optimista de la orden.
- Cada cambio de estado y su mensaje de outbox se guardan en la misma transacción (ADR-0001).
- Las restricciones de unicidad las aplica la base: la clave de idempotencia es la llave primaria, `provider_payment_id` es único y `provider_event_id` es único (ADR-0006, ADR-0011).
- La clave de idempotencia y la orden `CREATED` se guardan en la misma transacción, antes de llamar a cualquier tercero (decidido el 5 dic 2026, ADR-0006).
- Los avisos de la pasarela se ligan a la orden por `order_id`, no por el pago, porque pueden llegar antes de que el pago exista en la base (decidido el 5 dic 2026, ADR-0011).
- Cada intento de reconciliación se registra como un evento `RECONCILIATION_ATTEMPT` en `ORDER_EVENTS`; los intentos de una orden se cuentan contando esos eventos y no con una columna (decidido el 5 dic 2026, ADR-0005).
- La credencial del operador se guarda solo como `credential_hash`.
- Una orden nunca retrocede de estado (ver el diagrama de estados).
- `DELETION_REQUESTS` guarda `document_hash` (hash con clave), no el documento, para poder reaplicar el borrado si se restaura un respaldo. El flujo está en [Operación en AWS](../operacion/operacion-en-aws.md), sección 4.

## Migraciones y datos de prueba
- **Decidido el 5 dic 2026:** las migraciones son archivos SQL numerados (`NNNN_descripcion.sql`) en `orchestrator/migrations/`, que el orquestador aplica al arrancar. Una tabla de control (`schema_migrations`) registra cuáles ya se aplicaron, de modo que cada una corre una sola vez. No se usa una herramienta externa.
- Convenciones para la primera migración: valores monetarios (`premium`, `amount`) en `NUMERIC`, nunca en punto flotante; estados como texto con restricción `CHECK`; fechas con zona horaria.
- Índices previstos: `ORDERS` por (`status`, `updated_at`), por `plate_hash` y por `document_hash`; `ORDER_EVENTS` por (`order_id`, `type`, `created_at`); `OUTBOX_MESSAGES` por (`status`, `next_attempt_at`); y las restricciones únicas de `provider_payment_id` y `provider_event_id`.
- Datos de prueba locales: un operador inicial sembrado desde variables de entorno (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)). Otros datos de prueba: por definir.

## Pendiente
- Tiempo de conservación de las claves de idempotencia y purga de la outbox (ADR-0001, ADR-0006).
- Datos de prueba, además del operador inicial.
