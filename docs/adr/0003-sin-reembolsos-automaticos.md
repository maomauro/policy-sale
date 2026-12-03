# ADR-0003: Sin reembolsos automáticos

> Fuente: wiki del proyecto, página `/Decisiones/ADR-0003-Sin-reembolsos-automaticos`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: aceptada.

## Contexto
Una orden puede quedar pagada pero sin emisión confirmada (por ejemplo, tras un timeout del emisor).

## Decisión
No reembolsar automáticamente. La orden pasa a REFUND_REQUIRED y un operador decide, con evidencia y auditoría.

## Alternativas
Reembolso automático: riesgo de devolver dinero de una póliza que sí se emitió.

## Consecuencias
Intervención humana en un caso poco frecuente; se evita el error más costoso (reembolsar algo emitido).
