# Decisiones y renuncias

> Fuente: wiki del proyecto, página `/Decisiones/Decisiones-y-renuncias`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Registro de lo que se decidió y de lo que se dejó fuera. Si falta tiempo se recorta alcance funcional, no calidad: priorizar bien vale más que entregar todo a medias. Las decisiones de arquitectura de mayor peso tienen su propio [ADR](README.md).

## Renuncias (confirmadas)

| Renuncia | Motivo y alcance |
|---|---|
| App móvil y notificaciones al cliente, incluido el prototipo React Native opcional | Fuera del alcance construido. Tampoco se entregan el memorando ni las respuestas de arquitectura móvil: ver «Entregables del enunciado que no se entregan». |
| Telemetría vehicular opcional (validar vehículo activo antes de cotizar) | No se construye. Se menciona como extensión en [arc42](../arc42/arc42.md): si se usara, quedaría aparte del camino crítico de la compra. |
| Cancelación de órdenes por el cliente | No hay cancelación. Una orden en QUOTED cuya cotización vence (`valid_until`, 30 días) sin que se cree el pago pasa a FAILED. Una orden en PAYMENT_PENDING no vence por `valid_until`: espera el resultado de la pasarela y, si se atasca, la reconciliación la consulta. Quien quiera decidir después, recotiza con una orden nueva. |
| Interfaz de cliente final | El canal de venta es simulado; lo que se construye es la API y la consola del operador. |
| Peajes y asistencias | Contexto de la plataforma; no se construyen. |
| Datos y analítica | Contexto de la plataforma; no se construyen. |
| SQS en esta versión | La cola es el outbox en PostgreSQL. Ruta de crecimiento: el relay publica en SQS ([ADR-0001](0001-outbox-en-postgresql.md)). |
| Reembolsos automáticos | Una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona ([ADR-0003](0003-sin-reembolsos-automaticos.md)). |
| Redis o caché | Innecesario para el pico de 50 rps ([ADR-0001](0001-outbox-en-postgresql.md)). |
| Proveedor de identidad externo (OIDC) para la consola | Se deja como camino a producción; ahora se usa autenticación mínima propia ([ADR-0008](0008-autenticacion-de-la-consola.md)). |
| Enviar la creación del pago por el outbox | Se descartó en el [ADR-0011](0011-consistencia-del-circuito-de-pago.md) (opción B): obliga a rehacer los diagramas 1, 1a, 8a y 8b. Queda como camino si la pasarela real no ofrece idempotencia por referencia. |
| Protección de la rama `main` en GitHub | GitHub no aplica reglas de protección en repositorios privados de cuentas gratuitas. La disciplina la pone quien integra: todo cambio por rama y PR con CI en verde. Se activa si el repositorio pasa a público o a un plan de pago, o si se suma más gente. Ver [CONTRIBUTING.md](../../CONTRIBUTING.md). |
| Despliegue en AWS | No hay nada desplegado. Se entrega el diseño ([Operación en AWS](../operacion/operacion-en-aws.md)), el [costo anual](../operacion/costo-anual-aws.md) y el Terraform de la base RDS con su llave KMS (`infra/terraform`), validado con `terraform validate` el 7 dic 2026 y no aplicado. |
| Pruebas de carga y de caos sostenido | No se hicieron. Lo que hay son pruebas de caos puntuales con el simulador (`POST /chaos`) y el smoke de punta a punta; `tests/chaos` solo trae un README. Por eso los parámetros de resiliencia siguen sin medición (P-15). |
| Anexo B del simulador como comportamiento por defecto | El simulador arranca en camino feliz, con el cotizador al 5 % de error y 50 a 300 ms. Los fallos mínimos del Anexo B (10 % de webhooks duplicados, 5 % con formato inválido, cotizador de 100 ms a 3 s) están en el perfil opcional `annex-b` (`CHAOS_PROFILE=annex-b`), para que el smoke de punta a punta sea predecible. El timeout con póliza emitida se activa a pedido con `POST /chaos`. No se fija en 8 s porque el orquestador espera 10 s al servicio de emisión ([ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md)): con 8 s nunca llegaría al timeout. Detalle en [Contratos de API §6.5](../api/contratos.md). |
| Re-exportar todos los diagramas SVG de la wiki | Tras la auditoría técnica del 6 dic se revisaron los textos de 1b, 8e, 9e y CU-10 y solo se re-exportaron a la wiki los SVG de 8e, 9c y 9e. Los otros 21 SVG no se re-exportaron porque no se encontró el conversor que los generó. La fuente editable es `docs/diagramas/policy-sale-diagramas.drawio`; no se verificó que esos 21 reflejen los últimos cambios del `.drawio`. |

