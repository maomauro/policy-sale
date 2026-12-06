# Casos de uso

> Fuente: wiki del proyecto, página `/Arquitectura/Casos-de-uso`. Sincronizado el 2026-12-05. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador. En la wiki cada caso de uso se enlaza a su historia de usuario en el tablero del proyecto.

| ID | Caso de uso | Actor | Resultado esperado |
|---|---|---|---|
| CU-01 | Crear una orden de póliza | Cliente (app móvil, no se construye) | Orden en CREATED, idempotente por clave (la `Idempotency-Key` es obligatoria y se guarda junto con la orden en la misma transacción) |
| CU-02 | Cotizar | Orquestador | Orden en QUOTED con `valid_until`; reintento si el cotizador falla |
| CU-03 | Iniciar el pago | Orquestador | Orden en PAYMENT_PENDING (la pasarela responde 202) |
| CU-04 | Recibir confirmación de pago | Pasarela (webhook) | Orden en PAID o FAILED; duplicados y desorden tolerados. El aviso se liga a la orden por `orderId` y el duplicado se detecta por `eventId`; un aviso adelantado (orden aún en QUOTED) queda pendiente y se reaplica. Un aviso sobre una orden en estado final no cambia el estado: se registra, y un pago aprobado sobre una orden FAILED la pasa a REFUND_REQUIRED |
| CU-05 | Emitir la póliza | Orquestador / servicio de emisión | Orden en ISSUED, o resultado tipado de error |
| CU-06 | Reconciliar órdenes atascadas | Job interno | Estado real de las órdenes no finales atascadas: CREATED, se vuelve a cotizar; QUOTED, se recrea el pago con la misma referencia, o pasa a FAILED si la cotización venció; PAYMENT_PENDING, se consulta a la pasarela por `orderId`; ISSUING, se asegura de que haya un mensaje pendiente en el outbox (el servicio de emisión consulta al emisor por `externalRef` antes de emitir). Cada intento queda registrado como evento |
| CU-07 | Consultar y filtrar órdenes | Operador | Lista y detalle con línea de tiempo. Filtros: estado, fecha y placa o documento exactos. Campos de la lista: id, estado, valor y fechas |
| CU-08 | Reintentar o marcar una orden | Operador autenticado | Acción auditada con el operador de la sesión autenticada (ver ADR-0008). Al registrar el reverso manual, la orden pasa de REFUND_REQUIRED a REFUNDED |
| CU-09 | Inyectar caos en los simuladores | Evaluador (demo) | Fallos controlados con `POST /chaos` |
| CU-10 | Solicitar borrado de datos personales | Operador (por solicitud del titular) | Solicitud registrada y ejecutada (habeas data). Solo diseño: no se construye endpoint ni pantalla |
| CU-11 | Iniciar sesión | Operador | Sesión autenticada (ADR-0008). Un único perfil de operador, cargado al inicio por semilla |
| CU-12 | Consultar el estado de una orden | Cliente (app móvil, no se construye) | Estado actual con `GET /orders/{id}` |

Diagramas relacionados: [architecture.md](architecture.md).
