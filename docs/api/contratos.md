# Contratos de API y de eventos

> Fuente: wiki del proyecto, página `/Arquitectura/Contratos-de-API`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador derivado de los ADR y de los diagramas (C4, estados y secuencias 8a a 8e). Lo que no está decidido se marca *por definir*; lo que es una propuesta, *propuesta*. Los nombres exactos de campos y rutas se cierran al implementar. El detalle del cotizador, la pasarela y el emisor legado está en la sección 6.

## 1. Convenciones comunes
| Tema | Contrato | Fuente |
|---|---|---|
| Formato | JSON sobre HTTP(S) | Diagrama de contexto |
| Idempotencia | Cabecera `Idempotency-Key` obligatoria en `POST /orders`; si falta, `400` | ADR-0006 (decidido el 5 dic 2026) |
| Trazabilidad | correlation-id en todas las llamadas y registros; cabecera `X-Correlation-Id`. Si el cliente envía uno, se acepta con hasta 64 caracteres de `A-Z a-z 0-9 . _ -`; si falta o no cumple, el orquestador genera uno (decidido el 6 dic 2026) | arc42 §8 (decidido el 5 dic 2026) |
| Formato de errores | Un solo formato para todos los errores: *Problem Details* (RFC 9457, `application/problem+json`) con `status`, un `code` propio, un mensaje (`detail`) y el `correlationId`. El cliente decide siempre por `status` y `code` | Decidido el 5 dic 2026 |
| Autenticación del canal de venta | Clave de API del canal de venta en `POST /orders`, en la cabecera `X-Api-Key` (decidido el 6 dic 2026); `401` si falta o es inválida. El orquestador la lee de la variable `CHANNEL_API_KEY` | Checklist de seguridad (decidido el 5 dic 2026) |
| Autenticación entre el orquestador y el servicio de emisión | Clave de API del orquestador en `POST /issuing/policies`, en la cabecera `X-Api-Key` (decidido el 6 dic 2026); `401 UNAUTHORIZED` si falta o es inválida. Ambos servicios la leen de la variable `ISSUING_API_KEY`; ver 5.1 | Auditoría técnica del 6 dic 2026 (riesgo R5) |
| Autenticación de la consola | Sesión del operador: `Authorization: Bearer <token>` (ver 4.1); `401 INVALID_SESSION` si falta, es inválida o venció | ADR-0008 (decidido el 6 dic 2026) |
| Datos personales | Placa y documento se devuelven enmascarados y nunca van en claro a los logs | ADR-0007 |

## 2. Orquestador: API de órdenes (consola y canal de venta simulado)
| Operación | Qué hace | Respuestas | Estado |
|---|---|---|---|
| `POST /orders` | Crea una orden. Cuerpo JSON (decidido el 6 dic 2026): `plate`, `document`, `vehicleYear`, `vehicleType` (`CAR`, `MOTORCYCLE` o `TRUCK`) y `cityCode`. No admite otros campos | Ver la tabla de respuestas siguiente | Diseñado (secuencia 8a, ADR-0006) |
| `GET /orders/{id}` | Detalle de la orden con su línea de tiempo (`ORDER_EVENTS`) y las acciones del operador | `200`, con datos personales enmascarados; `401`; `404 ORDER_NOT_FOUND` | Decidido (6 dic 2026); ver 2.1 |
| `GET /orders?status=` | Lista filtrable por estado, fecha y placa o documento exactos; campos: id, estado, valor, fechas, placa enmascarada, vehículo, ciudad y línea de tiempo de estados | `200`; `400`; `401` | Decidido (6 dic 2026); ver 2.1 |
| `GET /events` | Flujo en vivo (SSE) con los cambios de estado de las órdenes | `200` con `text/event-stream`; `401`; `503` | Decidido (6 dic 2026, [ADR-0010](../adr/0010-canal-de-actualizacion-de-la-consola.md)); ver 2.2 |

### 2.1 Consulta de órdenes para la consola (decidido el 6 dic 2026)
Las dos rutas exigen la sesión del operador (`Authorization: Bearer <token>`, ver 4.1); sin ella responden `401 INVALID_SESSION`.

