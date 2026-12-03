# ADR-0001: Outbox en PostgreSQL como cola; sin Redis ni caché

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0001-Outbox-en-PostgreSQL`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: aceptada.

## Contexto
Hay que publicar eventos y reintentar llamadas a terceros sin perder mensajes ni duplicar efectos. La escala de referencia es baja (10.000 órdenes al día, picos de 50 rps).

## Decisión
Usar una tabla outbox en PostgreSQL, escrita en la misma transacción que el cambio de estado, y un relay que la procesa. No se usa Redis ni caché.

## Alternativas
- Broker externo (SQS u otro): más piezas para operar sin necesidad a esta escala.
- Redis como cola o caché: segunda fuente de verdad, riesgo de inconsistencias.

## Consecuencias
- Atomicidad entre estado y evento.
- Menos componentes que operar.
- Ruta de crecimiento: relay hacia SQS si la carga lo exige.
