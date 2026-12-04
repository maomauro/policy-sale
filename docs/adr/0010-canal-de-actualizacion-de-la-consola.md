# ADR-0010: Canal de actualización de la consola

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0010-Canal-de-actualizacion-de-la-consola`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Propuesta · **Fecha:** 4 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
La consola muestra el estado de las órdenes y debe reflejar los cambios sin que el operador recargue la página (secuencias 8a y 8e). Los diagramas y "Decisiones y renuncias" ya dan por hecho el uso de SSE, pero no había un ADR que lo respaldara. Esta propuesta lo deja por escrito para confirmarlo o cambiarlo.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Consulta periódica (polling) a `GET /orders` y `GET /orders/{id}` | La más simple; sin conexiones abiertas; usa la API que ya existe | Retraso hasta el siguiente ciclo; peticiones repetidas aunque no haya cambios |
| **B. SSE (Server-Sent Events)** | El servidor envía los cambios apenas ocurren; unidireccional y más simple que WebSocket; el navegador se reconecta solo | Una conexión abierta por consola; hay que fijar el formato del evento |
| C. WebSocket | Comunicación en ambos sentidos | Más complejo; la consola no necesita enviar nada por ese canal |

## Decisión (propuesta)
Opción B, que es lo que ya muestran los diagramas. Pendiente de confirmación.

## Consecuencias
- **Buenas:** la consola se actualiza al instante y sin peticiones repetidas.
- **Malas:** hay una conexión abierta por consola; hay que probar la reconexión y definir el formato del evento (ver [Contratos de API](../api/contratos.md)).

## Criterios de reversión
- Si el tiempo obliga a recortar alcance, se pasa a la opción A, que usa solo la API existente.
- Si un proxy o balanceador corta las conexiones largas y no se resuelve, se pasa a la opción A.
