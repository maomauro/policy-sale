# Arquitectura (arc42)

> Fuente: wiki del proyecto, página `/Arquitectura/arc42`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador. Las secciones marcadas como pendientes se completan durante el desarrollo.

## 1. Introducción y objetivos
Vender pólizas de seguro de vehículos de punta a punta: cotizar, cobrar y emitir, sin perder ni duplicar órdenes aunque los terceros fallen. Los terceros son un cotizador inestable, una pasarela de pago asíncrona y un emisor legado lento.

Objetivos de calidad prioritarios: consistencia de las órdenes, resiliencia ante fallos de terceros, trazabilidad y operabilidad.

## 2. Restricciones
- Emisor legado con latencia alta y resultado ambiguo en timeout.
- La pasarela responde 202 y confirma por webhook firmado, con duplicados y fuera de orden.
- Datos personales sujetos a la Ley 1581 de 2012 (habeas data).
- Una sola base de datos (PostgreSQL); sin Redis ni caché por decisión (ADR-0001).
- Versiones base, revisadas el 4 dic 2026: Go 1.27, .NET 10 (LTS), Node 26 (LTS) y PostgreSQL 17. Se actualizan en los Dockerfile, el `docker-compose.yml` y el CI.

## 3. Contexto y alcance
policy-sale orquesta la venta de una póliza. Habla con dos actores y tres terceros:
- **Cliente (app o canal de venta):** crea y consulta órdenes por HTTPS con JSON. La app del cliente no se construye.
- **Operador:** revisa órdenes y actúa sobre las atascadas desde la consola.
- **Cotizador (simulado):** el orquestador le pide la cotización de cada orden.
- **Pasarela de pagos (simulada):** el orquestador inicia el cobro y la pasarela avisa el resultado por webhook firmado.
- **Emisor legado (simulado):** la emisión pasa siempre por el servicio de emisión, que lo consulta por referencia.
- **Servicio de telemetría:** validación opcional del vehículo; no se construye.

Los contratos de cada interfaz están en [Contratos de API](../api/contratos.md). Los diagramas C4 de contexto y contenedores están en [Arquitectura](../architecture.md).

## 4. Estrategia de solución
- Orquestador con máquina de estados explícita: CREATED → QUOTED → PAYMENT_PENDING → PAID → ISSUING → ISSUED, más FAILED, REFUND_REQUIRED y REFUNDED (cierre del reverso manual).
- Regla de asignación de lenguaje: Go orquesta y es la única fuente de las reglas de dominio; C# solo traduce, valida y normaliza frente al emisor legado (ADR-0002).
- Estilo del código: hexagonal aplicada de forma ligera, con puertos solo en las fronteras reales y carpetas por dominio (ADR-0004).
- Idempotencia en todas las fronteras: `Idempotency-Key` obligatoria en `POST /orders`, guardada junto con la orden `CREATED` en la misma transacción; deduplicación de webhooks por `eventId` (ADR-0006). El servicio de emisión consulta al emisor por referencia antes de emitir (ADR-0005, Contratos de API §5).
- Circuito de pago consistente: el orquestador envía su `orderId` como referencia al crear el pago, la pasarela es idempotente por esa referencia y los avisos se ligan a la orden por `orderId` (ADR-0011).
- Patrón outbox en PostgreSQL como cola (ADR-0001).
- Resiliencia en capas: reintentos con backoff y jitter, DLQ en PostgreSQL, circuit breaker por tercero (cotizador, pasarela y emisor) y reconciliación (ADR-0005).
- Job de reconciliación para órdenes atascadas en cuatro estados no finales: CREATED, QUOTED, PAYMENT_PENDING e ISSUING (ADR-0005, ADR-0011). Al agotarse los 3 intentos, CREATED, QUOTED y PAYMENT_PENDING pasan a FAILED, e ISSUING sigue a DLQ y REFUND_REQUIRED. PAID no tiene acción propia: la cubre el outbox con su DLQ, pero cuenta en el indicador de atascadas.
- Sin reembolsos automáticos: una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona (ADR-0003).
- Protección de placa y documento: cifrado de campo, hash con clave (HMAC) para buscar, máscara al mostrar y nunca en logs (ADR-0007).
- Autenticación mínima propia en la consola; el operador se toma de la sesión autenticada. Camino a producción: proveedor de identidad externo (ADR-0008).
- Ramas: trunk-based con pull request a `main`, merge commit o rebase, sin squash (ADR-0009).

