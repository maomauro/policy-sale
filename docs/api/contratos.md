# Contratos de API y de eventos

> Fuente: wiki del proyecto, página `/Arquitectura/Contratos-de-API`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador derivado de los ADR y de los diagramas (C4, estados y secuencias 8a a 8e). Lo que no está decidido se marca *por definir*; lo que es una propuesta, *propuesta*. Los nombres exactos de campos y rutas se cierran al implementar. El detalle de cotizador, pasarela y emisor legado se documentará en el simulador (`simulator/`) cuando tenga código; aquí figura solo lo que el orquestador necesita de ellos.

## 1. Convenciones comunes
| Tema | Contrato | Fuente |
|---|---|---|
| Formato | JSON sobre HTTP(S) | Diagrama de contexto |
| Idempotencia | Cabecera `Idempotency-Key` obligatoria en `POST /orders`; si falta, `400` | ADR-0006 (decidido el 5 dic 2026) |
| Trazabilidad | correlation-id en todas las llamadas y registros; cabecera `X-Correlation-Id` | arc42 §8 (decidido el 5 dic 2026) |
| Formato de errores | Un solo formato para todos los errores: *Problem Details* (RFC 9457, `application/problem+json`) con `status`, un `code` propio, un mensaje (`detail`) y el `correlationId`. El cliente decide siempre por `status` y `code` | Decidido el 5 dic 2026 |
| Autenticación del canal de venta | Clave de API del canal de venta en `POST /orders`; `401` si falta o es inválida. Nombre de la cabecera: por definir | Checklist de seguridad (decidido el 5 dic 2026) |
| Datos personales | Placa y documento se devuelven enmascarados y nunca van en claro a los logs | ADR-0007 |

## 2. Orquestador: API de órdenes (consola y canal de venta simulado)
| Operación | Qué hace | Respuestas | Estado |
|---|---|---|---|
| `POST /orders` | Crea una orden. Cuerpo mínimo deducido del modelo de datos: placa, documento, año del vehículo, tipo de vehículo y código de ciudad; nombres exactos por definir | Ver la tabla de respuestas siguiente | Diseñado (secuencia 8a, ADR-0006) |
| `GET /orders/{id}` | Detalle de la orden con su línea de tiempo (`ORDER_EVENTS`) | `200`, con datos personales enmascarados | Diseñado (8a, 8e) |
| `GET /orders?status=` | Lista filtrable por estado, fecha y placa o documento exactos; campos: id, estado, valor y fechas | `200` | Diseñado (8e) |
| Canal SSE | Envía los cambios de estado a la consola; ruta y formato del evento: por definir | Flujo de eventos | Decidido ([ADR-0010](../adr/0010-canal-de-actualizacion-de-la-consola.md)) |

### Respuestas de `POST /orders` (decidido el 5 dic 2026)
El cliente decide según la respuesta y, cuando es `202`, según el campo `status`.

| Caso | Respuesta | Qué hace el cliente |
|---|---|---|
| Formato inválido, o falta la `Idempotency-Key` | `400` | Muestra el error de validación; no se crea orden |
| Falta la clave de API del canal, o es inválida | `401` | No reintenta hasta corregir la credencial |
| Orden nueva, o misma clave y mismo cuerpo | `202` con `orderId` y `status` | Decide según el `status` |
| Misma clave con un cuerpo distinto | `422` (`code` propio: clave ya usada con otra solicitud). El modelo guarda `request_hash` para detectarlo | Muestra el error; debe usar otra clave |
| Falla interna | `5xx` | Reintenta con la misma clave |

Qué hace el cliente según el `status` del `202`:
- `PAYMENT_PENDING`: espera el resultado del pago.
- `FAILED`: muestra «no se pudo completar».
- `CREATED` o `QUOTED` (se agotó el tope de tiempo): sigue esperando por el canal SSE o consultando; la reconciliación continúa la orden.

Comportamiento (ADR-0006, ADR-0011):
- La clave de idempotencia y la orden `CREATED` se guardan en la misma transacción, antes de llamar al cotizador.
- La solicitud espera a cotizar y a crear el pago, con un **tope de tiempo total**. Valor de partida: por fijar al implementar, sin medir; se recalibra con las pruebas de caos. Si el tope se agota, responde `202` con el estado en que va la orden y la reconciliación la continúa.
- Una misma clave que llega mientras la primera solicitud sigue en curso recibe `202` con el estado actual de la orden, sin error.
- Si un tercero está caído, o su circuit breaker está abierto, la orden pasa de inmediato a `FAILED` (sin esperar reintentos inútiles) y el cliente recibe `202` con `status` `FAILED`, porque la orden ya existe.

## 3. Orquestador: receptor de webhooks de pago
`POST /webhooks/payments`. Valida la firma HMAC y el formato, deduplica y siempre responde.

Cuerpo mínimo (nombres exactos por definir): `eventId`, `paymentId`, `orderId`, `status` (`APPROVED` o `REJECTED`) y `occurredAt`. El evento se liga a la orden por `orderId`, la referencia que el orquestador envió al crear el pago (decidido el 5 dic 2026, ADR-0011).

