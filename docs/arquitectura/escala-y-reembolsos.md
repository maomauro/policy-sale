# Escala y reembolsos: por qué la arquitectura es suficiente

> Fuente: wiki del proyecto, página `/Arquitectura/Escala-y-reembolsos`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Historia P-23. Explica dos decisiones: por qué un diseño simple alcanza para esta escala y por qué el sistema nunca devuelve dinero por sí solo. Detalle en [ADR-0001](../adr/0001-outbox-en-postgresql.md) y [ADR-0003](../adr/0003-sin-reembolsos-automaticos.md).

## Conclusión

- **Escala:** 10.000 órdenes al día son unas 0,12 peticiones por segundo (rps) de media. Una sola base PostgreSQL, sin Redis ni caché, es suficiente. El límite real es el emisor legado, no el orquestador ni la base.
- **Reembolsos:** si el pago se aprobó y la emisión falla, la orden pasa a **REFUND_REQUIRED** y una persona decide. Se evita devolver dinero de una póliza que sí se emitió.

## 1. Argumento de escala

| Dato | Valor | Cómo se obtiene |
|---|---|---|
| Órdenes al día | 10.000 | Escala de referencia del enunciado |
| Promedio | unos 0,12 rps | 10.000 ÷ 86.400 segundos = 0,116 |
| Pico | 50 rps | Escala de referencia del enunciado |
| Pico frente al promedio | unas 430 veces | 50 ÷ 0,116 |

**Qué significa:**

- Un pico de 50 rps es una ráfaga corta. Si todo el volumen del día llegara a ese ritmo, se agotaría en 200 segundos (10.000 ÷ 50).
- Una sola PostgreSQL Multi-AZ (con réplica en otra zona para tolerar fallos) cubre ese volumen. No hace falta una segunda fuente de verdad como Redis, que podría desincronizarse de la base ([ADR-0001](../adr/0001-outbox-en-postgresql.md)).
- El orquestador no guarda estado en memoria: si hace falta, se agregan réplicas.
- La cola de eventos (outbox) vive en la misma base. El estado y el evento se guardan juntos o no se guarda ninguno. El relay que los entrega reclama cada mensaje marcándolo `IN_FLIGHT` con un `locked_until` (usa `FOR UPDATE SKIP LOCKED` solo para reclamar), y varias réplicas no publican el mismo mensaje.
- `POST /orders` no espera al emisor legado: la cola absorbe las ráfagas.

**Dónde está el límite:** el emisor legado es lento y devuelve un resultado ambiguo cuando se agota la espera. Cada orden pagada tiene que pasar por él, así que es el primer cuello de botella ([Operación en AWS](../operacion/operacion-en-aws.md), sección 3).

**Qué haría cambiar la decisión** (criterios de reversión del ADR-0001):

- El retraso del relay supera de forma sostenida el objetivo de latencia: se pasa el relay a SQS (servicio de colas de AWS).
- La carga del outbox degrada las consultas de negocio: se separa la cola.
- Aparecen varios consumidores independientes de los mismos eventos: se reevalúa un broker.

**Límite de este argumento:** los números son los del enunciado, sin medición ni pruebas de carga.

## 2. Flujo REFUND_REQUIRED

| Paso | Qué ocurre |
|---|---|
| 1. Pago aprobado | La orden pasa a PAID y luego a ISSUING (emisión en curso) |
| 2. La emisión falla | Se agotan los reintentos (el mensaje va a la DLQ, la cola de mensajes fallidos). Un timeout no pasa directo a REFUND_REQUIRED: el resultado es desconocido y la emisión se reintenta con la misma `externalRef`. También pasa a REFUND_REQUIRED un pago aprobado que llega sobre una orden ya FAILED |
| 3. La orden queda marcada | Estado **REFUND_REQUIRED** (reembolso requerido). El sistema no devuelve dinero |
| 4. Revisa un operador | Un operador autenticado filtra las órdenes en REFUND_REQUIRED, revisa la evidencia registrada en la línea de tiempo de la orden, que incluye la consulta previa del servicio de emisión al emisor por `externalRef`. La consola no consulta al emisor |
| 5. Decide | `retry-issue`: la orden vuelve a ISSUING. `mark-reversal`: registra el reverso manual y la orden pasa a **REFUNDED** |
| 6. Queda registro | Cada acción pide confirmación y guarda quién la hizo y cuándo (auditoría) |

`retry-issue` y `mark-reversal` solo aplican desde REFUND_REQUIRED.

**Por qué no es automático** ([ADR-0003](../adr/0003-sin-reembolsos-automaticos.md)):

| Opción | Problema |
|---|---|
| Reembolso automático | Puede devolver dinero de una póliza que sí se emitió: pérdida directa y póliza activa sin pago |
| Reintentar sin límite | Puede emitir dos veces la misma póliza y dejar órdenes atascadas |
| **Marcar y que decida un operador (elegida)** | Evita el error más costoso, con evidencia y responsable |

**Costo de la decisión:** el cliente puede esperar más por su reembolso y hay que atender la cola de casos. Es una tarea manual.

**Cuándo revisarla:** si los casos en REFUND_REQUIRED se vuelven frecuentes y la consulta previa del servicio de emisión da resultados confiables, se evalúa automatizar los casos sin ambigüedad. Si la espera del cliente supera lo aceptable para el negocio, se revisa el proceso de atención. Hoy no hay dato de cuántas órdenes terminarán en este estado; las transiciones ya se registran en `ORDER_EVENTS`.

## Fuentes en este proyecto

- [Arquitectura (arc42)](../arc42/arc42.md): sección 4 (estados de la orden) y sección 10 (escala de referencia)
- [Contratos de API](../api/contratos.md): acciones del operador
- [Casos de uso](../casos-de-uso.md): CU-08, reintentar o marcar una orden
