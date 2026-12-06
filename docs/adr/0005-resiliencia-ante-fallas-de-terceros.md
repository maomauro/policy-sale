# ADR-0005: Estrategia de resiliencia ante fallas de terceros

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0005-Resiliencia-ante-fallas-de-terceros`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 6 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Los terceros fallan de formas distintas: el cotizador puede dar error o demorarse, la pasarela de pagos puede enviar avisos duplicados o fuera de orden, y el emisor legado puede caerse o dejar una espera sin respuesta (*timeout*). El caso más delicado es este último: **un timeout no significa que la póliza no se emitió**. Si se reintenta sin verificar, se puede emitir dos veces.

El dinero y la póliza viven en sistemas distintos, así que el sistema debe recuperarse solo, sin perder la compra y sin duplicar efectos.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Sin reintentos: falla y el usuario vuelve a intentar | Muy simple | Se pierden compras por fallas pasajeras; el usuario puede pagar dos veces |
| B. Reintentos simples e inmediatos | Fácil de implementar; recupera fallas breves | Si el tercero está caído, se le satura con peticiones; no resuelve el caso "timeout pero sí emitió" |
| **C. Defensa en capas** | Cubre fallas breves, caídas largas y resultados inciertos | Más piezas y más parámetros que ajustar y probar |

## Decisión
Opción C. Las capas son:
- **Reintentos con *backoff* exponencial y *jitter*:** cada reintento espera más que el anterior (*backoff*) y con una variación aleatoria (*jitter*), para no golpear al tercero todos a la vez.
- **DLQ (cola de mensajes muertos):** lo que agota los reintentos se aparta a una cola aparte, visible para operaciones, en lugar de perderse o reintentarse sin fin. Siguiendo la ADR-0001, esa cola es una tabla en PostgreSQL, no un servicio externo.
- **Circuit breaker (cortacircuitos), uno por tercero (cotizador, pasarela y emisor):** si un tercero falla de forma repetida, se deja de llamarlo por un tiempo. Con el emisor, la compra no se pierde: queda encolada y observable. Con el cotizador y la pasarela, la orden pasa de inmediato a `FAILED` (Contratos §2), porque no hay nada que encolar.
- **Reconciliación:** un proceso periódico detecta órdenes atascadas y actúa sin duplicar efectos. Con la pasarela, consulta el pago por `orderId`. Con el emisor no consulta: se asegura de que haya un mensaje pendiente en el outbox, y es el servicio de emisión quien consulta por la referencia de la orden **antes de emitir** (si la póliza ya existe, la registra; si no, emite). Un timeout nunca autoriza a reemitir.
- Los reintentos se apoyan en el outbox de la ADR-0001. Si la emisión falla de forma definitiva con el pago aprobado, aplica la ADR-0003.

### Valores de partida (fijados el 4 dic 2026)
Son valores iniciales, sin medición. Se recalibran con las pruebas de caos (ítem P-15 del backlog).

| Parámetro | Valor |
|---|---|
| Espera máxima por llamada | Emisor 10 s; cotizador 2 s; pasarela 5 s |
| Reintentos antes de la DLQ | 5, con espera de 1, 2, 4, 8 y 16 s y jitter de ±20 % |
| Circuit breaker (uno por tercero) | Se abre tras 5 fallos seguidos; prueba a los 30 s; se cierra tras 2 éxitos |
| Reconciliación | Cada 5 min; órdenes no finales sin cambio de estado más de 30 min (el umbral del SLO); lotes de 50 |
| Intentos de reconciliación en `CREATED`, `QUOTED` y `PAYMENT_PENDING` | 3, contados desde que la orden entró a su estado actual. Al agotarse, la orden pasa a `FAILED` |
| Límite en `ISSUING` | No usa los 3 intentos: cuentan los 5 reintentos del outbox. Al agotarse, DLQ y `REFUND_REQUIRED` |
| Cotizador dentro de `POST /orders` | 3 intentos con espera de 200 y 400 ms y jitter de ±20 %, dentro del tope total de 8 s de la solicitud |

**Alcance del breaker** (decidido el 5 dic 2026): cubre a los tres terceros, cada uno con su propio breaker y los mismos valores de la tabla. Los reintentos con backoff y la DLQ siguen siendo solo del emisor, porque es el único que se llama desde el outbox.

**Breaker abierto y reintentos** (decidido el 5 dic 2026): mientras el circuit breaker está abierto no se llama al emisor, y el mensaje queda en cola sin gastar reintentos. Solo cuentan contra los 5 las llamadas que de verdad se hicieron al emisor. Cuando el breaker pasa a semiabierto, el mensaje se retoma con los reintentos que le quedaban. Así una caída larga del emisor no manda mensajes a la DLQ sin haberlo vuelto a llamar.

**Reintento del cotizador dentro de la solicitud** (decidido el 6 dic 2026): en `POST /orders` el cotizador se llama hasta 3 veces, con esperas de 200 y 400 ms (jitter de ±20 %) y siempre dentro del tope total de 8 s de la solicitud ([Contratos de API](../api/contratos.md), §2). Solo se reintentan los errores del cotizador (`5xx`, conexión cortada o respuesta inválida), no los `4xx`. Cotizar no tiene efectos secundarios, así que repetir la llamada es seguro. Este reintento es distinto del del outbox, que sigue siendo solo del emisor. Si se agotan los 3 intentos, la orden pasa a `FAILED`; si se agota el tope, queda en `CREATED` y la reconciliación la continúa. Con la pasarela no hay reintentos dentro de la solicitud: un `5xx` pasa la orden a `FAILED`, y un resultado desconocido (conexión cortada o tope agotado) la deja en `QUOTED`, porque crear el pago es idempotente por `orderId` y la reconciliación lo resuelve.

**Circuit breaker del cotizador y la pasarela** (decidido el 6 dic 2026): cada uno tiene su breaker con los valores de la tabla. Con el breaker abierto no se llama al tercero y la orden pasa de inmediato a `FAILED`, sin reintentos, con el motivo `QUOTER_CIRCUIT_OPEN` o `PSP_CIRCUIT_OPEN`. Cuentan como falla el `5xx`, la conexión cortada y la respuesta inválida (con la pasarela, también el resultado desconocido); el rechazo `4xx` cuenta como éxito, porque el tercero respondió, y un tope de tiempo de la solicitud no cuenta, porque no dice nada del tercero. La orden queda en `FAILED` y no en `QUOTED` porque con el breaker abierto no se llamó a la pasarela, así que se sabe que no hay pago.

**Plazo por llamada del cotizador y la pasarela** (decidido el 6 dic 2026): cada llamada al cotizador espera como máximo 2 s y cada llamada a la pasarela 5 s, además del tope de 8 s de la solicitud. Con 2 s por llamada, los 3 intentos del cotizador (6 s) y sus esperas (0,6 s) caben dentro de los 8 s. Si el plazo de la llamada vence mientras la solicitud sigue viva, el tercero fue lento y eso cuenta como falla suya: con el cotizador es un error reintentable y con la pasarela un resultado desconocido (la orden queda en `QUOTED`), y en ambos cuenta para el breaker. Así un tercero que responde muy despacio también abre el breaker. Si lo que vence es el tope de la solicitud, no cuenta, como antes.

### Reconciliación por estado (decidido el 5 dic 2026)
La reconciliación cubre cuatro estados no finales. Cada estado tiene su propia acción, y ninguna reemite ni recrea sin comprobar antes el estado real:

| Estado | Acción |
|---|---|
| `CREATED` | Volver a cotizar; el cotizador no tiene efectos secundarios |
| `QUOTED` | Si la cotización sigue vigente, recrear el pago con la misma referencia (`orderId`), que la pasarela no duplica; si ya venció, la orden pasa a `FAILED` |
| `PAYMENT_PENDING` | Consultar el estado del pago a la pasarela por `orderId` y aplicarlo como un evento de pago |
| `ISSUING` | No consulta al emisor. Se asegura de que haya un mensaje activo en el outbox (`PENDING` o `IN_FLIGHT`; si no lo hay, lo vuelve a encolar); el servicio de emisión consulta por `externalRef` antes de emitir y no reemite si la póliza ya existe. Si se agotan los 5 reintentos, DLQ y `REFUND_REQUIRED` |

**`PAID` no tiene acción de reconciliación propia** (decidido el 5 dic 2026). El pago aprobado y el mensaje de emisión se guardan en la misma transacción (outbox), así que una orden no puede quedar en `PAID` sin su mensaje. Una orden detenida en `PAID` (relay parado, circuit breaker abierto) la cubre el outbox con sus reintentos y la DLQ, que termina en `REFUND_REQUIRED`. Sí cuenta en el indicador y la alerta de órdenes atascadas, para que sea visible.

Cada intento queda registrado como un evento `RECONCILIATION_ATTEMPT` en `ORDER_EVENTS`, con la fecha y la respuesta del tercero, y los intentos de una orden se cuentan contando esos eventos. **Solo cuentan los hechos desde que la orden entró a su estado actual** (decidido el 6 dic 2026): una orden con 2 intentos en `CREATED` que pasa a `QUOTED` empieza con 0 intentos. Así se puede ver el patrón de una orden atascada y distinguir una caída del tercero de un problema de la orden. Las razones de esta ampliación están en el [ADR-0011](0011-consistencia-del-circuito-de-pago.md).

**Al agotarse los 3 intentos en `CREATED`, `QUOTED` y `PAYMENT_PENDING`, la orden pasa a `FAILED`** (decidido el 5 dic 2026). En `CREATED` y `QUOTED` no hay pago, así que no hay nada que reembolsar. En `PAYMENT_PENDING` puede haber un pago vivo: si después llega un aviso de pago aprobado sobre esa orden `FAILED`, la orden pasa a `REFUND_REQUIRED` ([ADR-0011](0011-consistencia-del-circuito-de-pago.md), regla 5) y la resuelve el operador. Esta salida no es un vencimiento por `valid_until`: `PAYMENT_PENDING` sigue sin vencer por vigencia.

**Cómo retoma la reconciliación `CREATED` y `QUOTED`** (decidido el 6 dic 2026): con el mismo camino que `POST /orders` (el método `Resume` del servicio de órdenes), no con una copia. Desde `CREATED` cotiza y crea el pago en la misma vuelta; desde `QUOTED` lee la cotización guardada: si `valid_until` ya pasó, la orden pasa a `FAILED` con `QUOTE_EXPIRED` sin llamar a la pasarela (y si un aviso de pago aprobado esperaba, pasa a `REFUND_REQUIRED`); si sigue vigente, crea el pago, que es idempotente por `orderId`. Las diferencias con la solicitud son tres:
- Un tercero que no responde (caído, tope agotado, resultado desconocido) **no falla la orden**: cuenta como un intento, y recién el tercero la pasa a `FAILED` por agotamiento. En la solicitud, un cotizador caído sí la falla de inmediato, porque quien la pidió está esperando.
- Un rechazo definitivo (el cotizador o la pasarela responden que no) sí la falla de inmediato, con `QUOTER_REJECTED` o `PSP_REJECTED`: repetirlo no cambia nada.
- Con el breaker de un tercero abierto no se llama a nadie ni se falla la orden, y el intento **no cuenta**: se repite en la próxima vuelta. En la solicitud, el breaker abierto sí falla la orden de inmediato (Contratos §2).

Si en una vuelta una orden pasa de `CREATED` a `QUOTED` y la pasarela no responde, empieza de cero en `QUOTED` y se vuelve a tomar 30 minutos después; si en ese lapso venció la cotización, termina en `FAILED` por `QUOTE_EXPIRED`.

**En `ISSUING` el límite lo ponen los reintentos del outbox** (decidido el 5 dic 2026), no los 3 intentos de reconciliación. La reconciliación no consulta al emisor (decidido el 5 dic 2026): se asegura de que exista un mensaje activo y deja que el outbox reintente; la consulta la hace el servicio de emisión antes de emitir ([Contratos de API](../api/contratos.md), §5). Así hay un solo contador que lleva a la DLQ y a `REFUND_REQUIRED`.

**Cómo reclama el relay un mensaje** (decidido el 6 dic 2026): lo marca `IN_FLIGHT` con un `locked_until` y suelta la transacción antes de llamar al emisor, en lugar de mantener la fila bloqueada durante toda la llamada (hasta 10 s). Si el relay se cae, el mensaje vuelve a estar disponible al vencer `locked_until`. Un índice único parcial impide dos mensajes activos del mismo tipo para la misma orden (ver [Modelo de datos](../datos/modelo-de-datos.md)).

**Cómo cuenta los intentos el relay** (decidido el 6 dic 2026): los "5 reintentos" son una llamada inicial más 5 reintentos, es decir, 6 llamadas en total; tras la sexta que falle, el mensaje va a la DLQ y la orden a `REFUND_REQUIRED`. El intento se cuenta al reclamar el mensaje y se devuelve cuando no hubo una llamada real al emisor (breaker abierto, falla propia de infraestructura o error inesperado). Un error de negocio del emisor (`422`) no se reintenta: va directo a la DLQ. El relay consulta cada 1 s, reclama hasta 10 mensajes por vuelta y concede 30 s de `locked_until`. La orden pasa de `PAID` a `ISSUING` cuando el relay procesa el mensaje por primera vez, en la misma transacción que lee la placa y el documento cifrados. Cerrar el mensaje y cambiar la orden (`ISSUED`, o DLQ más `REFUND_REQUIRED`) es una sola transacción. Mientras no exista el servicio de emisión (ítem P-14), las órdenes pagadas en desarrollo agotan los reintentos y quedan en `REFUND_REQUIRED`.

**Endurecimiento del relay** (decidido el 6 dic 2026): (1) un relay rezagado no pisa a otro: reprogramar un mensaje (`Retry`, `Defer`) o mandarlo a la DLQ exige que siga en curso con el mismo número de intento con el que se reclamó; cerrar una emisión lograda no lo exige, porque la póliza ya existe. (2) Una placa o un documento que no se pueden descifrar son un error permanente: la orden pasa a `ISSUING`, el mensaje a la DLQ y la orden a `REFUND_REQUIRED`, sin llamar al emisor. Lo mismo vale para una orden pagada a la que se le borraron los datos personales (supresión): en vez de quedarse en `PAID` con el mensaje en la DLQ, pasa por `ISSUING` y termina en `REFUND_REQUIRED`, para que el operador devuelva el pago. (3) Si el orquestador se apaga en medio de la llamada al emisor, el intento no se gasta; si el emisor ya había respondido, el resultado se guarda igual. (4) Cada cambio de estado de un breaker se registra: `WARN` al abrirse, `INFO` al pasar a semiabierto y al cerrarse.

## Consecuencias
- **Buenas:** no se pierden compras por fallas pasajeras. No se duplican emisiones. Una caída del emisor no tumba el sistema. Todo lo atascado es visible.
- **Malas:** más piezas y más parámetros que ajustar y probar. Hay órdenes que quedan temporalmente en espera. Cada capa necesita sus propias pruebas.

## Criterios de reversión
- Si el cortacircuitos se abre con demasiada frecuencia por umbrales mal calibrados, se reajustan o se simplifica.
- Si la reconciliación genera carga excesiva sobre el emisor, se espacia o se limita.
- Si la DLQ acumula casos sin que operaciones los atienda, se revisa el proceso de atención antes de añadir más capas.
- Si en las pruebas de caos aparece una orden en `PAID` sin mensaje en el outbox, se agrega `PAID` a la reconciliación.
- Si en las pruebas de caos aparecen muchos pagos aprobados que llegan después de un `FAILED` por intentos agotados en `PAYMENT_PENDING`, se alarga el umbral de espera antes de rendirse.
- Si con el breaker abierto se acumulan mensajes en cola sin que nadie los vea, se agrega una alerta por la edad del mensaje más antiguo del outbox.
- Si los plazos de 2 s y 5 s cortan llamadas legítimas en las pruebas de caos, se alargan, cuidando que los 3 intentos del cotizador sigan cabiendo en el tope de 8 s.
