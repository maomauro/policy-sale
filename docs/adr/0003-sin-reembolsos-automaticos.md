# ADR-0003: Sin reembolsos automáticos

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0003-Sin-reembolsos-automaticos`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

**Estado:** Aceptada · **Fecha:** 3 dic 2026 · **Actualizada:** 5 dic 2026 · **Responsable:** Edgar Mauricio Cifuentes Acosta

## Contexto
Una orden puede quedar **pagada pero sin póliza confirmada**. Ocurre, por ejemplo, cuando el emisor legado no responde a tiempo (un *timeout*, o sea una espera que se agota) y no se sabe si la póliza se emitió o no. Hay dinero cobrado al cliente y un resultado incierto.

## Opciones consideradas

| Opción | Pros | Contras |
|---|---|---|
| A. Reembolso automático | Rápido para el cliente; no requiere intervención | Puede devolver dinero de una póliza que sí se emitió: pérdida directa y póliza activa sin pago |
| B. Reintentar la emisión sin límite | No se pierde la venta | Puede emitir dos veces la misma póliza; deja órdenes atascadas sin salida |
| **C. Marcar la orden y decide un operador** | Se evita el error más costoso; queda evidencia y responsable de la decisión | Requiere intervención humana y puede tardar |

## Decisión
Opción C. Si el pago fue aprobado y la emisión falla de forma definitiva, la orden pasa al estado **REFUND_REQUIRED** (reembolso requerido). Un operador revisa la evidencia registrada en la línea de tiempo de la orden, que incluye la consulta previa del servicio de emisión al emisor, y decide. La consola no consulta al emisor por su cuenta: solo el servicio de emisión lo hace. Cada decisión queda registrada con quién la tomó y cuándo (**auditoría**). El sistema nunca devuelve dinero por sí solo. Cuando el operador registra el reverso manual, la orden pasa a **REFUNDED**.

## Consecuencias
- **Buenas:** se evita reembolsar una póliza que sí se emitió. Hay trazabilidad de cada decisión. La orden queda visible para operaciones.
- **Malas:** el cliente puede esperar más por su reembolso. Depende de que haya alguien atendiendo la cola de casos. Es una tarea manual, aunque poco frecuente.

## Criterios de reversión
- Si los casos en REFUND_REQUIRED se vuelven frecuentes y la consulta previa del servicio de emisión da resultados confiables, se evalúa automatizar los casos sin ambigüedad.
- Si el tiempo de espera del cliente supera lo aceptable para el negocio, se revisa el proceso de atención.