## 5. Vista de bloques de construcción
Orquestador (Go), servicio de emisión (C#), consola (Next.js), simuladores (Go), PostgreSQL. Estructura de código hexagonal ligera, organizada por dominio (ADR-0004). El servicio de emisión usa una versión mínima: un puerto hacia el emisor legado y su adaptador, sin capa de dominio propia.

Los componentes de cada contenedor están en los diagramas C4 de nivel 3, en [Arquitectura](../architecture.md).

## 6. Vista de ejecución
Escenarios documentados en las secuencias (ver [Arquitectura](../architecture.md)):

| Escenario | Qué muestra |
|---|---|
| Compra exitosa (8a) | Crear, cotizar, validar la vigencia, cobrar (202), webhook de aprobación, outbox, emisión e ISSUED |
| Webhook duplicado, inválido o fuera de orden (8b) | Firma inválida: 401 o 400. Duplicado: 200 sin cambios. Fuera de orden: se guarda ligado a su orden por `orderId` y se reaplica. Si falla el guardado: 5xx, para que la pasarela reintente |
| Timeout pero sí emitió (8c) | El timeout da ResultadoDesconocido; el reintento pasa por el servicio de emisión, que consulta por referencia antes de emitir y no reemite; la reconciliación cubre lo que siga atascado |
| Emisor caído y circuit breaker (8d) | Tras 5 fallos seguidos se abre el breaker y el mensaje queda en cola; si se agotan los reintentos: DLQ y REFUND_REQUIRED |
| Operador resuelve una orden (8e) | Filtra REFUND_REQUIRED, reintenta o registra el reverso (la orden pasa a REFUNDED), con confirmación y registro del operador |

## 7. Vista de despliegue
Objetivo en AWS, región us-east-1, Multi-AZ: ECS Fargate para orquestador, emisión y consola; RDS PostgreSQL Multi-AZ cifrado con KMS; ALB con WAF; servicio de emisión privado; Secrets Manager.

El detalle de la arquitectura en AWS, las alertas y el borrado de datos personales está en [Operación en AWS](../operacion/operacion-en-aws.md).

El Terraform de la base RDS está en `infra/terraform/` (P-20); `terraform validate` pasa (7 dic 2026), pero no se ha aplicado. El costo anual estimado de AWS está en [Costo anual en AWS](../operacion/costo-anual-aws.md) (P-21).

## 8. Conceptos transversales
- Correlation-id en todas las llamadas y registros, en la cabecera `X-Correlation-Id`.
- Placa y documento cifrados, con hash para búsqueda y máscara para mostrar (ADR-0007).
- Webhooks con firma HMAC y rotación con doble secreto.
- Auditoría de acciones del operador, con la identidad tomada de la sesión autenticada (ADR-0008).
- Manejo de errores: el servicio de emisión devuelve resultados tipados (Emitida, ErrorDeNegocio, ErrorTécnico, ResultadoDesconocido) y el orquestador decide: el error de negocio es final, el técnico y el desconocido se reintentan con la misma `externalRef` (el servicio de emisión consulta al emisor antes de emitir). Una solicitud inválida se devuelve como ErrorDeNegocio, sin reintento. El receptor de webhooks siempre responde: 200, 401 o 400, y 5xx solo si falla el guardado, para que la pasarela reintente. Los errores de la API usan un solo formato, *Problem Details* (RFC 9457), con `code` y `correlationId` (ver [Contratos de API](../api/contratos.md)).
- Logs: cada registro lleva el correlation-id y nunca incluye placa ni documento en claro (ADR-0007). Formato de los logs: por definir (propuesta: JSON estructurado).
- Configuración por ambiente: variables de entorno; secretos en `.env` en local y en Secrets Manager en AWS. Ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md).
- Migraciones y datos de prueba: ver [Modelo de datos](../datos/modelo-de-datos.md).

## 9. Decisiones de arquitectura
Ver el [índice de ADRs](../adr/README.md).

## 10. Requisitos de calidad
| Indicador | Objetivo |
|---|---|
| Disponibilidad de `POST /orders` | 99,9 % |
| De PAID a ISSUED | menos de 5 minutos en el 99 % |
| Órdenes atascadas más de 30 minutos | 0 |

### Cómo se medirá cada indicador
| Indicador | Medición prevista | Estado |
|---|---|---|
| Disponibilidad de `POST /orders` | Proporción de respuestas sin error de servidor sobre el total, en el balanceador o en el servicio | Por implementar |
| De PAID a ISSUED | Diferencia entre las transiciones a PAID y a ISSUED en `ORDER_EVENTS` | El dato está en el modelo; consulta y tablero por implementar |
| Órdenes atascadas más de 30 minutos | Órdenes no finales (CREATED, QUOTED, PAYMENT_PENDING, PAID e ISSUING) sin cambio de estado en ese tiempo; apoyo: la edad del mensaje más antiguo del outbox | El dato está en el modelo; consulta y alerta por implementar |

