# Modelo de datos

> Fuente: wiki del proyecto, página `/Arquitectura/Modelo-de-datos`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Base PostgreSQL del orquestador. El servicio de emisión no tiene base de datos propia. El diagrama entidad-relación está en la página 3 del archivo `.drawio` de diagramas; este texto lo resume y fija las reglas.

> Nota (6 dic 2026): las columnas marcadas como *nueva* son decisiones del 5 y el 6 dic 2026. El diagrama entidad-relación (página 3) las incluye y coincide con este texto.

## Tablas
La lista de columnas resume las columnas clave. Además, las tablas que cambian de estado llevan `created_at` y `updated_at`, y las inmutables solo `created_at`.

| Tabla | Propósito | Columnas clave |
|---|---|---|
| `ORDERS` | La orden de póliza | `id`, `status`, `plate_encrypted`, `plate_hash`, `plate_masked`, `document_encrypted`, `document_hash`, `vehicle_year`, `vehicle_type` (*nueva*), `city_code`, `policy_number`, `version`, `correlation_id`, `created_at`, `updated_at` |
| `QUOTES` | Cotizaciones de una orden | `order_id`, `provider_quote_id`, `premium`, `currency`, `valid_until`, `created_at` (*nueva*) |
| `PAYMENTS` | Pagos de una orden | `order_id`, `provider_payment_id` (único), `status`, `amount`, `currency`, `created_at` y `updated_at` (*nuevas*) |
| `WEBHOOK_EVENTS` | Avisos de la pasarela | `order_id` (*nueva*, llave foránea), `provider_payment_id` (*nueva*), `provider_event_id` (*nueva*, único), `payment_id` (opcional: se enlaza cuando el pago existe), `status`, `occurred_at`, `received_at` (*nueva*), `outcome` (*nueva*: `APPLIED`, `PENDING` o `IGNORED`) |
| `ORDER_EVENTS` | Línea de tiempo: cada transición y cada intento de reconciliación | `order_id`, `type` (`STATE_CHANGE` y `RECONCILIATION_ATTEMPT`), `from_status`, `to_status`, `third_party_response`, `correlation_id`, `created_at` |
| `OUTBOX_MESSAGES` | Cola de mensajes pendientes | `order_id`, `type`, `payload`, `status` (`PENDING`, `IN_FLIGHT`, `DONE` o `DEAD`), `attempts`, `next_attempt_at`, `locked_until` (*nueva*), `created_at` y `updated_at` (*nuevas*) |
| `DEAD_LETTERS` | Mensajes que agotaron los reintentos | `outbox_id`, `reason`, `failed_at` |
| `IDEMPOTENCY_KEYS` | Claves de idempotencia | `key` (PK), `request_hash`, `order_id`, `created_at` (*nueva*) |
| `OPERATORS` | Operadores de la consola | `username` (único), `credential_hash` |
| `OPS_ACTIONS` | Acciones de los operadores | `order_id`, `operator_id`, `action` (`retry-issue` o `mark-reversal`), `reason` |
| `DELETION_REQUESTS` | Solicitudes de supresión de datos personales (habeas data, CU-10; solo diseño: la tabla existe en la primera migración, pero no se construye endpoint ni pantalla) | `id`, `document_hash`, `received_at`, `due_at`, `status` (RECEIVED, EXECUTED, REJECTED), `executed_at`, `reason` |

No hay tabla de sesiones: la sesión del operador es un token firmado sin estado (ver [ADR-0008](../adr/0008-autenticacion-de-la-consola.md)).