## Entregables del enunciado que no se entregan

Decisión del 7 dic 2026: el tiempo se concentra en el Bloque 1 (el código), el Bloque 4 (AWS, costos y operación), el reporte de IA y el video. Los Bloques 2, 3 y 5 no se alcanzan a hacer con la calidad que se pide y **no se entregan**. No hay contenido a medias que pueda leerse como un entregable.

| Entregable | Qué no hay | Consecuencia |
|---|---|---|
| Bloque 2: code review de repositorios de terceros (`review/`) | Fork de los 3 repositorios con su SHA, informe de hallazgos, comparación de los 3 stacks, PR en un fork, mensaje al desarrollador, checklist de PR con Definition of Done y filtro técnico para un senior fullstack | Tampoco hay pasada de IA sobre un repositorio ajeno (README §6.4) y no se abrió ningún PR contra un repositorio de terceros |
| Bloque 3: móvil (`mobile/`) | Memorando sobre `mauron85/react-native-background-geolocation`, respuestas de arquitectura móvil (offline first, batería, consumo de datos, distribución y permisos) y prototipo React Native | La decisión sobre la librería móvil no se toma aquí: sin evidencia del repositorio no se recomienda ni se descarta |
| Bloque 5: liderazgo (`lead/`) | Plan de 30, 60 y 90 días, ADR de lenguajes, conversación difícil, métricas de ingeniería y deuda técnica en lenguaje de negocio | La estimación del Bloque 1 con equipo de 5 existe (`docs/estimacion/P-22-estimacion-rango-y-supuestos.xlsx`), pero no se llevó a `lead/` |

## Decisiones tomadas

