# ADR-0005: Estrategia de resiliencia ante fallas de terceros

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0005-Resiliencia-ante-fallas-de-terceros`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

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
- **Reconciliación:** un proceso periódico detecta órdenes atascadas y **consulta al emisor por la referencia de la orden antes de reintentar**. Si la póliza ya existe, se registra; si no, se reintenta. Un timeout nunca autoriza a reemitir.
- Los reintentos se apoyan en el outbox de la ADR-0001. Si la emisión falla de forma definitiva con el pago aprobado, aplica la ADR-0003.
- Los valores concretos (esperas, cantidad de reintentos, umbrales del cortacircuitos, minutos para considerar una orden atascada) quedan por definir en el ítem P-15 del backlog (Azure Boards) y se documentan cuando se fijen.

## Consecuencias
- **Buenas:** no se pierden compras por fallas pasajeras. No se duplican emisiones. Una caída del emisor no tumba el sistema. Todo lo atascado es visible.
- **Malas:** más piezas y más parámetros que ajustar y probar. Hay órdenes que quedan temporalmente en espera. Cada capa necesita sus propias pruebas.

## Criterios de reversión
- Si el cortacircuitos se abre con demasiada frecuencia por umbrales mal calibrados, se reajustan o se simplifica.
- Si la reconciliación genera carga excesiva sobre el emisor, se espacia o se limita.
- Si la DLQ acumula casos sin que operaciones los atienda, se revisa el proceso de atención antes de añadir más capas.
