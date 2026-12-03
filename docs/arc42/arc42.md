# Arquitectura (arc42)

> Fuente: wiki del proyecto, página `/Arquitectura/arc42`. Sincronizado el 2026-12-03. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador. Las secciones marcadas como pendientes se completan durante el desarrollo.

## 1. Introducción y objetivos
Vender pólizas de seguro de vehículos de punta a punta: cotizar, cobrar y emitir, sin perder ni duplicar órdenes aunque los terceros fallen. Los terceros son un cotizador inestable, una pasarela de pago asíncrona y un emisor legado lento.

Objetivos de calidad prioritarios: consistencia de las órdenes, resiliencia ante fallos de terceros, trazabilidad y operabilidad.

## 2. Restricciones
- Emisor legado con latencia alta y resultado ambiguo en timeout.
- La pasarela responde 202 y confirma por webhook firmado, con duplicados y fuera de orden.
- Datos personales sujetos a la Ley 1581 de 2012 (habeas data).
- Una sola base de datos (PostgreSQL); sin Redis ni caché por decisión.

## 3. Contexto y alcance
Ver los diagramas C4 de contexto y contenedores en [Arquitectura](../architecture.md).

## 4. Estrategia de solución
- Orquestador con máquina de estados explícita: CREATED → QUOTED → PAYMENT_PENDING → PAID → ISSUING → ISSUED, más FAILED y REFUND_REQUIRED.
- Idempotencia en `POST /orders`.
- Patrón outbox en PostgreSQL como cola.
- Circuit breaker, reintentos con backoff y DLQ.
- Job de reconciliación para órdenes atascadas en ISSUING y PAYMENT_PENDING.
- Sin reembolsos automáticos: una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona.

## 5. Vista de bloques de construcción
Orquestador (Go), servicio de emisión (C#), consola (Next.js), simuladores (Go), PostgreSQL. Estructura de código hexagonal por dominio.

Los componentes de cada contenedor están en los diagramas C4 de nivel 3, en [Arquitectura](../architecture.md).

## 6. Vista de ejecución
Escenarios documentados en las secuencias: éxito, webhook duplicado o fuera de orden, timeout del emisor, circuit breaker abierto y acción de un operador. Ver [Arquitectura](../architecture.md).

## 7. Vista de despliegue
Objetivo en AWS, región us-east-1, Multi-AZ: ECS Fargate para orquestador, emisión y consola; RDS PostgreSQL Multi-AZ cifrado con KMS; ALB con WAF; servicio de emisión privado; Secrets Manager.

## 8. Conceptos transversales
- Correlation-id en todas las llamadas y registros.
- Placa y documento cifrados, con hash para búsqueda y máscara para mostrar.
- Webhooks con firma HMAC y rotación con doble secreto.
- Auditoría de acciones del operador (`X-Operator`).

## 9. Decisiones de arquitectura
Ver el [índice de ADRs](../adr/README.md).

## 10. Requisitos de calidad
| Indicador | Objetivo |
|---|---|
| Disponibilidad de `POST /orders` | 99,9 % |
| De PAID a ISSUED | menos de 5 minutos en el 99 % |
| Órdenes atascadas más de 30 minutos | 0 |

### Escala de referencia
10.000 órdenes al día (unos 0,12 rps de media), con picos de 50 rps. El primer cuello de botella esperado es el emisor legado.

- Una sola PostgreSQL, sin caché: a este volumen no se justifica nada más.
- El orquestador no guarda estado en memoria: se puede escalar con más réplicas.
- El relay del outbox usa `FOR UPDATE SKIP LOCKED`, de modo que varias réplicas no publican el mismo mensaje.
- La telemetría vehicular, si se usa, queda aparte del camino crítico de la compra.

## 11. Riesgos y deuda técnica
- Resultado desconocido del emisor tras un timeout: se resuelve consultando por `externalRef`.
- Crecimiento futuro: pasar del outbox a SQS con un relay (ruta de crecimiento).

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
- **FAILED:** orden terminada sin éxito (cotización fallida o vencida, o pago rechazado).
- **REFUND_REQUIRED:** orden pagada que no se pudo emitir; una persona decide el reverso.

### Resiliencia e integración
- **Idempotencia:** repetir la misma petición produce el mismo resultado, sin duplicar efectos.
- **Idempotency-Key:** cabecera con una clave única por compra; misma clave, misma respuesta.
- **Webhook:** llamada HTTP que un tercero hace a nuestro sistema para avisar de un evento (aquí, el resultado del pago).
- **Outbox:** tabla de mensajes pendientes escrita en la misma transacción que el cambio de estado.
- **Relay del outbox:** proceso que lee los mensajes pendientes y los publica, al menos una vez.
- **`SKIP LOCKED`:** opción de PostgreSQL (`FOR UPDATE SKIP LOCKED`) que salta las filas ya tomadas por otro proceso.
- **DLQ (dead-letter queue):** cola de mensajes que agotaron sus reintentos.
- **Circuit breaker:** corta las llamadas a un tercero que falla de forma sostenida y las reanuda cuando se recupera.
- **Backoff:** espera creciente entre reintentos.
- **Jitter:** variación aleatoria de esa espera para que los reintentos no coincidan.
- **Timeout:** tiempo máximo de espera de una llamada. Tras un timeout el resultado es desconocido: pudo haberse emitido.
- **Reconciliación:** job periódico que consulta el estado real de las órdenes atascadas más de N minutos.
- **`externalRef`:** identificador de la orden enviado al emisor para poder consultarla después.
- **ACL (capa anticorrupción):** capa que traduce entre nuestro contrato limpio y el contrato del emisor legado.
- **Resultado tipado:** respuesta del servicio de emisión con un tipo explícito: Emitida, ErrorDeNegocio, ErrorTécnico o ResultadoDesconocido.
- **SSE (Server-Sent Events):** canal en el que el servidor envía eventos al navegador; la consola lo usa para actualizarse.
- **HMAC:** firma con clave secreta compartida que prueba que el webhook viene de la pasarela y no fue alterado.

### Seguridad y datos
- **OWASP Top 10:** lista de los diez riesgos más comunes en aplicaciones web.
- **Habeas data (Ley 1581 de 2012):** derecho de las personas sobre sus datos personales en Colombia.
- **Secrets Manager:** servicio de AWS para guardar secretos fuera del código.
- **KMS:** servicio de AWS que administra las llaves de cifrado.
- **WAF:** cortafuegos de aplicaciones web que filtra tráfico malicioso.
- **Correlation-id:** identificador que acompaña una compra en todas las llamadas y registros.
- **`X-Operator`:** cabecera que identifica al operador que ejecuta una acción, para auditarla.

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
