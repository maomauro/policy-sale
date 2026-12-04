# ADR-0001: Outbox en PostgreSQL como cola; sin Redis ni caché

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0001-Outbox-en-PostgreSQL`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Cuando una orden cambia de estado, hay que avisar a otras partes del sistema (publicar un evento) y reintentar las llamadas a terceros que fallan, sin perder mensajes ni repetir efectos. El problema clásico es guardar el cambio en la base de datos y fallar justo antes de publicar el evento, o al revés.

La escala de referencia es baja: 10.000 órdenes al día, con picos de 50 solicitudes por segundo.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Broker externo (un servicio de colas como Amazon SQS) | Escala mejor y desacopla quien publica de quien consume | Más piezas que operar. Al estar separado de la base, vuelve el riesgo de guardar sin publicar |
| B. Redis (almacén en memoria) como cola o caché | Rápido y sencillo | Crea una segunda fuente de verdad que puede quedar desincronizada de la base |
| **C. Tabla outbox en PostgreSQL** | El estado y el evento se guardan juntos o no se guarda ninguno. Menos componentes | La cola comparte recursos con la base. Hay que limpiar la tabla |

## Decisión
Opción C. El "outbox" es una tabla en PostgreSQL donde se anota cada evento pendiente en la **misma transacción** que el cambio de estado, de modo que ambos se confirman o ambos se descartan. Un proceso aparte, el **relay**, lee esa tabla y entrega los eventos. No se usa Redis ni caché.

## Consecuencias
- **Buenas:** no se pierden eventos ni quedan desfasados respecto al estado. Hay menos componentes que operar. Existe una ruta de crecimiento: el relay puede enviar a SQS si la carga lo exige.
- **Malas:** la entrega es "al menos una vez", o sea que un evento puede llegar repetido, y quien lo reciba debe tolerarlo (ser **idempotente**: procesarlo dos veces da el mismo resultado que una). La cola carga la base de datos. La tabla se debe purgar. El relay añade algo de latencia.

## Criterios de reversión
- Si el retraso del relay supera de forma sostenida el objetivo de latencia definido, se pasa el relay a SQS.
- Si la carga de la outbox degrada las consultas de negocio en PostgreSQL, se separa la cola.
- Si aparecen varios consumidores independientes de los mismos eventos, se reevalúa un broker.
