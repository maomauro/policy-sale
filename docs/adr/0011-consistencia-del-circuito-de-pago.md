# ADR-0011: Consistencia del circuito de pago

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0011-Consistencia-del-circuito-de-pago`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 5 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Al revisar el circuito de punta a punta (cotizar, cobrar, recibir el webhook y emitir) aparecieron dos huecos en el tramo del pago:

1. **Webhook adelantado.** La pasarela responde `202` y confirma después por webhook, pero el aviso puede llegar antes de que el orquestador termine de procesar esa respuesta. En ese momento el pago todavía no existe en la base y el aviso no se puede ligar a una orden por el identificador del pago.
2. **Caída en medio del cobro.** Si el orquestador cae justo después de que la pasarela acepta el pago y antes de guardar `PAYMENT_PENDING`, la orden queda en `QUOTED` con un pago vivo en la pasarela. La reconciliación solo cubría `PAYMENT_PENDING` e `ISSUING`, así que nadie la recogía.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Dejar el flujo como estaba | Sin cambios | Deja los dos huecos: avisos sin orden conocida y órdenes huérfanas en `QUOTED` |
| B. Enviar también la creación del pago por el outbox, como la emisión | Cierra ambos huecos de raíz y es coherente con el [ADR-0001](0001-outbox-en-postgresql.md) | Obliga a rehacer las páginas 1, 1a, 8a y 8b de los diagramas y a cambiar cuándo responde `POST /orders`; el tiempo disponible no lo permite |
| **C. Referencia `orderId` y reconciliación ampliada** | Cambios pequeños; el diagrama se mantiene; cierra ambos huecos | Depende de que la pasarela sea idempotente por referencia y consultable por `orderId` |

## Decisión
Opción C. Cinco reglas:

1. **Referencia al pagar.** Al crear el pago, el orquestador envía su `orderId` como referencia. La pasarela la trata como clave de idempotencia: la misma referencia devuelve el mismo pago, no uno nuevo.
2. **El webhook se liga a la orden por `orderId`**, que la pasarela devuelve en cada aviso junto con `eventId`, `paymentId` y el estado. El duplicado se detecta por `eventId` (`provider_event_id` único). La regla de negocio se mantiene: repetir el mismo estado sobre el mismo pago nunca cambia la orden. Un aviso con un `orderId` inexistente se registra, responde `200` y queda en el log para revisión.
3. **Webhook adelantado.** Si llega mientras la orden sigue en `QUOTED`, se guarda como pendiente, ligado a su orden, y se reaplica cuando la orden llega a `PAYMENT_PENDING`.
4. **Reconciliación ampliada a los cuatro estados no finales** (`CREATED`, `QUOTED`, `PAYMENT_PENDING` e `ISSUING`), con la acción de cada uno. El detalle está en el [ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md).
5. **Red de seguridad.** Un pago aprobado sobre una orden en `FAILED` la pasa a `REFUND_REQUIRED` para reverso manual ([ADR-0003](0003-sin-reembolsos-automaticos.md)). No cambia.

**Vigencia de la cotización** (precisión del 5 dic 2026): `valid_until` se revisa solo antes de crear el pago. Un pago creado dentro de la vigencia se emite con el precio cotizado aunque se apruebe después; la orden en `PAYMENT_PENDING` no vence por `valid_until`.

Condiciones sobre la pasarela: debe ser **idempotente por referencia** y debe permitir **consultar un pago por `orderId`**. En el simulador se cumplen porque se construye aquí; con una pasarela real serían requisitos del contrato.

Los avisos y la reconciliación convergen con el bloqueo optimista de `ORDERS.version`: si dos procesos tocan la misma orden a la vez, uno reintenta sobre el estado ya actualizado.

## Consecuencias
- **Buenas:** cada punto de falla identificado del circuito tiene una salida. Un aviso adelantado se liga a su orden. Una orden huérfana en `QUOTED` o `CREATED` se recupera sola. El diagrama principal casi no cambia.
- **Malas:** la reconciliación cubre cuatro estados y no dos, así que P-15 crece. Una orden atascada puede tardar hasta 30 minutos en recuperarse, por el umbral. Un cliente que paga después de que su orden ya estaba en `FAILED` (por ejemplo, la orden pasó a `FAILED` al agotar los intentos de reconciliación en `PAYMENT_PENDING` y la pasarela aprobó el pago después) termina en un reverso manual. Una pasarela real tendría que ofrecer las dos condiciones.

## Criterios de reversión
- Si la pasarela real no ofrece idempotencia por referencia o consulta por `orderId`, se pasa a la opción B.
- Si en las pruebas de caos la reconciliación de `QUOTED` genera pagos duplicados, se pasa a la opción B.