`GET /orders` devuelve `{"items": [...], "nextCursor": "..." | null, "total": N}`, de la orden más nueva a la más antigua. `total` es cuántas órdenes cumplen los filtros en todas las páginas (no cuenta el cursor ni el límite): la consola lo muestra como cantidad de registros.
- Parámetros (todos opcionales): `status` (uno de los nueve estados), `plate` y `document` (valor exacto; se normalizan igual que en `POST /orders` y se buscan por su huella), `createdFrom` (inclusivo) y `createdTo` (exclusivo) en RFC 3339, `limit` (1 a 100, por defecto 20) y `cursor`.
- Paginación por cursor: se pide la página siguiente con el `nextCursor` de la anterior; es `null` en la última. El cursor es opaco. Una orden nueva que entra mientras se navega no repite ni salta filas.
- Cada elemento trae `id`, `status`, `amount`, `currency`, `createdAt` y `updatedAt`. El valor es el del pago si existe y, si no, el de la cotización; es `null` mientras la orden no tiene cotización. También trae `plateMasked` (la placa siempre enmascarada), `vehicleType`, `vehicleYear`, `cityCode` y `timeline`: los estados por los que ha pasado la orden, en orden (por ejemplo `["CREATED","QUOTED","PAYMENT_PENDING"]`), tomados de los `STATE_CHANGE` de `ORDER_EVENTS`; `[]` si la orden no tiene eventos. El documento no sale nunca (ADR-0007).
- Un parámetro inválido da `400 INVALID_REQUEST` sin repetir lo recibido.

`GET /orders/{id}` devuelve lo de la lista más `plateMasked`, `vehicleYear`, `vehicleType`, `cityCode`, `policyNumber` (`null` si no está emitida), `correlationId`, `version`, `events` (línea de tiempo: `type`, `fromStatus`, `toStatus`, `thirdPartyResponse`, `correlationId`, `createdAt`; `thirdPartyResponse` es lo que respondió el tercero en ese paso, tal como se guardó, o `null` si el evento no tuvo) y `actions` (acciones del operador: `action`, `reason`, `operator`, `createdAt`). La placa sale enmascarada y el documento no sale nunca (ADR-0007).

### 2.2 Flujo en vivo de la consola (decidido el 6 dic 2026)
`GET /events` exige la sesión del operador (`Authorization: Bearer <token>`, ver 4.1); sin ella responde `401 INVALID_SESSION`. Responde `200` con `Content-Type: text/event-stream` y deja la conexión abierta. La consola no envía nada por este canal.

- **Evento.** Cada cambio de estado de una orden (también su creación) llega como `event: order.changed` con `data: {"orderId","status","updatedAt"}`. El aviso no lleva placa, documento ni valores: la consola consulta `GET /orders/{id}` para ver el detalle.
- **Línea de vida.** Cada 15 s llega un comentario (`: vivo`) para que los proxies no corten una conexión sin tráfico. La primera línea es `retry: 3000`: el navegador espera 3 s antes de reconectarse.
- **Sin repetición ni historial.** El flujo avisa lo que pasa mientras la consola está conectada; no guarda avisos ni usa `Last-Event-ID`. Al abrir o reabrir la conexión, la consola vuelve a leer la lista, que es la fuente de verdad.
- **Cuándo se cierra.** Al vencer el token de la sesión, si la consola no alcanza a leer sus avisos (se le llena el buzón de 64), si el orquestador pierde la escucha de la base o al apagarse. La consola se reconecta sola; con la sesión vencida recibe `401` y vuelve al login.
- **Cupo.** Hasta 200 consolas por réplica (valor inicial, sin medir); la siguiente recibe `503 TOO_MANY_STREAMS` con `Retry-After`.
- **Cómo se produce.** Un disparador de la tabla `orders` (migración 0003) llama a `pg_notify` en la misma transacción que cambia la orden, así que el aviso sale solo si se confirma. Cada réplica del orquestador escucha el canal `order_changes` con una conexión propia y reparte a sus consolas. Cubre todos los caminos que cambian una orden (creación, webhook, emisión, reconciliación y acciones del operador) en un solo punto.
- **Reconexión de la consola.** El navegador reabre solo una conexión caída. Si el servidor la rechaza (`401`, `503`), `EventSource` la da por cerrada: la consola consulta su ruta `/api/session`; con `401` lleva al operador al login y con cualquier otra falla reintenta con espera creciente de 3 a 30 s. Cada conexión abierta vuelve a leer la lista.
- **Autenticación desde el navegador.** `EventSource` no permite cabeceras, y el token vive en una cookie `httpOnly` que el JavaScript no puede leer. Por eso el navegador abre el flujo en la propia consola (`/api/events`), y esta lee la cookie en el servidor y reenvía el flujo al orquestador con `Authorization: Bearer`. El orquestador mantiene un solo modo de autenticación y el token nunca va en una URL.

### Respuestas de `POST /orders` (decidido el 5 dic 2026; códigos y validaciones, 6 dic 2026)
El cliente decide según la respuesta y, cuando es `202`, según el campo `status`.