### Producto y proceso
- El nombre de la solución es **policy-sale** (venta de póliza).
- **FAILED:** la orden pasa a FAILED por pago rechazado, por cotización fallida o vencida, o por agotar los intentos de reconciliación en CREATED, QUOTED o PAYMENT_PENDING. El estado vive en el orquestador; el simulador solo provoca la falla.
- **Cotización:** se reintenta con backoff antes de pasar a FAILED (el cotizador falla cerca del 5 % y puede superar los 3 s).
- **Quién crea las órdenes:** un canal de venta simulado (o las pruebas) llama a `POST /orders` y consulta con `GET /orders/{id}`; no hay interfaz de cliente.
- **Flujo automático** (decidido el 5 dic 2026): `POST /orders` cotiza y crea el pago de una vez; no hay un paso en el que el cliente decida después. El enunciado define así el flujo y no pide cancelación ni espera de decisión.
- **Pagos tardíos o contradictorios:** un aviso sobre una orden en estado final (FAILED, ISSUED, REFUND_REQUIRED, REFUNDED) no cambia el estado y se registra. Si llega un pago aprobado sobre una orden FAILED, la orden pasa a REFUND_REQUIRED; es la única transición permitida desde FAILED. Un aviso sobre una orden en PAID o ISSUING (decidido el 5 dic 2026) también se registra, sin cambiar el estado, y responde 200.
- **Cierre del reverso:** al registrar el reverso manual (acción `mark-reversal`), la orden pasa de REFUND_REQUIRED a REFUNDED, con el operador y la fecha.
- **Operadores:** un único perfil, cargado por semilla; sin alta desde la consola.
- **Consola:** filtros por estado, fecha y placa o documento exactos; campos: id, estado, valor y fechas.
- **Borrado de datos personales (CU-10):** solo diseño, con la tabla de solicitudes `DELETION_REQUESTS` (ya en el [modelo de datos](../datos/modelo-de-datos.md)); no se construye endpoint ni pantalla.
- **Vigencia** (decidido el 5 dic 2026): el cotizador devuelve `validUntil` y el simulador lo fija a 30 días calendario (valor configurable). `valid_until` se valida solo antes de crear el pago; si venció, FAILED, y una cotización vencida no se reutiliza: se recotiza con una orden nueva. Un pago creado dentro de la vigencia y aprobado después igual se emite con el precio cotizado.
- Diagramas as-is y to-be cerrados, con 13 hallazgos y sus soluciones. UML (casos de uso, estados, dominio y 5 secuencias) y C4 incluidos. Ver [Diagramas](../architecture.md).
- **Ramas:** trunk-based, ramas cortas `tipo/descripcion-corta` y PR hacia `main` ([ADR-0009](0009-estrategia-de-ramas-y-de-integracion.md)). Ver [CONTRIBUTING.md](../../CONTRIBUTING.md).
- **Estilo del código y dependencias entre dominios** ([ADR-0004](0004-estilo-de-arquitectura-del-codigo.md), [ADR-0012](0012-dependencias-entre-dominios.md), decidido el 6 dic 2026): el orquestador se organiza por dominio con `domain`, `application` y `adapters`. La capa `application` de un dominio solo puede importar de otro puertos, tipos y errores, en una sola dirección y sin ciclos; ningún `domain` importa a otro dominio. La regla se vigila por revisión, no por una herramienta.

### API y consola
- **Estado hacia el cliente:** `GET /orders/{id}`; la consola se actualiza por SSE ([ADR-0010](0010-canal-de-actualizacion-de-la-consola.md), aceptada el 4 dic 2026).
- **Respuestas de `POST /orders`** (decidido el 5 dic 2026, detalle en [Contratos de API](../api/contratos.md)): espera a cotizar y a crear el pago con un tope de tiempo total de 8 s (decidido el 6 dic 2026, valor inicial sin medir); si se agota, responde `202` con el estado actual y la reconciliación continúa la orden. La `Idempotency-Key` es obligatoria (`400` si falta); la misma clave, en curso o ya terminada, devuelve siempre `202` con el estado actual de la orden (decidido el 6 dic 2026); la misma clave con otro cuerpo devuelve `422`. Si un tercero está caído, la orden pasa de inmediato a FAILED y el cliente recibe `202` con ese estado. Una clave de API del canal de venta en la cabecera `X-Api-Key`, con `401` si falta o es inválida (decidido el 6 dic 2026).
- **Errores y trazabilidad:** un solo formato de error, *Problem Details* (RFC 9457) con `code` y `correlationId`; cabecera `X-Correlation-Id`.
- **Operador:** se autentica con usuario y credencial; el nombre se toma de la sesión autenticada y se guarda como `OPS_ACTIONS.operator_id` (tabla `OPERATORS`). La cabecera `X-Operator` ya no es fuente de identidad ([ADR-0008](0008-autenticacion-de-la-consola.md)).
- **Sesión del operador** (decidido el 6 dic 2026): token firmado sin estado, con vencimiento corto, en cookie `httpOnly`; sin tabla de sesiones ([ADR-0008](0008-autenticacion-de-la-consola.md)).
- **Acciones del operador** (decidido el 6 dic 2026, implementado): `POST /orders/{id}/actions` con `retry-issue` o `mark-reversal` y un motivo obligatorio, solo desde REFUND_REQUIRED; cada acción queda en `OPS_ACTIONS` con el operador. Detalle en [Contratos de API §4](../api/contratos.md).
- **Solicitud inválida:** el servicio de emisión la devuelve como `ErrorDeNegocio`, sin reintento; se mantienen los cuatro resultados tipados del ADR-0002.
- **Control del caos:** `POST /chaos` en el simulador. Permite activar caída del emisor, «timeout pero sí emitió», porcentaje de duplicados y de avisos con formato inválido, pago rechazado y cotización fallida o con respuesta ilegible. El perfil opcional `annex-b` (`CHAOS_PROFILE`) reúne los fallos mínimos del Anexo B. El simulador publica el puerto 8081 solo en la máquina local (`127.0.0.1:8081`) para que el evaluador lo llame (decidido el 5 dic 2026).
- **Simulador:** en Go.