Alertas y canal de notificación: diseñados en [Operación en AWS](../operacion/operacion-en-aws.md), sección 2 (un solo canal por correo; umbrales propuestos). El runbook completo está pendiente en `docs/operacion/`.

### Escala de referencia
10.000 órdenes al día (unos 0,12 rps de media), con picos de 50 rps. El primer cuello de botella esperado es el emisor legado.

- Una sola PostgreSQL, sin caché: a este volumen no se justifica nada más.
- El orquestador no guarda estado en memoria: se puede escalar con más réplicas.
- El relay del outbox reclama cada mensaje marcándolo `IN_FLIGHT` con un `locked_until` (usa `FOR UPDATE SKIP LOCKED` solo para reclamar), de modo que varias réplicas no publican el mismo mensaje. Un índice único parcial impide dos mensajes activos del mismo tipo por orden.
- La telemetría vehicular, si se usa, queda aparte del camino crítico de la compra.

## 11. Riesgos y deuda técnica
- Resultado desconocido del emisor tras un timeout: se resuelve consultando por `externalRef`.
- Crecimiento futuro: pasar del outbox a SQS con un relay (ruta de crecimiento).
- La autenticación propia de la consola no escala a muchos operadores ni ofrece doble factor; migrar a un proveedor de identidad externo antes de producción (ADR-0008).
- Parámetros de resiliencia: valores de partida fijados en el ADR-0005 (4 dic 2026), sin medición. Se recalibran con las pruebas de caos (P-15).
- Circuito de pago: depende de que la pasarela sea idempotente por referencia y consultable por `orderId`; con una pasarela real habría que exigirlo en el contrato, o pasar a enviar el pago por el outbox (ADR-0011).
- Reconciliación de cuatro estados: al agotarse los intentos, una orden en PAYMENT_PENDING pasa a FAILED aunque pudiera tener un pago vivo; si el pago se aprueba después, la orden pasa a REFUND_REQUIRED y la resuelve una persona (ADR-0005, ADR-0011).
- Terraform de RDS validado pero sin aplicar (P-20).
- Operación: el runbook y la observabilidad siguen pendientes hasta que existan servicios (`docs/operacion/`); las alertas y el borrado de datos están diseñados en [Operación en AWS](../operacion/operacion-en-aws.md).
- Contratos de API en borrador, con puntos abiertos (rutas definitivas, cabeceras de firma y de la clave de API, acciones del operador, tope de tiempo de `POST /orders`). Ver [Contratos de API](../api/contratos.md).
- Rotar `SEARCH_HASH_KEY` exige recalcular los hashes guardados; hasta que exista ese procedimiento, la llave no se rota (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).
- `main` sin protección de rama en GitHub (repositorio privado en plan gratuito): depende de la disciplina de quien integra, con PR y CI en verde en cada cambio (ADR-0009; ver [CONTRIBUTING.md](../../CONTRIBUTING.md)).

## 12. Glosario

### Negocio y proceso
- **Orden:** la compra de una póliza; avanza por estados desde CREATED hasta ISSUED.
- **Cotizador:** tercero que calcula la prima y la vigencia (`valid_until`) de una cotización.
- **Pasarela de pagos (PSP):** tercero que cobra. Responde 202 (PENDING) y confirma después por webhook.
- **Emisor legado:** sistema antiguo que emite la póliza; lento y con resultado ambiguo en timeout.
- **Prima:** precio que paga el cliente por la póliza.
- **Vigencia (`valid_until`):** fecha hasta la que una cotización sigue siendo válida.
- **Póliza:** contrato de seguro ya emitido.
- **Reverso:** devolución del dinero al cliente cuando la orden pagada no se puede emitir; es manual.
- **Operador:** persona de soporte que revisa y resuelve órdenes desde la consola.

### Estados de la orden
- **CREATED:** orden creada, aún sin cotizar.
- **QUOTED:** cotización obtenida y vigente.
- **PAYMENT_PENDING:** pago iniciado, esperando el webhook.
- **PAID:** pago aprobado.
- **ISSUING:** emisión solicitada al emisor legado.
- **ISSUED:** póliza emitida y registrada.
- **FAILED:** orden terminada sin éxito (cotización fallida o vencida, pago rechazado, o intentos de reconciliación agotados).
- **REFUND_REQUIRED:** orden pagada que no se pudo emitir; una persona decide el reverso.
- **REFUNDED:** estado final tras registrar el reverso manual.

