# ADR-0006: Idempotencia en las fronteras del sistema

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0006-Idempotencia-en-las-fronteras`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 6 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Una misma operación puede llegar más de una vez: el usuario hace doble clic, la aplicación reintenta tras una falla de red, la pasarela de pagos reenvía el mismo aviso o el sistema reintenta hacia el emisor. Si cada repetición se procesa como algo nuevo, se cobra dos veces o se emiten dos pólizas.

Una operación **idempotente** es la que, repetida varias veces, deja el mismo resultado que si se hubiera hecho una sola. Además, los avisos de la pasarela pueden llegar **fuera de orden**, por ejemplo la aprobación antes de que la orden termine de guardarse.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Sin idempotencia: confiar en que no se repite | Cero trabajo adicional | Cobros y emisiones duplicadas en cuanto hay una falla de red o un reenvío |
| B. Solo en la entrada de órdenes | Evita compras duplicadas del usuario; sencilla | No cubre los avisos repetidos de la pasarela ni los reintentos hacia el emisor |
| **C. En todas las fronteras** | Cubre cada punto donde una operación puede repetirse | Más piezas: almacenar claves y restricciones de unicidad, y más pruebas |

## Decisión
Opción C, con un mecanismo en cada frontera:
- **Entrada de órdenes:** la creación de una orden acepta una **clave de idempotencia** enviada por quien llama (`Idempotency-Key`), que es obligatoria: si falta, la respuesta es `400`. Si llega la misma clave otra vez con el mismo cuerpo, no se crea otra orden: se devuelve `202` con el estado actual de la orden (decidido el 6 dic 2026; no se guarda una respuesta, se lee la orden). Detalles decididos el 5 dic 2026:
  - La clave y la orden `CREATED` se guardan en la **misma transacción**, antes de llamar a cualquier tercero. Así la clave ya existe aunque la primera solicitud siga trabajando.
  - Si la misma clave llega mientras la primera solicitud sigue en curso, recibe `202` con el estado actual de la orden, sin error.
  - Si llega la misma clave con un cuerpo distinto (se compara el `request_hash`), la respuesta es `422`.
  - Cada clave guarda su fecha de creación (`created_at`), para poder purgarlas por antigüedad.
- **Avisos de la pasarela de pagos:** cada aviso se identifica por su `eventId` (`provider_event_id`, único) y se descarta si ya se procesó; se liga a la orden por `orderId` (ver [ADR-0011](0011-consistencia-del-circuito-de-pago.md)). Los avisos fuera de orden se toleran: una orden solo avanza hacia estados posteriores y un aviso tardío no la hace retroceder.
- **Emisión:** el emisor se llama con la **referencia de la orden** como identificador. Antes de emitir, en cada intento, el servicio de emisión consulta si ya existe y no reemite si es así (ver ADR-0005).
- **Cola de emisión:** una orden no puede tener dos mensajes activos del mismo tipo en el outbox; lo impide un índice único parcial (ver [Modelo de datos](../datos/modelo-de-datos.md)).
- Las restricciones de unicidad se aplican en PostgreSQL, para que las proteja la base y no solo el código.
- El tiempo que se conservan las claves queda por definir y se documenta cuando se fije.

## Consecuencias
- **Buenas:** no hay cobros ni emisiones duplicadas por repeticiones. El comportamiento es predecible ante reenvíos y fallas de red.
- **Malas:** hay que almacenar y limpiar claves. Quien consuma el servicio debe enviar la clave. Cada frontera necesita sus pruebas de repetición y de orden alterado.

## Criterios de reversión
- Si la tabla de claves crece de forma que afecte el rendimiento, se define una política de purga por antigüedad.
- Si se detectan duplicados que escapan a estos mecanismos, se revisa la frontera que falló antes de añadir más.