### Datos
- **Placa y documento:** se guardan cifrados, con hash para búsqueda y versión enmascarada para mostrar y para los registros ([ADR-0007](0007-proteccion-de-placa-y-documento.md)).
- **ORDERS** guarda `vehicle_year`, `vehicle_type` (agregado el 5 dic 2026), `city_code`. El hash con clave del documento queda solo en `document_hash` (se quitó `customer_ref`, el 6 dic 2026).
- **Cola:** tabla outbox en PostgreSQL con el relay dentro del orquestador; sin caché ni Redis. El relay marca el mensaje `IN_FLIGHT` con `locked_until` y suelta la transacción antes de llamar al emisor; un índice único parcial impide dos mensajes activos del mismo tipo por orden (decidido el 6 dic 2026).
- **Referencia al emisor:** `externalRef` es el `orderId`; no hay columna `external_ref` (decidido el 6 dic 2026).
- **Idempotencia:** la misma `Idempotency-Key` devuelve siempre `202` con el estado actual de la orden; no se guarda la respuesta y `IDEMPOTENCY_KEYS` lleva `created_at` (decidido el 6 dic 2026).
- **Avisos de la pasarela:** `WEBHOOK_EVENTS` guarda `order_id`, `provider_payment_id`, `provider_event_id` (único), `received_at` y `outcome` (`APPLIED`, `PENDING`, `IGNORED`), que reemplaza a `processed`; un aviso con `orderId` inexistente queda solo en el log (decidido el 6 dic 2026).
- **Sesión del operador:** token firmado sin estado, con vencimiento corto, en cookie `httpOnly`; sin tabla de sesiones (decidido el 6 dic 2026, [ADR-0008](0008-autenticacion-de-la-consola.md)).
- **Fechas:** se agregan fechas de creación y actualización a `QUOTES`, `PAYMENTS` y `OUTBOX_MESSAGES`, para auditoría y trazabilidad.
- **Intentos de reconciliación:** se registran como eventos `RECONCILIATION_ATTEMPT` en `ORDER_EVENTS`, sin columna contador; cuentan desde que la orden entró a su estado actual.
- **Migraciones:** archivos SQL numerados que aplica el orquestador al arrancar, con una tabla de control; sin herramienta externa.
- **Habeas data:** el borrado cubre PostgreSQL y los backups, con una tabla de solicitudes de borrado.
- **`SEARCH_HASH_KEY`:** no se rota hasta que exista el procedimiento de recálculo de hashes (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).