| Caso | Respuesta | Qué hace el cliente |
|---|---|---|
| Formato inválido (`INVALID_REQUEST`), o falta la `Idempotency-Key` (`IDEMPOTENCY_KEY_REQUIRED`) | `400` | Muestra el error de validación; no se crea orden |
| Falta la clave de API del canal, o es inválida (`INVALID_API_KEY`) | `401` | No reintenta hasta corregir la credencial |
| Orden nueva, o misma clave y mismo cuerpo | `202` con `orderId` y `status` | Decide según el `status` |
| Misma clave con un cuerpo distinto (`IDEMPOTENCY_KEY_REUSED`) | `422`. El modelo guarda `request_hash` para detectarlo | Muestra el error; debe usar otra clave |
| Falla interna (`INTERNAL_ERROR`) | `5xx` | Reintenta con la misma clave |

Qué hace el cliente según el `status` del `202`:
- `PAYMENT_PENDING`: espera el resultado del pago.
- `PAID`: el pago ya estaba aprobado, porque la pasarela avisó antes de que se guardara el pago (decidido el 6 dic 2026); espera la emisión por el canal SSE.
- `FAILED`: muestra «no se pudo completar».
- `CREATED` o `QUOTED` (se agotó el tope de tiempo): sigue esperando por el canal SSE o consultando; la reconciliación continúa la orden.

Validaciones del cuerpo (decididas el 6 dic 2026; los errores nunca repiten los datos recibidos): `plate` y `document` se normalizan (mayúsculas, sin espacios, guiones ni puntos); la placa, ya normalizada, tiene hasta 10 caracteres y solo admite letras `A-Z` y dígitos; el documento, ya normalizado, tiene entre 4 y 20 caracteres y solo admite letras `A-Z` y dígitos (sin tildes ni la `Ñ`); `vehicleYear` va de 1950 al año siguiente al actual; `cityCode` tiene hasta 10 caracteres y solo admite letras y dígitos ASCII. El orquestador y el servicio de emisión aplican las mismas reglas, porque una orden que el orquestador acepta y cobra no puede ser rechazada después por el servicio (hallazgo de la revisión de P-14, 6 dic 2026); cada uno tiene una prueba con los mismos casos. `Idempotency-Key` tiene hasta 255 caracteres. La huella de la solicitud (`request_hash`) se calcula con una clave sobre los datos normalizados, así no se guardan datos personales para detectar un cuerpo distinto.

Comportamiento (ADR-0006, ADR-0011):
- La clave de idempotencia y la orden `CREATED` se guardan en la misma transacción, antes de llamar al cotizador.
- La solicitud espera a cotizar y a crear el pago, con un **tope de tiempo total de 8 s** (decidido el 6 dic 2026; valor inicial, sin medir; se recalibra con las pruebas de caos y se puede cambiar con `REQUEST_TIMEOUT`). Si el tope se agota, responde `202` con el estado en que va la orden y la reconciliación la continúa.
- El cotizador se llama hasta 3 veces dentro de la solicitud, con esperas de 200 y 400 ms (ADR-0005). Si falla en los 3 intentos, o responde `4xx`, la orden pasa a `FAILED`. Cada llamada espera como máximo 2 s al cotizador y 5 s a la pasarela (decidido el 6 dic 2026, ADR-0005).
- La cotización se guarda con su vigencia (`valid_until`). Si ya venció antes de crear el pago, la orden pasa a `FAILED` (ADR-0011).
- La pasarela se llama una vez, con el `orderId` como referencia y sin ninguna transacción abierta sobre la orden mientras se espera. Si responde `4xx` o `5xx`, la orden pasa a `FAILED`. Si no se sabe el resultado (conexión cortada o tope agotado), la orden queda en `QUOTED`: crear el pago es idempotente por `orderId` y la reconciliación lo resuelve.
- Lo que ya se sabe se guarda aunque el cliente corte la conexión: si la pasarela creó el pago, la orden pasa a `PAYMENT_PENDING` igual.
- Una misma clave que llega mientras la primera solicitud sigue en curso recibe `202` con el estado actual de la orden, sin error.
- Si un tercero está caído, la orden pasa a `FAILED` tras los intentos descritos arriba y el cliente recibe `202` con `status` `FAILED`, porque la orden ya existe.
- **Circuit breaker del cotizador y de la pasarela** (decidido el 6 dic 2026, ADR-0005): cada uno tiene el suyo. Mientras está abierto no se llama al tercero y la orden pasa de inmediato a `FAILED` (sin esperar reintentos inútiles; el cotizador no se reintenta). El motivo queda en el evento de la orden como `QUOTER_CIRCUIT_OPEN` o `PSP_CIRCUIT_OPEN`, sin llamadas contadas. Con la pasarela, el breaker abierto significa que no se llamó, así que se sabe que no hay pago y la orden no queda en `QUOTED`. Los rechazos `4xx` y los topes de tiempo de la solicitud no cuentan como fallas del tercero.