### Resiliencia e integración
- **Idempotencia:** repetir la misma petición produce el mismo resultado, sin duplicar efectos.
- **Idempotency-Key:** cabecera obligatoria con una clave única por compra; misma clave, misma respuesta.
- **Webhook:** llamada HTTP que un tercero hace a nuestro sistema para avisar de un evento (aquí, el resultado del pago).
- **Outbox:** tabla de mensajes pendientes escrita en la misma transacción que el cambio de estado.
- **Relay del outbox:** proceso que lee los mensajes pendientes y los publica, al menos una vez.
- **`SKIP LOCKED`:** opción de PostgreSQL (`FOR UPDATE SKIP LOCKED`) que salta las filas ya tomadas por otro proceso.
- **DLQ (dead-letter queue):** cola de mensajes que agotaron sus reintentos; aquí es una tabla en PostgreSQL.
- **Circuit breaker:** corta las llamadas a un tercero que falla de forma sostenida y las reanuda cuando se recupera.
- **Backoff:** espera creciente entre reintentos.
- **Jitter:** variación aleatoria de esa espera para que los reintentos no coincidan.
- **Timeout:** tiempo máximo de espera de una llamada. Tras un timeout el resultado es desconocido: pudo haberse emitido.
- **Reconciliación:** job periódico que revisa las órdenes (CREATED, QUOTED, PAYMENT_PENDING e ISSUING) atascadas más de 30 minutos (el umbral del SLO) y actúa según su estado.
- **`externalRef`:** identificador de la orden enviado al emisor para poder consultarla después.
- **ACL (capa anticorrupción):** capa que traduce entre nuestro contrato limpio y el contrato del emisor legado.
- **Resultado tipado:** respuesta del servicio de emisión con un tipo explícito: Emitida, ErrorDeNegocio, ErrorTécnico o ResultadoDesconocido.
- **SSE (Server-Sent Events):** canal en el que el servidor envía eventos al navegador; la consola lo usa para actualizarse.
- **HMAC:** firma con clave secreta compartida que prueba que el webhook viene de la pasarela y no fue alterado.
- **Problem Details (RFC 9457):** formato estándar de errores HTTP en JSON (`application/problem+json`).

### Seguridad y datos
- **OWASP Top 10:** lista de los diez riesgos más comunes en aplicaciones web.
- **Habeas data (Ley 1581 de 2012):** derecho de las personas sobre sus datos personales en Colombia.
- **Secrets Manager:** servicio de AWS para guardar secretos fuera del código.
- **KMS:** servicio de AWS que administra las llaves de cifrado.
- **WAF:** cortafuegos de aplicaciones web que filtra tráfico malicioso.
- **Correlation-id:** identificador que acompaña una compra en todas las llamadas y registros.
- **Sesión autenticada:** sesión de la consola abierta tras verificar usuario y credencial; de ahí sale el nombre del operador que se registra en cada acción.
- **OIDC (OpenID Connect):** estándar para delegar el inicio de sesión en un proveedor de identidad externo; es el camino previsto a producción.

### Arquitectura y documentación
- **arc42:** plantilla de 12 secciones para documentar arquitectura.
- **ADR (Architecture Decision Record):** registro corto de una decisión de arquitectura y su razón.
- **C4:** modelo de diagramas en cuatro niveles: contexto, contenedores, componentes y código.
- **BPMN:** notación para dibujar procesos de negocio; as-is es cómo se hace hoy y to-be cómo se hará.
- **UML:** notación para modelar clases, estados y secuencias.
- **Arquitectura hexagonal (limpia):** el dominio queda en el centro y se conecta con el exterior mediante puertos y adaptadores.
- **Screaming Architecture:** carpetas organizadas por dominio de negocio y no por tipo técnico.
- **Docs-as-code:** documentación versionada junto al código.
- **Contenedor (C4):** pieza desplegable, como el orquestador o la base de datos (no es necesariamente un contenedor Docker).

### Infraestructura
- **ECS Fargate:** servicio de AWS que ejecuta contenedores sin administrar servidores.
- **RDS:** base de datos administrada de AWS.
- **Multi-AZ:** réplica en otra zona de disponibilidad para tolerar fallos.
- **ALB:** balanceador de carga de aplicaciones de AWS.
- **SQS:** cola de mensajes administrada de AWS.
- **rps:** peticiones por segundo.

### Proceso de trabajo
- **DoR (Definition of Ready):** condiciones para que una historia pueda empezar.
- **DoD (Definition of Done):** condiciones para dar una historia por terminada.
- **DORA:** cuatro métricas de entrega: frecuencia de despliegue, lead time, tasa de fallos y tiempo de recuperación (MTTR).
- **MTTR:** tiempo medio de recuperación ante un fallo.
- **Historia de usuario:** requisito escrito desde la perspectiva de quien lo usa.
- **SemVer:** versionado semántico (mayor.menor.parche).
- **Trunk-based:** estrategia de ramas cortas que se integran a una rama principal por pull request.