### Resiliencia
- **Circuito de pago** (decidido el 5 dic 2026, [ADR-0011](0011-consistencia-del-circuito-de-pago.md)): el orquestador envía su `orderId` como referencia al crear el pago; la pasarela es idempotente por esa referencia y se puede consultar por `orderId`; los avisos se ligan a la orden por `orderId` y se detectan duplicados por `eventId`; un aviso con `orderId` inexistente se registra y responde 200.
- **Reconciliación:** cubre los cuatro estados no finales: CREATED (volver a cotizar), QUOTED (recrear el pago con la misma referencia si la cotización sigue vigente; si venció, FAILED), PAYMENT_PENDING (consultar el pago a la pasarela) e ISSUING (asegurar un mensaje pendiente en el outbox; el servicio de emisión consulta al emisor antes de emitir). Se mantienen las cuatro en P-15, sin recorte.
- **Intentos agotados** (decidido el 5 dic 2026, [ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md)): al agotarse los 3 intentos de reconciliación, CREATED, QUOTED y PAYMENT_PENDING pasan a FAILED. Un pago aprobado que llegue después sobre esa FAILED la pasa a REFUND_REQUIRED. En ISSUING el límite lo ponen los 5 reintentos del outbox (no los 3 intentos): al agotarse, DLQ y REFUND_REQUIRED.
- **Circuit breaker** (decidido el 5 dic 2026, [ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md)): uno por tercero (cotizador, pasarela y emisor), con los mismos valores. Con el emisor el mensaje queda en cola; con el cotizador y la pasarela la orden pasa de inmediato a FAILED.
- **Parámetros** (valores de partida del 4 dic 2026, sin medición; detalle en [ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md)): espera máxima hacia el emisor de 10 s; 5 reintentos con espera de 1, 2, 4, 8 y 16 s y jitter de ±20 %; circuit breaker que se abre tras 5 fallos seguidos, prueba a los 30 s y se cierra tras 2 éxitos; reconciliación cada 5 min sobre órdenes sin cambio de estado por más de 30 min (el umbral del SLO), en lotes de 50 y con 3 intentos en CREATED, QUOTED y PAYMENT_PENDING antes de FAILED.
- **Primer cuello de botella:** el emisor legado; se detecta por la edad del mensaje más antiguo del outbox.

### Infraestructura y seguridad
- **AWS:** ECS Fargate (orquestador, emisión y consola); RDS PostgreSQL Multi-AZ con cifrado KMS; ALB con WAF; emisión privada. Región us-east-1 y Multi-AZ. Es el diseño objetivo: nada está desplegado.
- **IaC:** Terraform para la base RDS y su llave KMS (`infra/terraform`); validado con `terraform validate` el 7 dic 2026 y no aplicado.
- **Secretos:** Secrets Manager con rotación; webhooks HMAC con doble secreto; llave KMS con rotación anual.
- **Objetivos de calidad (SLO):** disponibilidad de `POST /orders` 99,9 %; de PAID a ISSUED en menos de 5 minutos al 99 %; 0 órdenes atascadas más de 30 minutos.
- **Escala:** 10.000 órdenes al día y picos de 50 rps, argumentado en [arc42 §10](../arc42/arc42.md).

### Calidad del código y de la cadena de entrega
- **Cobertura mínima en el CI de Go:** 60 % en el orquestador y 65 % en el simulador, fijados midiendo sin base de datos (61,0 % en el orquestador). Desde el 7 dic el job de Go también levanta PostgreSQL 17 y el orquestador mide 82,8 % en local; los umbrales no se subieron y se suben cuando la cobertura del CI lo justifique.
- **Análisis estático y vulnerabilidades:** `staticcheck` y `govulncheck` en cada pull request de Go, con versiones fijadas.
- **Dependencias:** Dependabot semanal para Go, NuGet, npm, Docker y GitHub Actions, con los cambios menores y de parche agrupados. En la consola ignora los saltos mayores de TypeScript, porque `typescript-eslint` aún no soporta TypeScript 7.
- **Node 26:** la consola y el CI usan Node 26 (`engines` en `console/package.json`).
- **Política de seguridad:** `SECURITY.md` pide reportar por el canal privado de GitHub y deja claro que no hay versiones publicadas, solo `main`.

## Pendiente

- Recalibrar los parámetros de resiliencia y el tope de 8 s de `POST /orders` con las pruebas de caos (P-15).
- Valores de `vehicle_type` (`CAR`, `MOTORCYCLE`, `TRUCK`), `currency` (`COP`) y la precisión `NUMERIC(14,2)`: son provisionales hasta que exista el contrato del cotizador real.