## 3. Orquestador: receptor de webhooks de pago
`POST /webhooks/payments`. Valida la firma HMAC y el formato, deduplica y siempre responde.

Cuerpo (decidido el 6 dic 2026): `eventId`, `paymentId`, `orderId`, `status` (`APPROVED` o `REJECTED`) y `occurredAt` (RFC 3339). El evento se liga a la orden por `orderId`, la referencia que el orquestador envió al crear el pago (decidido el 5 dic 2026, ADR-0011). Los campos que el receptor no conoce se ignoran.

Respuestas (decidido el 6 dic 2026): `200` con `{"result":"REGISTERED"}`, `{"result":"PENDING"}` o `{"result":"DUPLICATE"}`; `401` con `INVALID_SIGNATURE`; `400` con `INVALID_REQUEST`; `5xx` con `INTERNAL_ERROR`, todos en *Problem Details* y sin repetir los valores recibidos. La firma se valida antes de leer el contenido. Los avisos de una misma orden se procesan de a uno, así que dos avisos simultáneos no se pisan.

| Caso | Efecto sobre la orden | Respuesta |
|---|---|---|
| Evento válido y orden en PAYMENT_PENDING | PAID (o FAILED si el pago fue rechazado), más, al pasar a PAID, el mensaje de outbox `ISSUE_POLICY` en la misma transacción | `200` registrado |
| Evento válido que llega antes de PAYMENT_PENDING (la orden sigue en CREATED o QUOTED) | Se guarda como pendiente, ligado a su orden. Lo reaplica el mismo servicio de órdenes en cuanto guarda el pago y la orden llega a PAYMENT_PENDING, sin esperar a la reconciliación (decidido el 6 dic 2026). Si hay varios, el primero decide la orden; un aprobado posterior sobre una orden FAILED la pasa a REFUND_REQUIRED (RC-14) y los demás quedan registrados sin efecto. Si la orden pasa a FAILED con avisos pendientes, se aplican en ese momento (decidido el 6 dic 2026) | `200` registrado, pendiente |
| Evento válido sobre una orden en PAID o ISSUING (decidido el 5 dic 2026) | Ninguno; se registra, igual que en un estado final. La orden ya tiene su pago y sigue su curso | `200` registrado |
| Evento válido sobre una orden en estado final (FAILED, ISSUED, REFUND_REQUIRED, REFUNDED) | Ninguno; se registra. Un pago aprobado sobre una orden FAILED la pasa a REFUND_REQUIRED | `200` registrado |
| Evento con un `paymentId` distinto al del pago guardado de la orden (decidido el 6 dic 2026) | Ninguno; se registra como ignorado y queda un `WARN` en el log. Si estaba pendiente, se descarta igual al guardar el pago | `200` registrado |
| Duplicado (mismo `eventId`) | Ninguno. Regla de negocio: repetir el mismo estado sobre el mismo pago nunca cambia la orden | `200` duplicado |
| `orderId` inexistente | Ninguno; queda solo en el log para revisión, porque la tabla de avisos exige una orden existente (decidido el 6 dic 2026). Un `orderId` que no tiene forma de identificador se trata igual | `200` registrado |
| Firma inválida | Ninguno | `401` |
| Formato inválido | Ninguno | `400` |
| Falla al guardar | Ninguno | `5xx`, para que la pasarela reintente |

Cuando un aviso cambia la orden, el pago guardado toma el estado que informó la pasarela (`APPROVED` o `REJECTED`); un aviso ignorado no lo toca (decidido el 6 dic 2026). Si la orden ya tiene un mensaje de outbox activo del mismo tipo, un encolado repetido se ignora (modelo de datos).

Cabecera de firma (decidido el 6 dic 2026): `X-Signature`, con el HMAC-SHA256 en hexadecimal del cuerpo crudo. Durante una rotación se aceptan dos secretos (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).

### 3.1 Lo que el orquestador necesita de la pasarela (decidido el 5 dic 2026)
- Al crear el pago, el orquestador envía su `orderId` como referencia. La pasarela la trata como clave de idempotencia: la misma referencia devuelve el mismo pago y no uno nuevo.
- La pasarela devuelve esa referencia en cada webhook, junto con `eventId`, `paymentId` y el estado.
- La pasarela permite consultar el estado de un pago por `orderId`. Lo usa la reconciliación.
- Ambas condiciones se cumplen en el simulador porque se construye aquí; con una pasarela real serían requisitos del contrato.