## Reglas
- Placa y documento se guardan cifrados; el hash con clave sirve para buscar y la máscara de la placa para mostrar y para los logs (ADR-0007). El documento no se muestra; `document_hash` es el hash con clave del documento y no hay otra columna con ese valor (decidido el 6 dic 2026).
- `externalRef` es el `orderId` (Contratos de API §5): no se guarda en una columna aparte, se calcula a partir de `ORDERS.id` (decidido el 6 dic 2026).
- `ORDERS.version` es el bloqueo optimista de la orden.
- Cada cambio de estado y su mensaje de outbox se guardan en la misma transacción (ADR-0001).
- Las restricciones de unicidad las aplica la base: la clave de idempotencia es la llave primaria, `provider_payment_id` es único y `provider_event_id` es único (ADR-0006, ADR-0011).
- La clave de idempotencia y la orden `CREATED` se guardan en la misma transacción, antes de llamar a cualquier tercero (decidido el 5 dic 2026, ADR-0006). La misma clave devuelve siempre `202` con el estado actual de la orden, leído de `ORDERS`, por lo que no se guarda una respuesta (decidido el 6 dic 2026).
- Los avisos de la pasarela se ligan a la orden por `order_id`, no por el pago, porque pueden llegar antes de que el pago exista en la base (decidido el 5 dic 2026, ADR-0011). Un aviso con `orderId` inexistente no se guarda en la tabla: queda solo en el log (decidido el 6 dic 2026).
- `WEBHOOK_EVENTS.outcome` distingue el aviso aplicado (`APPLIED`), el que espera a que la orden llegue a PAYMENT_PENDING (`PENDING`) y el registrado sin efecto, por orden en PAID, ISSUING o estado final (`IGNORED`) (decidido el 6 dic 2026).
- Una orden no puede tener dos mensajes activos del mismo tipo: un índice único parcial en `OUTBOX_MESSAGES (order_id, type)` para los estados `PENDING` e `IN_FLIGHT` lo impide. Si el webhook, la reconciliación o `retry-issue` intentan encolar otro, la inserción se ignora (decidido el 6 dic 2026).
- El relay reclama un mensaje marcándolo `IN_FLIGHT` con un `locked_until` y suelta la transacción antes de llamar al emisor; si se cae, el mensaje vuelve a estar disponible al vencer `locked_until`. El reclamo usa `FOR UPDATE SKIP LOCKED` solo durante ese instante (decidido el 6 dic 2026).
- Cada intento de reconciliación se registra como un evento `RECONCILIATION_ATTEMPT` en `ORDER_EVENTS`; los intentos se cuentan contando esos eventos, sin columna, y solo los hechos desde que la orden entró a su estado actual (decidido el 5 dic 2026 y el 6 dic 2026, ADR-0005).
- La credencial del operador se guarda solo como `credential_hash`.
- Una orden nunca retrocede de estado (ver el diagrama de estados).
- `DELETION_REQUESTS` guarda `document_hash` (hash con clave), no el documento, para poder reaplicar el borrado si se restaura un respaldo. El flujo está en [Operación en AWS](../operacion/operacion-en-aws.md), sección 4.

## Migraciones y datos de prueba
- **Decidido el 5 dic 2026:** las migraciones son archivos SQL numerados (`NNNN_descripcion.sql`) en `orchestrator/migrations/`, que el orquestador aplica al arrancar. Una tabla de control (`schema_migrations`) registra cuáles ya se aplicaron, de modo que cada una corre una sola vez. No se usa una herramienta externa.
- Convenciones para la primera migración: valores monetarios (`premium`, `amount`) en `NUMERIC`, nunca en punto flotante; estados como texto con restricción `CHECK`; fechas con zona horaria.
- Valores de los `CHECK` fijados el 6 dic 2026:
  - `ORDERS.status`: CREATED, QUOTED, PAYMENT_PENDING, PAID, ISSUING, ISSUED, FAILED, REFUND_REQUIRED, REFUNDED.
  - `PAYMENTS.status`: PENDING, APPROVED, REJECTED.
  - `OUTBOX_MESSAGES.status`: PENDING, IN_FLIGHT, DONE, DEAD.
  - `WEBHOOK_EVENTS.outcome`: APPLIED, PENDING, IGNORED.
  - `WEBHOOK_EVENTS.status`: APPROVED, REJECTED (agregado el 6 dic 2026, según Contratos de API §3).
  - `OPS_ACTIONS.action`: `retry-issue`, `mark-reversal`.
  - `ORDER_EVENTS.type`: STATE_CHANGE, RECONCILIATION_ATTEMPT; se amplía solo si una historia lo necesita.
- Restricciones adicionales de la primera migración (6 dic 2026): `ORDER_EVENTS.correlation_id` obligatorio; `DEAD_LETTERS.outbox_id` e `IDEMPOTENCY_KEYS.order_id` únicos; una orden `ISSUED` exige `policy_number`; `ORDERS.version` no negativo. Las columnas de placa y documento admiten nulo para poder borrarlas por habeas data sin eliminar la orden.
- Índices previstos: `ORDERS` por (`status`, `updated_at`), por `plate_hash` y por `document_hash`; `ORDER_EVENTS` por (`order_id`, `type`, `created_at`); `OUTBOX_MESSAGES` por (`status`, `next_attempt_at`) y el único parcial por (`order_id`, `type`) descrito arriba; `WEBHOOK_EVENTS` parcial sobre los `PENDING` por `order_id`; y las restricciones únicas de `provider_payment_id` y `provider_event_id`.
- Datos de prueba locales: un operador inicial sembrado desde variables de entorno (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)). Otros datos de prueba: por definir.

## Pendiente
- Valores de `ORDERS.vehicle_type`, de `currency` y la precisión de `NUMERIC`: por definir con el contrato del cotizador, al escribir el simulador.
- Tiempo de conservación de las claves de idempotencia y purga de la outbox (ADR-0001, ADR-0006). Con `IDEMPOTENCY_KEYS.created_at` ya se puede purgar por antigüedad.
- Datos de prueba, además del operador inicial.