| Caso | Efecto sobre la orden | Respuesta |
|---|---|---|
| Evento válido y orden en PAYMENT_PENDING | PAID (o FAILED si el pago fue rechazado), más el mensaje de outbox en la misma transacción | `200` registrado |
| Evento válido que llega antes de PAYMENT_PENDING (la orden sigue en QUOTED) | Se guarda como pendiente, ligado a su orden, y se reaplica al llegar a PAYMENT_PENDING | `200` registrado, pendiente |
| Evento válido sobre una orden en PAID o ISSUING (decidido el 5 dic 2026) | Ninguno; se registra, igual que en un estado final. La orden ya tiene su pago y sigue su curso | `200` registrado |
| Evento válido sobre una orden en estado final (FAILED, ISSUED, REFUND_REQUIRED, REFUNDED) | Ninguno; se registra. Un pago aprobado sobre una orden FAILED la pasa a REFUND_REQUIRED | `200` registrado |
| Duplicado (mismo `eventId`) | Ninguno. Regla de negocio: repetir el mismo estado sobre el mismo pago nunca cambia la orden | `200` duplicado |
| `orderId` inexistente | Ninguno; se registra y queda en el log para revisión | `200` registrado |
| Firma inválida | Ninguno | `401` |
| Formato inválido | Ninguno | `400` |
| Falla al guardar | Ninguno | `5xx`, para que la pasarela reintente |

Nombre de la cabecera de firma: por definir. Durante una rotación se aceptan dos secretos (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).

### 3.1 Lo que el orquestador necesita de la pasarela (decidido el 5 dic 2026)
- Al crear el pago, el orquestador envía su `orderId` como referencia. La pasarela la trata como clave de idempotencia: la misma referencia devuelve el mismo pago y no uno nuevo.
- La pasarela devuelve esa referencia en cada webhook, junto con `eventId`, `paymentId` y el estado.
- La pasarela permite consultar el estado de un pago por `orderId`. Lo usa la reconciliación.
- Ambas condiciones se cumplen en el simulador porque se construye aquí; con una pasarela real serían requisitos del contrato.

## 4. Acciones del operador (propuesta)
`POST /orders/{id}/actions`, con una acción (`retry-issue` o `mark-reversal`) y un motivo (`reason`). Reglas:
- Requiere sesión autenticada; el operador se toma de la sesión, nunca de una cabecera enviada por el cliente (ADR-0008).
- La consola pide confirmación antes de enviarla.
- Cada acción se guarda en `OPS_ACTIONS` con el operador, la acción y el motivo.
- `retry-issue` solo aplica desde REFUND_REQUIRED, el único estado que permite volver a ISSUING (diagrama de estados).
- `mark-reversal` solo aplica desde REFUND_REQUIRED y lleva la orden a REFUNDED.
- Los endpoints de inicio y cierre de sesión: por definir.

## 5. Orquestador y servicio de emisión
El orquestador envía el contrato limpio, con `externalRef` igual al `orderId`. El servicio de emisión responde un resultado tipado y consulta al emisor por `externalRef` antes de emitir. La consulta es siempre del servicio de emisión (decidido el 5 dic 2026): el orquestador no consulta al emisor tras un timeout, solo reintenta con la misma `externalRef`.

| Resultado | Datos | Qué significa para el orquestador |
|---|---|---|
| `Emitida` | `policyNumber` | ISSUED |
| `ErrorDeNegocio` | `code`, `message` | Final: no se reintenta |
| `ErrorTécnico` | `cause` | Reintentable (ADR-0005) |
| `ResultadoDesconocido` | `externalRef` | Reintentable con la misma `externalRef`: el servicio de emisión consulta al emisor antes de emitir y no reemite si la póliza ya existe |

**Solicitud inválida** (decidido el 4 dic 2026): cuando el validador de solicitud del servicio de emisión rechaza la solicitud, devuelve `ErrorDeNegocio` con `code` `SolicitudInválida`. No se crea un quinto resultado y no se reintenta, porque una solicitud inválida no mejora al repetirla. Se mantienen los cuatro resultados del ADR-0002.

Rutas y códigos HTTP entre ambos servicios: por definir.

## 6. Simulador de terceros
`POST /chaos` activa fallos controlados: caída del emisor, «timeout pero sí emitió», porcentaje de duplicados de webhook, pago rechazado y cotización fallida. Parámetros y formato: por definir.

Acceso (decidido el 5 dic 2026): el simulador publica el puerto `8081` solo en la máquina local (`127.0.0.1:8081`), además de estar en la red interna. Así el evaluador llama a `POST /chaos` desde su equipo, y nadie más.

## 7. Pendiente
- Rutas definitivas, incluidos el SSE y el inicio y cierre de sesión.
- Cabecera de firma del webhook y nombres exactos de los campos de su cuerpo.
- Nombre de la cabecera de la clave de API del canal de venta.
- Valor del tope de tiempo total de `POST /orders`.
- Tiempo de conservación de las claves de idempotencia (ADR-0006).
