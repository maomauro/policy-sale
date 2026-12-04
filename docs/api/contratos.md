# Contratos de API y de eventos

> Fuente: wiki del proyecto, página `/Arquitectura/Contratos-de-API`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador derivado de los ADR y de los diagramas (C4, estados y secuencias 8a a 8e). Lo que no está decidido se marca *por definir*; lo que es una propuesta, *propuesta*. Los nombres exactos de campos y rutas se cierran al implementar. El detalle de cotizador, pasarela y emisor legado se documentará en el simulador (`simulator/`) cuando tenga código; aquí figura solo lo que el orquestador necesita de ellos.

## 1. Convenciones comunes
| Tema | Contrato | Fuente |
|---|---|---|
| Formato | JSON sobre HTTP(S) | Diagrama de contexto |
| Idempotencia | Cabecera `Idempotency-Key` en `POST /orders` | ADR-0006 |
| Trazabilidad | correlation-id en todas las llamadas y registros; nombre de la cabecera: por definir | arc42 §8 |
| Formato de errores | Por definir | n/a |
| Datos personales | Placa y documento se devuelven enmascarados y nunca van en claro a los logs | ADR-0007 |

## 2. Orquestador: API de órdenes (consola y canal de venta simulado)
| Operación | Qué hace | Respuestas | Estado |
|---|---|---|---|
| `POST /orders` | Crea una orden. Cuerpo mínimo deducido del modelo de datos: placa, documento, año del vehículo y código de ciudad; nombres exactos por definir | `202` con `orderId` y `status`. Misma clave: devuelve el resultado guardado. Misma clave con cuerpo distinto: por definir (el modelo guarda `request_hash`) | Diseñado (secuencia 8a, ADR-0006) |
| `GET /orders/{id}` | Detalle de la orden con su línea de tiempo (`ORDER_EVENTS`) | `200`, con datos personales enmascarados | Diseñado (8a, 8e) |
| `GET /orders?status=` | Lista filtrable por estado, fecha y placa o documento exactos; campos: id, estado, valor y fechas | `200` | Diseñado (8e) |
| Canal SSE | Envía los cambios de estado a la consola; ruta y formato del evento: por definir | Flujo de eventos | Propuesta ([ADR-0010](../adr/0010-canal-de-actualizacion-de-la-consola.md)) |

## 3. Orquestador: receptor de webhooks de pago
`POST /webhooks/payments`. Valida la firma HMAC y el formato, deduplica y siempre responde.

| Caso | Efecto sobre la orden | Respuesta |
|---|---|---|
| Evento válido y orden en PAYMENT_PENDING | PAID (o FAILED si el pago fue rechazado), más el mensaje de outbox en la misma transacción | `200` registrado |
| Evento válido que llega antes de PAYMENT_PENDING | Se guarda como pendiente y se reaplica al llegar a PAYMENT_PENDING | `200` registrado, pendiente |
| Evento válido sobre una orden en estado final (FAILED, ISSUED, REFUND_REQUIRED, REFUNDED) | Ninguno; se registra. Un pago aprobado sobre una orden FAILED la pasa a REFUND_REQUIRED | `200` registrado |
| Duplicado (mismo `paymentId` y mismo estado) | Ninguno | `200` duplicado |
| Firma inválida | Ninguno | `401` |
| Formato inválido | Ninguno | `400` |

Nombre de la cabecera de firma y esquema del cuerpo: por definir. Durante una rotación se aceptan dos secretos (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).

## 4. Acciones del operador (propuesta)
`POST /orders/{id}/actions`, con una acción (`retry-issue` o `mark-reversal`) y un motivo (`reason`). Reglas:
- Requiere sesión autenticada; el operador se toma de la sesión, nunca de una cabecera enviada por el cliente (ADR-0008).
- La consola pide confirmación antes de enviarla.
- Cada acción se guarda en `OPS_ACTIONS` con el operador, la acción y el motivo.
- `retry-issue` solo aplica desde REFUND_REQUIRED, el único estado que permite volver a ISSUING (diagrama de estados).
- `mark-reversal` solo aplica desde REFUND_REQUIRED y lleva la orden a REFUNDED.
- Los endpoints de inicio y cierre de sesión: por definir.

## 5. Orquestador y servicio de emisión
El orquestador envía el contrato limpio, con `externalRef` igual al `orderId`. El servicio de emisión responde un resultado tipado y consulta al emisor por `externalRef` antes de emitir.

| Resultado | Datos | Qué significa para el orquestador |
|---|---|---|
| `Emitida` | `policyNumber` | ISSUED |
| `ErrorDeNegocio` | `code`, `message` | Final: no se reintenta |
| `ErrorTécnico` | `cause` | Reintentable (ADR-0005) |
| `ResultadoDesconocido` | `externalRef` | Consultar por referencia antes de reintentar |

Rutas y códigos HTTP entre ambos servicios: por definir.

**Punto abierto:** el validador de solicitud del servicio de emisión rechaza con `SolicitudInválida`, un error de dominio final (diagrama de componentes del servicio de emisión) que no figura entre los cuatro resultados del ADR-0002. Hay que incluirlo en el contrato o mapearlo a `ErrorDeNegocio`.

## 6. Simulador de terceros
`POST /chaos` activa fallos controlados: caída del emisor, «timeout pero sí emitió», porcentaje de duplicados de webhook, pago rechazado y cotización fallida. Parámetros y formato: por definir.

## 7. Pendiente
- Formato de errores y nombre de la cabecera del correlation-id.
- Comportamiento ante la misma `Idempotency-Key` con cuerpo distinto.
- Rutas definitivas, incluidos el SSE y el inicio y cierre de sesión.
- Cabecera de firma y esquema del webhook.
- Resolver `SolicitudInválida` frente a los cuatro resultados tipados.
- Tiempo de conservación de las claves de idempotencia (ADR-0006).
