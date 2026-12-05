# ADR-0005: Estrategia de resiliencia ante fallas de terceros

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0005-Resiliencia-ante-fallas-de-terceros`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 5 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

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
- **Circuit breaker (cortacircuitos) hacia el emisor:** si el emisor falla de forma repetida, se deja de llamarlo por un tiempo. La compra no se pierde: queda encolada y observable.
- **Reconciliación:** un proceso periódico detecta órdenes atascadas y **consulta al tercero por la referencia de la orden antes de reintentar**. Si la póliza ya existe, se registra; si no, se reintenta. Un timeout nunca autoriza a reemitir.
- Los reintentos se apoyan en el outbox de la ADR-0001. Si la emisión falla de forma definitiva con el pago aprobado, aplica la ADR-0003.

### Valores de partida (fijados el 4 dic 2026)
Son valores iniciales, sin medición. Se recalibran con las pruebas de caos (ítem P-15 del backlog).

| Parámetro | Valor |
|---|---|
| Espera máxima por llamada al emisor | 10 s |
| Reintentos antes de la DLQ | 5, con espera de 1, 2, 4, 8 y 16 s y jitter de ±20 % |
| Circuit breaker hacia el emisor | Se abre tras 5 fallos seguidos; prueba a los 30 s; se cierra tras 2 éxitos |
| Reconciliación | Cada 5 min; órdenes no finales sin cambio de estado más de 30 min (el umbral del SLO); lotes de 50 |
| Intentos de reconciliación antes de REFUND_REQUIRED | 3 |

### Reconciliación por estado (decidido el 5 dic 2026)
La reconciliación cubre cuatro estados no finales. Cada estado tiene su propia acción, siempre consultando antes de actuar:

| Estado | Acción |
|---|---|
| `CREATED` | Volver a cotizar; el cotizador no tiene efectos secundarios |
| `QUOTED` | Si la cotización sigue vigente, recrear el pago con la misma referencia (`orderId`), que la pasarela no duplica; si ya venció, la orden pasa a `FAILED` |
| `PAYMENT_PENDING` | Consultar el estado del pago a la pasarela por `orderId` y aplicarlo como un evento de pago |
| `ISSUING` | Consultar al emisor por `externalRef`; si no emitió, reintentar por el outbox; si se agotan los reintentos, DLQ y `REFUND_REQUIRED` |

**`PAID` no tiene acción de reconciliación propia** (decidido el 5 dic 2026). El pago aprobado y el mensaje de emisión se guardan en la misma transacción (outbox), así que una orden no puede quedar en `PAID` sin su mensaje. Una orden detenida en `PAID` (relay parado, circuit breaker abierto) la cubre el outbox con sus reintentos y la DLQ, que termina en `REFUND_REQUIRED`. Sí cuenta en el indicador y la alerta de órdenes atascadas, para que sea visible.

Cada intento queda registrado como un evento `RECONCILIATION_ATTEMPT` en `ORDER_EVENTS`, con la fecha y la respuesta del tercero, y los intentos de una orden se cuentan contando esos eventos. Así se puede ver el patrón de una orden atascada y distinguir una caída del tercero de un problema de la orden. Las razones de esta ampliación están en el [ADR-0011](0011-consistencia-del-circuito-de-pago.md).

Qué pasa cuando se agotan los intentos en `CREATED`, `QUOTED` y `PAYMENT_PENDING`: por definir al implementar. Propuesta: `CREATED` y `QUOTED` pasan a `FAILED`; `PAYMENT_PENDING` se mantiene y queda visible como orden atascada en la alerta del SLO.

## Consecuencias
- **Buenas:** no se pierden compras por fallas pasajeras. No se duplican emisiones. Una caída del emisor no tumba el sistema. Todo lo atascado es visible.
- **Malas:** más piezas y más parámetros que ajustar y probar. Hay órdenes que quedan temporalmente en espera. Cada capa necesita sus propias pruebas.

## Criterios de reversión
- Si el cortacircuitos se abre con demasiada frecuencia por umbrales mal calibrados, se reajustan o se simplifica.
- Si la reconciliación genera carga excesiva sobre el emisor, se espacia o se limita.
- Si la DLQ acumula casos sin que operaciones los atienda, se revisa el proceso de atención antes de añadir más capas.
- Si en las pruebas de caos aparece una orden en `PAID` sin mensaje en el outbox, se agrega `PAID` a la reconciliación.