## 4. Acciones del operador (decidido el 6 dic 2026)
`POST /orders/{id}/actions`, con una acción (`retry-issue` o `mark-reversal`) y un motivo (`reason`). Reglas:
- Requiere sesión autenticada; el operador se toma de la sesión, nunca de una cabecera enviada por el cliente (ADR-0008).
- La consola pide confirmación antes de enviarla: un diálogo con la orden, el efecto de la acción, el operador que la ejecuta y un motivo obligatorio. Solo ofrece las acciones cuando la orden está en REFUND_REQUIRED.
- Cada acción se guarda en `OPS_ACTIONS` con el operador, la acción y el motivo.
- `retry-issue` solo aplica desde REFUND_REQUIRED, el único estado que permite volver a ISSUING (diagrama de estados).
- `mark-reversal` solo aplica desde REFUND_REQUIRED y lleva la orden a REFUNDED.
- Respuesta `200` con `{"orderId", "status", "action"}`. El cuerpo no admite otros campos; `reason` va sin espacios sobrantes, de 1 a 500 caracteres.
- `400 INVALID_REQUEST` (acción o motivo inválidos), `401 INVALID_SESSION`, `404 ORDER_NOT_FOUND`, `409 INVALID_ORDER_STATE` (la orden no está en REFUND_REQUIRED) y `409 ORDER_CHANGED` (otro proceso la cambió mientras se procesaba: se vuelve a consultar).
- El cambio de estado, el evento, la fila de `OPS_ACTIONS` y, con `retry-issue`, el mensaje de emisión se guardan en una sola transacción.
- Inicio y cierre de sesión: ver 4.1.

### 4.1 Sesión del operador (decidido el 6 dic 2026, ADR-0008)
- `POST /auth/login`, cuerpo `{"username","password"}` (usuario ≤100 caracteres, contraseña ≤1024). Respuesta `200` con `{"token","expiresAt","operator"}`.
  - `400 INVALID_REQUEST`: cuerpo inválido o con campos desconocidos.
  - `401 INVALID_CREDENTIALS`: la misma respuesta para usuario desconocido y contraseña errónea.
  - `429 TOO_MANY_ATTEMPTS` con `Retry-After`: 5 fallos seguidos bloquean al usuario 60 segundos.
- `GET /auth/session` (con `Authorization: Bearer <token>`): `200` con `{"operator","expiresAt"}`; `401 INVALID_SESSION` si falta, es inválido o venció.
- El token es sin estado (firmado con HMAC) y vence a la hora (`CONSOLE_SESSION_TTL`). La consola lo guarda en una cookie `httpOnly`.
- No hay endpoint de cierre de sesión: la consola borra su cookie. El token no se puede revocar antes de vencer (ADR-0008).
- Las contraseñas se guardan con PBKDF2-SHA256 (600 000 vueltas) y nunca en claro ni en logs.

## 5. Orquestador y servicio de emisión
El orquestador envía el contrato limpio, con `externalRef` igual al `orderId`. El servicio de emisión responde un resultado tipado y consulta al emisor por `externalRef` antes de emitir. La consulta es siempre del servicio de emisión (decidido el 5 dic 2026): el orquestador no consulta al emisor tras un timeout, solo reintenta con la misma `externalRef`.

| Resultado | Datos | Qué significa para el orquestador |
|---|---|---|
| `Emitida` | `policyNumber` | ISSUED |
| `ErrorDeNegocio` | `code`, `message` | Final: no se reintenta |
| `ErrorTécnico` | `cause` | Reintentable (ADR-0005) |
| `ResultadoDesconocido` | `externalRef` | Reintentable con la misma `externalRef`: el servicio de emisión consulta al emisor antes de emitir y no reemite si la póliza ya existe |

**Solicitud inválida** (decidido el 4 dic 2026): cuando el validador de solicitud del servicio de emisión rechaza la solicitud, devuelve `ErrorDeNegocio` con `code` `SolicitudInválida`. No se crea un quinto resultado y no se reintenta, porque una solicitud inválida no mejora al repetirla. Se mantienen los cuatro resultados del ADR-0002.

### 5.1 Llamada del orquestador al servicio de emisión (decidido el 6 dic 2026)
`POST /issuing/policies`. La hace el relay del outbox al procesar un mensaje `ISSUE_POLICY`, y es la única llamada del orquestador a este servicio. Va por la red interna y el orquestador la localiza con `ISSUING_URL`. Lleva las cabeceras `X-Correlation-Id` (sección 1) y `X-Api-Key` (ver Autenticación) y espera como máximo 10 s (ADR-0005).

**Autenticación** (decidido el 6 dic 2026). El orquestador envía en `X-Api-Key` el valor de `ISSUING_API_KEY`, y el servicio de emisión lo compara en tiempo constante antes de leer el cuerpo. Sin la cabecera, o con otro valor, responde `401` con `code` `UNAUTHORIZED` y no llama al emisor. El servicio no arranca sin `ISSUING_API_KEY`. `GET /healthz` no pide la clave: lo usa el healthcheck de Compose y no expone nada. La clave no se escribe en los logs. Es una protección mínima sobre la red interna; el camino a producción es la identidad de servicio de la plataforma (IAM) o mTLS.

**Solicitud.** JSON con `externalRef` (el `orderId`), `plate` y `document` (normalizados), `vehicleYear`, `vehicleType`, `cityCode`, `premium` (decimal en texto) y `currency`. El `premium` y la `currency` son los de la cotización de la orden. La placa y el documento viajan en claro solo en esta llamada: el relay los descifra para enviarlos, y ni el orquestador ni el servicio de emisión los guardan o los escriben en los logs (ADR-0007).

**Respuesta.** El código HTTP decide el resultado:

| HTTP | Resultado | Cuerpo | Qué hace el orquestador |
|---|---|---|---|
| `200` | `Emitida` | `{"result":"ISSUED","externalRef":"…","policyNumber":"…"}` | La orden pasa a ISSUED con el número de póliza y el mensaje queda `DONE` |
| `401` | `ErrorTécnico` | *Problem Details* con `code` `UNAUTHORIZED` | La póliza no se emitió: es un error de configuración (clave ausente o distinta). Se reintenta con backoff hasta que se corrija |
| `422` | `ErrorDeNegocio` | *Problem Details* con `code` (`SolicitudInválida` u otro) y `detail` | Final: no se reintenta. El mensaje pasa a la DLQ con ese motivo y la orden a REFUND_REQUIRED (ADR-0003) |
| `503` | `ErrorTécnico` | *Problem Details* con `code` `ISSUER_TECHNICAL_ERROR` y la causa en `detail` | Reintento con backoff (ADR-0005) |
| `504` | `ResultadoDesconocido` | *Problem Details* con `code` `ISSUER_RESULT_UNKNOWN` y `externalRef` | Reintento con la misma `externalRef` |

Cualquier otra respuesta, un cuerpo ilegible, una conexión cortada o pasar los 10 s de espera se trata como `ResultadoDesconocido`: el orquestador no sabe si la póliza se emitió, así que nunca lo toma como un error de negocio ni emite por otra vía.

**Idempotencia.** Con la misma `externalRef`, el servicio de emisión consulta al emisor antes de emitir. Si la póliza ya existe, responde `200` con ese `policyNumber` y no emite otra. Así un reintento tras un `504` o una conexión cortada es seguro.

**Dentro del servicio de emisión** (decidido el 6 dic 2026, P-14): `issuing-service` (C#/.NET 10, puerto `8082`, solo en la red interna) no guarda estado ni decide reglas de negocio; solo valida, normaliza y traduce.
- **Validación y normalización.** Normaliza `plate` y `document` (mayúsculas, sin espacios, guiones ni puntos) y aplica las mismas reglas con las que el orquestador aceptó la orden, más `premium` (decimal positivo con hasta dos decimales) y `currency` (tres letras mayúsculas). Una solicitud inválida, o un cuerpo que no es un JSON válido, es `ErrorDeNegocio` con `code` `SolicitudInválida` y no llega al emisor. Los mensajes nunca repiten los datos recibidos.
- **Orden de las llamadas.** Primero consulta al emisor legado por `externalRef` (`GET /legacy-issuer/policies`). Si la póliza existe, la devuelve como `Emitida`. Solo si no existe, la emite (`POST /legacy-issuer/policies`). Si la consulta no responde, no emite.
- **Plazo.** Espera al emisor legado como máximo **8 s en total** (consulta más emisión; valor inicial, sin medir), menos que los 10 s del orquestador, para alcanzar a responder. Si se agota, el resultado es `ResultadoDesconocido`, nunca un fallo.
- **Traducción de la respuesta del emisor.** `200` o `201` con `policyNumber` → `Emitida`; `400` o `422` → `ErrorDeNegocio` (con el `code` y el `detail` del emisor); `503` → `ErrorTécnico`; cualquier otra respuesta, un cuerpo ilegible, una conexión cortada o el plazo agotado → `ResultadoDesconocido`.
- **Datos personales.** La placa y el documento solo viven en memoria durante la llamada y no se guardan. En logs y mensajes de error aparecen enmascarados (placa con sus últimos tres caracteres, documento oculto), y un texto que devuelva el emisor se enmascara antes de responder (ADR-0007, RC-10). El cifrado, el hash y la máscara para guardar y mostrar son del orquestador.
- **Errores y trazabilidad.** Los errores usan *Problem Details* con `status`, `code`, `detail` y `correlationId`. El `X-Correlation-Id` se acepta con las reglas de la sección 1 y se reenvía al emisor. Los logs salen en JSON, como los del orquestador, y cada línea de una emisión (también las del cliente HTTP hacia el emisor) lleva `correlationId` y `externalRef` como *scope*.

## 6. Simulador de terceros
Un solo servicio (`simulator/`, puerto `8081`) que simula el cotizador, la pasarela de pagos y el emisor legado (decidido el 6 dic 2026, P-11). Con la configuración por defecto hace el camino feliz, salvo el 5 % de fallos del cotizador; el resto de los fallos se activan a pedido con `/chaos`, o todos juntos con el perfil opcional `annex-b` (ver 6.5). Las pruebas de punta a punta deben mandar primero `{"quoter":{"errorRate":0}}` para que no fallen al azar. Guarda su estado en memoria, así que al reiniciar empieza de cero, y no tiene lógica de negocio real. Los errores usan *Problem Details* y todas las respuestas llevan `X-Correlation-Id`. Los valores numéricos de caos (5 %, latencias, 1.000 ms) son iniciales, sin medir. Registra en su log cada cambio de `/chaos` y cada webhook entregado, con `orderId`, `eventId` y correlation-id.

### 6.1 Cotizador (lo llama el orquestador)
| Ruta | Entrada | Respuesta | Caos por defecto |
|---|---|---|---|
| `POST /quoter/quotes` | `orderId`, `vehicleYear`, `vehicleType`, `cityCode` | `200` con `quoteId`, `premium` (decimal en texto, por ejemplo `"1200000.00"`), `currency` (`COP`) y `validUntil` (RFC 3339; por defecto 30 días después de cotizar). `400` si la solicitud es inválida o el `vehicleType` no es `CAR`, `MOTORCYCLE` o `TRUCK` | `500` con `code` `QUOTER_UNAVAILABLE` en el 5 % de las llamadas; latencia de 50 a 300 ms |

La prima sale de una regla simple y fija: una base por tipo de vehículo (`CAR`, `MOTORCYCLE` o `TRUCK`) más un 2 % por cada año de antigüedad, hasta 20 años. Los tipos de vehículo y la moneda son provisionales, a la espera del contrato del cotizador real. No recibe placa ni documento. La vigencia de 30 días sigue la decisión del 5 dic 2026 (`decisiones-y-renuncias.md`).

### 6.2 Pasarela de pagos (la llama el orquestador; ella llama al webhook)
| Ruta | Entrada | Respuesta |
|---|---|---|
| `POST /psp/payments` | `orderId`, `amount` (decimal en texto con hasta dos decimales, por ejemplo `"1200000.00"`), `currency` | `202` con `paymentId`, `orderId` y `status` (`PENDING`). El mismo `orderId` devuelve el mismo pago, con su estado actual, y no envía otro webhook. `400` si es inválida |
| `GET /psp/payments?orderId=` | — | `200` con `paymentId`, `orderId` y `status` (`PENDING`, `APPROVED` o `REJECTED`); `404` si no existe |

Webhook: unos 1.000 ms después de crear el pago envía `POST /webhooks/payments` al orquestador (sección 3), firmado con `WEBHOOK_SECRET_CURRENT`. Si el orquestador responde `5xx` o no contesta, reintenta hasta 5 veces con 500 ms de espera; un `4xx` no se reintenta.

### 6.3 Emisor legado (lo llama el servicio de emisión, nunca el orquestador)
| Ruta | Entrada | Respuesta |
|---|---|---|
| `POST /legacy-issuer/policies` | `externalRef` y los datos de la póliza | `201` con `policyNumber`; si la `externalRef` ya existe, `200` con la misma póliza. `400` si falta `externalRef` |
| `GET /legacy-issuer/policies?externalRef=` | — | `200` con `policyNumber`; `404` si no existe |

### 6.4 Panel de caos
| Ruta | Qué hace |
|---|---|
| `POST /chaos` | Fusiona lo enviado con la configuración vigente (lo que no se envía no cambia) y devuelve el resultado. `400` si hay valores inválidos o campos desconocidos; en ese caso no cambia nada |
| `GET /chaos` | Devuelve la configuración vigente |
| `POST /chaos/reset` | Vuelve a la configuración por defecto (el camino feliz), no al perfil con el que arrancó el simulador |

Valores por defecto:
```json
{
  "quoter": { "errorRate": 0.05, "invalidRate": 0, "latencyMs": { "min": 50, "max": 300 }, "validitySeconds": 2592000 },
  "psp": { "outcome": "APPROVED", "webhookDelayMs": 1000, "duplicateRate": 0, "invalidRate": 0, "webhookBeforeResponse": false },
  "issuer": { "mode": "OK", "timeoutMs": 30000 }
}
```

| Campo | Valores | Efecto |
|---|---|---|
| `quoter.errorRate` | 0 a 1 | Proporción de cotizaciones que fallan con `500` |
| `quoter.invalidRate` | 0 a 1 | Proporción de cotizaciones que responden `200` con el cuerpo cortado a la mitad. El cliente del orquestador lo trata como respuesta ilegible (`ErrorUnavailable`, con prueba) |
| `quoter.latencyMs` | `min` y `max`, en ms | Latencia aleatoria dentro del rango |
| `quoter.validitySeconds` | 0 o más | Vigencia de la cotización en segundos (30 días por defecto); con 0 nace vencida, útil para probar el flujo de cotización vencida |
| `psp.outcome` | `APPROVED` o `REJECTED` | Estado del pago en el webhook |
| `psp.webhookDelayMs` | 0 o más | Espera antes de enviar el webhook |
| `psp.duplicateRate` | 0 a 1 | Proporción de webhooks que se envían dos veces con el mismo `eventId` |
| `psp.invalidRate` | 0 a 1 | Proporción de webhooks que salen con el cuerpo corrupto (JSON cortado o un campo con el tipo equivocado), con la firma HMAC calculada sobre los bytes que de verdad se envían |
| `psp.webhookBeforeResponse` | `true` o `false` | Si es `true`, el webhook se envía antes de responder el `202` de la creación del pago |
| `issuer.mode` | `OK`; `ERROR_BUSINESS` (`422`, `ISSUER_BUSINESS_ERROR`); `ERROR_TECHNICAL` (`503`, `ISSUER_TECHNICAL_ERROR`); `DOWN` (corta la conexión sin responder); `TIMEOUT_BUT_ISSUED` (emite, pero responde pasado `timeoutMs`; `201` si la póliza es nueva y `200` si ya existía) | Comportamiento del emisor legado |
| `issuer.timeoutMs` | 0 o más | Cuánto tarda en responder en `TIMEOUT_BUT_ISSUED`; la póliza ya existe y se puede consultar con `GET` |

### 6.5 Perfil de caos `annex-b` (opcional, decidido el 7 dic 2026)
El enunciado (Anexo B y §4.2 D) pide fallos mínimos de los terceros. El simulador arranca por defecto en el camino feliz de 6.4; para reproducir esos fallos se elige un perfil al arrancar con la variable de entorno `CHAOS_PROFILE=annex-b`. Vacía, queda el camino feliz; un perfil desconocido hace fallar el arranque. `docker-compose.yml` y `.env.example` la documentan sin activarla.

| Parámetro | Por defecto | `annex-b` |
|---|---|---|
| `quoter.errorRate` | 0,05 | 0,05 |
| `quoter.latencyMs` | 50 a 300 | 100 a 3000 |
| `quoter.invalidRate` | 0 | 0 |
| `psp.duplicateRate` | 0 | 0,10 |
| `psp.invalidRate` | 0 | 0,05 |
| `psp.webhookDelayMs` | 1000 | 1000 |
| `issuer.mode` | `OK` | `OK` |
| `issuer.timeoutMs` | 30000 | 30000 |

- **Webhook con formato inválido.** Sale en un solo intento, sin reintentos. El orquestador responde `400` antes de procesar el aviso, así que la orden no cambia de estado. El pago ya quedó decidido en la pasarela, y la reconciliación lo recupera con `GET /psp/payments?orderId=` (ADR-0005).
- **Timeout con póliza emitida.** No va dentro del perfil: se activa a pedido con `POST /chaos` y `issuer.mode` en `TIMEOUT_BUT_ISSUED`. `issuer.timeoutMs` se queda en 30000: el orquestador espera 10 s al servicio de emisión (ADR-0005), así que un valor de 8 s o menos nunca llegaría al timeout.
- **`quoter.invalidRate` en el perfil.** Queda en 0 porque el Anexo B no lo pide; el campo existe para probarlo a pedido con `POST /chaos`.
- **Pruebas de punta a punta.** `tests/e2e/smoke.sh` supone el camino feliz: no se ejecuta con `annex-b` activo.
- **Alcance.** Los valores de este perfil son los mínimos del enunciado, no una medición. La carga y el caos sostenido contra AWS quedan fuera (ver *Decisiones y renuncias*).

### 6.6 Acceso
Acceso (decidido el 5 dic 2026): el simulador publica el puerto `8081` solo en la máquina local (`127.0.0.1:8081`), además de estar en la red interna. Así el evaluador llama a `POST /chaos` desde su equipo, y nadie más. El código no filtra por IP: lo garantiza la publicación del puerto en `docker-compose.yml`.

## 7. Pendiente
- Tiempo de conservación de las claves de idempotencia (ADR-0006).
- Recalibrar el tope de 8 s y los reintentos del cotizador con las pruebas de caos (P-15).
