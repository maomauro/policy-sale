# Operación en AWS

> Fuente: wiki del proyecto, página `/Arquitectura/Operacion-en-AWS`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: diseño. Nada de esto está desplegado: los servicios no se han llevado a AWS y el Terraform de RDS (`infra/terraform/`) no se ha aplicado. Este documento fija cómo se operaría el sistema en AWS (historia P-18). El resumen de despliegue está en [arc42 §7](../arc42/arc42.md); los objetivos de calidad, en [arc42 §10](../arc42/arc42.md). El diagrama está en la página 4b de [`docs/diagramas/policy-sale-diagramas.drawio`](../diagramas/policy-sale-diagramas.drawio) (rama `docs/diagrama-aws`, P-19).

## 1. Arquitectura en us-east-1, Multi-AZ

| Capa | Qué se usa | Qué pasa si cae una zona de disponibilidad |
|---|---|---|
| Entrada | ALB con WAF, en subredes públicas de dos zonas | El ALB reparte solo entre destinos sanos de la zona que sigue arriba |
| Cómputo | ECS Fargate: orquestador, servicio de emisión y consola, con mínimo dos tareas por servicio repartidas en dos zonas, en subredes privadas | ECS vuelve a programar las tareas perdidas. El orquestador no guarda estado en memoria, así que cualquier réplica atiende |
| Emisión | Servicio privado: solo el orquestador lo alcanza (reglas de red), sin ruta desde internet | Igual que el cómputo |
| Salida a internet | NAT Gateway, una por zona, en las subredes públicas. Las tareas privadas salen por ella (por ejemplo, para llegar al emisor legado y a los servicios de AWS) | Cada zona usa su propia NAT, así que la caída de una zona no deja sin salida a la otra. Con una sola NAT, esa zona sería un punto único de falla |
| Datos | RDS PostgreSQL Multi-AZ, cifrado con KMS | Hay una réplica en espera en otra zona, con replicación síncrona, y RDS conmuta de forma automática. Durante la conmutación hay una interrupción breve de escrituras que el outbox y los reintentos absorben |
| Respaldos | Respaldos automáticos de RDS: retención de 7 días y restauración a un punto en el tiempo | No dependen de una zona. Restaurar crea una instancia nueva y no sobrescribe la actual. El borrado de datos personales en ellos se explica en la sección 4 |
| Secretos y claves | Secrets Manager y KMS | Servicios regionales administrados por AWS |

**Costos.** Cada NAT Gateway cobra por hora aunque no haya tráfico, más un cargo por GB procesado; con una por zona son dos cargos fijos. El almacenamiento de respaldos que excede el tamaño provisionado de la base se cobra aparte. Ambos están cuantificados en [Costo anual en AWS](costo-anual-aws.md) (P-21): unos USD 4.046 al año en total (unos USD 337 al mes).

**Por qué Multi-AZ y no Multi-Región.** El SLO de `POST /orders` es 99,9 %, es decir, unos 43 minutos de error en 30 días. Multi-AZ cubre la caída de una zona, que es el fallo probable. La caída de toda la región queda fuera del alcance de esta versión. Una conmutación de RDS consume parte del presupuesto de error, pero no lo agota.

### 1.1 Por qué estas opciones y no las otras

Escala de referencia: 10.000 órdenes al día, unos 0,12 rps de media y picos de 50 rps ([Escala y reembolsos](../arquitectura/escala-y-reembolsos.md)). Dos hechos del diseño deciden casi todo: el flujo en vivo de la consola es una conexión larga con una conexión a la base que escucha avisos ([ADR-0010](../adr/0010-canal-de-actualizacion-de-la-consola.md)), y el estado de la orden y su evento se guardan juntos en PostgreSQL ([ADR-0001](../adr/0001-outbox-en-postgresql.md)).

| Decisión | Elegida | Alternativa | Por qué no |
|---|---|---|---|
| Cómputo | ECS Fargate | EKS | El plano de control de EKS cuesta USD 0,10 por clúster-hora, unos USD 876 al año (el 22 % del total actual) antes de ejecutar una tarea, y hay que operar Kubernetes (versiones, complementos) para tres servicios que ya son contenedores sin estado. Se justificaría con muchos más servicios o con necesidad de portabilidad |
| Cómputo | ECS Fargate | Lambda | Para la API sola, con 0,12 rps de media, Lambda sería más barata. Lo que no encaja son las partes que viven mucho tiempo: el flujo en vivo (SSE) mantiene conexiones abiertas y una conexión a PostgreSQL escuchando `LISTEN/NOTIFY`, y el relay del outbox y la reconciliación son procesos que consultan cada pocos segundos. Una función por invocación no mantiene esa conexión y habría que sumar un proxy de conexiones a la base |
| Mensajería | Outbox en PostgreSQL | SQS | Publicar en SQS después de guardar el cambio son dos escrituras que pueden fallar por separado, justo lo que el outbox evita. SQS entra como cola entre el relay y los consumidores si el relay se queda atrás (criterio de reversión del ADR-0001) |
| Mensajería | Outbox en PostgreSQL | SNS o EventBridge | Sirven para repartir un evento a varios destinatarios o enrutarlo por reglas. Aquí cada evento tiene un solo consumidor, el servicio de emisión, así que no aportan |
| Persistencia | RDS PostgreSQL Multi-AZ | Aurora PostgreSQL | Aurora ayuda con muchas lecturas o volúmenes grandes; a 0,12 rps de media no hace falta y cuesta más de operar. Como es compatible con PostgreSQL, el paso a Aurora no obliga a cambiar el modelo ni el código |
| Persistencia | RDS PostgreSQL Multi-AZ | DynamoDB | El diseño necesita transacciones entre orden, evento y outbox, restricciones únicas para la idempotencia (`provider_event_id`, `Idempotency-Key`) y consultas por estado y antigüedad. DynamoDB tiene transacciones, pero obligaría a rediseñar el modelo por patrones de acceso y las consultas del operador pedirían índices secundarios, sin ganancia a esta escala |
| Borde | ALB con WAF | API Gateway | API Gateway aporta claves por consumidor, planes de uso y transformación de mensajes; aquí hay un solo canal de venta con su clave de API y un contrato simple. El flujo en vivo es una conexión larga: el ALB la sostiene si hay tráfico antes de su tiempo de inactividad (60 segundos por defecto) y el orquestador envía una línea de vida cada 15 segundos. El WAF se puede poner delante de cualquiera de los dos, así que no decide |

Lo que cambiaría estas decisiones, en orden de probabilidad: el relay no da abasto (SQS), el emisor legado obliga a limitar la concurrencia ([sección 3](#3-cuello-de-botella-el-emisor-legado)) o aparecen varios consumidores de los mismos eventos (se reevalúa un bus de eventos).

## 2. SLI, SLO y alertas

Los tres SLO son los de [arc42 §10](../arc42/arc42.md). La ventana de cada SLO es de 30 días móviles. Los umbrales de alerta son una **propuesta** y se ajustan con datos reales cuando haya servicios.

| SLO | SLI: cómo se mide | Alerta | Primera acción |
|---|---|---|---|
| Disponibilidad de `POST /orders`: 99,9 % | Respuestas sin error de servidor sobre el total de peticiones, en el ALB | **Crítica:** más de 1 % de errores de servidor en 5 minutos, con al menos 20 peticiones en esa ventana | Mirar si hay una conmutación de RDS en curso o un servicio caído; revisar los registros por correlation-id |
| De PAID a ISSUED en menos de 5 minutos, en el 99 % de las órdenes | Diferencia entre las transiciones a PAID y a ISSUED en `ORDER_EVENTS`. Una orden en PAID sin ISSUED pasados 5 minutos cuenta como incumplida | **Aviso:** más de 1 % de las órdenes de la última hora superaron 5 minutos, con al menos 20 órdenes | Revisar el emisor legado: si el circuit breaker está abierto y la edad del mensaje más antiguo del outbox |
| 0 órdenes atascadas más de 30 minutos | Órdenes no finales (CREATED, QUOTED, PAYMENT_PENDING, PAID e ISSUING) sin cambio de estado en 30 minutos; apoyo: la edad del mensaje más antiguo del outbox | **Crítica:** una o más órdenes en esa condición | Abrir la consola; si la reconciliación no la resolvió, actuar según CU-08 (reintentar o marcar) |

- **Poco tráfico.** Con la media de 10.000 órdenes al día entran unas 35 creaciones en 5 minutos. Por eso las alertas exigen un mínimo de peticiones: sin él, un solo error rompería el porcentaje. De madrugada, con menos tráfico, la alerta puede no evaluarse; el SLO sigue contando igual.
- **Canal.** Un solo tema de SNS que envía correo al responsable de la operación. Todas las alertas salen por ahí y la severidad va en el asunto (crítica o aviso). No hay guardia ni escalamiento porque hay un solo operador; si el equipo crece, se cambia a un servicio de guardias.
- **Métricas.** Las del ALB y de RDS salen de CloudWatch. Las que dependen de `ORDER_EVENTS` y del outbox son consultas SQL; cómo se publican como métricas queda por definir al implementarlas.
- **Runbook.** El runbook completo sigue pendiente en `docs/operacion/`. Las alertas de arriba solo fijan la primera acción.
- **Reconciliación.** Su intervalo (5 min) y demás parámetros están fijados como valores de partida en el [ADR-0005](../adr/0005-resiliencia-ante-fallas-de-terceros.md), que también detalla qué hace con cada uno de los cuatro estados que cubre. PAID no tiene acción propia: la cubre el outbox, pero cuenta en la alerta. La alerta de órdenes atascadas se evalúa con el umbral del SLO, 30 minutos.

### 2.1 Alertas que deliberadamente no se disparan

Regla: una alerta que avisa a una persona tiene que describir un daño a un cliente o a un SLO y traer su primera acción. Lo que no cumple eso es una métrica de panel, no una alerta; si no, el equipo aprende a ignorar el correo.

| Señal | Por qué no avisa | Dónde se ve |
|---|---|---|
| CPU o memoria alta de una tarea | Es una causa, no un daño. ECS reemplaza las tareas que fallan su chequeo de salud, y si hubo daño lo dicen los SLO | Panel |
| Un reintento fallido o un mensaje del outbox que tarda | Los reintentos con backoff son el mecanismo normal ([ADR-0005](../adr/0005-resiliencia-ante-fallas-de-terceros.md)). Si no se resuelve, la orden pasa a estar atascada o a REFUND_REQUIRED, y ahí sí hay una acción | Panel |
| Circuit breaker del emisor abierto | Es la defensa funcionando. Avisa el SLO de PAID a ISSUED solo si el efecto llega a los clientes | Panel |
| Una orden que entra a REFUND_REQUIRED, o un mensaje en la DLQ | Es trabajo para una persona (CU-08), no una emergencia: el dinero ya está retenido y nada empeora en minutos. El riesgo es que nadie la mire. El aviso por antigüedad se define con el runbook, que sigue pendiente | Consola, filtro por estado |
| Pago rechazado o cotización fallida (orden FAILED) | Es un resultado de negocio normal, no una falla del sistema. Solo importa su tasa | Panel |
| Webhooks duplicados, fuera de orden o con formato inválido | El sistema los espera y los absorbe (idempotencia, RC-02 y RC-03). Avisar por cada uno sería ruido permanente | Panel (conteo) |
| Un error de servidor aislado o una conmutación de RDS | Con 0,12 rps de media, un error aislado rompería cualquier porcentaje, y por eso la alerta crítica exige 20 peticiones. La conmutación está prevista (Multi-AZ) y no agota el presupuesto de error | Registro de eventos de RDS |

## 3. Cuello de botella: el emisor legado

El emisor legado es lento, tiene latencia alta y devuelve un resultado ambiguo cuando hay timeout. Es el primer punto que limita el sistema, no el orquestador ni la base: a 50 rps de pico el orquestador escala con más réplicas, pero cada orden pagada tiene que pasar por el emisor.

**Cómo está contenido hoy en el diseño:**
- **Outbox:** `POST /orders` no espera al emisor. La disponibilidad de la API no depende de él.
- **Reintentos con backoff, circuit breaker y DLQ:** un emisor lento o caído no se satura con reintentos y los mensajes no se pierden ([ADR-0005](../adr/0005-resiliencia-ante-fallas-de-terceros.md)).
- **Consulta por `externalRef` y reconciliación:** tras un timeout no se reemite; se consulta el estado real.

**Qué SLO sufre.** El de PAID a ISSUED en menos de 5 minutos, no el de disponibilidad. Se detecta por la edad del mensaje más antiguo del outbox.

**Cómo se detecta antes que el cliente.** Esa edad es un indicador adelantado: sube antes de que una orden cumpla 5 minutos sin emitirse. Propuesta: graficarla en el panel y avisar cuando supere la mitad del SLO (2,5 minutos), antes de que se incumpla.

**Si la carga crece** (ruta de crecimiento, no se construye ahora): limitar la concurrencia hacia el emisor, ya que más réplicas del relay no lo hacen más rápido, y pasar del outbox a SQS con un relay ([ADR-0001](../adr/0001-outbox-en-postgresql.md)).

## 4. Habeas data: borrado en la base, en las copias de seguridad y en otros almacenes

Caso de uso [CU-10](../casos-de-uso.md): **solo diseño**, no se construye endpoint ni pantalla. Esto no es asesoría legal.

### Qué exige la ley
- El titular puede pedir la supresión de sus datos mediante un reclamo (Ley 1581 de 2012, artículo 15).
- El plazo máximo para atender el reclamo es de **15 días hábiles**, contados desde el día siguiente a su recibo, prorrogable hasta por 8 más si se informa al titular el motivo y la nueva fecha.
- La supresión **no procede** cuando el titular tiene un deber legal o contractual de permanecer en la base de datos.

### Flujo propuesto
1. **Registrar la solicitud** en la tabla `DELETION_REQUESTS` (campos en el [Modelo de datos](../datos/modelo-de-datos.md): `id`, `document_hash`, `received_at`, `due_at`, `status`, `executed_at`, `reason`). `due_at` es la recepción más 15 días hábiles. Estados: RECEIVED, EXECUTED, REJECTED.
2. **Ubicar las órdenes** por `document_hash`, que es una búsqueda por valor exacto ([ADR-0007](../adr/0007-proteccion-de-placa-y-documento.md)).
3. **Decidir:** si hay un deber legal o contractual de conservar (por ejemplo, una póliza emitida y vigente), la solicitud pasa a REJECTED con el motivo. Los plazos de conservación aplicables los define el responsable del tratamiento con asesoría legal; aquí no se resuelven.
4. **Borrar en PostgreSQL:** en `ORDERS` se eliminan placa y documento (cifrados, hash y máscara). Se conserva lo transaccional sin datos personales: estado, valores, fechas y número de póliza. También se vacía cualquier otra columna que contenga datos personales, por ejemplo el `payload` de `OUTBOX_MESSAGES`, `third_party_response`; cuáles son se confirma al implementar.
5. **Cerrar:** la solicitud pasa a EXECUTED con su fecha y se informa al titular.

**Cliente y vehículo.** El titular es la persona, así que la solicitud se identifica por documento. Si pide borrar un vehículo, se ubican sus órdenes por `plate_hash` y se borran igual que en el paso 4. `DELETION_REQUESTS` hoy solo guarda `document_hash`; si las solicitudes por placa se vuelven reales, se agrega `plate_hash` (cambio de modelo, no hecho).

### Copias de seguridad
- RDS hace respaldos automáticos con una **retención de 7 días** (el rango permitido es de 0 a 35). Borrar en la base no modifica los respaldos ya hechos: esos respaldos **expiran solos** y, hasta entonces (máximo 7 días), el dato sigue en ellos, cifrado con KMS y sin acceso desde la operación normal.
- **Si se restaura un respaldo**, se vuelven a aplicar las solicitudes EXECUTED posteriores a la fecha de ese respaldo. Por eso la solicitud conserva `document_hash` (un hash con clave, no el documento).
- Los snapshots manuales no expiran por sí solos: se evita crearlos y, si se crea uno, se borra dentro de la misma ventana. Al eliminar la instancia no se conservan los respaldos automáticos.
- Al titular se le informa que el borrado en la base se hace dentro del plazo y que las copias se depuran por expiración en un máximo de 7 días. Esta lectura del plazo se valida con asesoría legal.

### Caché y almacenamiento analítico
- **Caché de datos: no hay.** El diseño no usa Redis ni otra caché ([ADR-0001](../adr/0001-outbox-en-postgresql.md), [Escala y reembolsos](../arquitectura/escala-y-reembolsos.md)). El aviso del flujo en vivo lleva solo id, estado y fecha, y la consola muestra la placa enmascarada. Los logs no llevan placa ni documento (RC-10, lo comprueba el smoke); su retención se fija en el Terraform y no entran al borrado.
- **Almacenamiento analítico: no se construye.** Regla de diseño si se agrega: recibe eventos de la orden con su id, estado, valor y fechas, y **nunca** placa, documento, hash ni máscara. Así el borrado en PostgreSQL basta: la orden sigue existiendo sin datos personales y el vínculo con la persona estaba solo en las columnas borradas.
- **Si algún día hiciera falta un dato personal en analítica,** el borrado se publica por el mismo outbox y la solicitud no pasa a EXECUTED hasta que ese almacén lo confirme. Aquí aparece el rezago: los almacenes de archivos inmutables (segmentos, objetos con versiones) borran reescribiendo datos según un calendario, y borrar la versión actual no borra las anteriores. Lo que se mide al implementarlo: rezago de analítica más los 7 días de respaldos tiene que caber en los 15 días hábiles.

### Rezago, resumen

| Dónde | Cuándo queda borrado | Cómo se garantiza |
|---|---|---|
| PostgreSQL | En la misma transacción del paso 4 | Prueba de que no quedan placa ni documento tras el borrado (se escribe al implementar) |
| Respaldos de RDS | Hasta 7 días después | Expiran solos; se reaplican las solicitudes EXECUTED si se restaura |
| Caché | No aplica: no hay | Decisión de diseño |
| Analítica | No aplica: no recibe datos personales | Regla de diseño; si cambia, el borrado se confirma antes de EXECUTED |

## 5. Pendiente y límites

- No hay nada desplegado. El Terraform de RDS (P-20) y el costo anual (P-21, [Costo anual en AWS](costo-anual-aws.md)) ya están hechos; `terraform validate` pasa con Terraform 1.9 y el proveedor AWS v6.75.0 (7 dic 2026), pero el Terraform no se ha aplicado.
- Los umbrales de alerta son una propuesta y se ajustan con datos reales. Falta el runbook, el panel y el aviso por antigüedad de REFUND_REQUIRED.
- Parámetros de resiliencia: valores de partida en el [ADR-0005](../adr/0005-resiliencia-ante-fallas-de-terceros.md); se recalibran con las pruebas de caos (P-15).
- Si se rota `SEARCH_HASH_KEY`, hay que recalcular también `DELETION_REQUESTS.document_hash` (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).
- Cuando haya código: confirmar qué columnas guardan datos personales, y que el job de reconciliación no corra duplicado si hay varias réplicas.
- Habeas data: `plate_hash` en `DELETION_REQUESTS` si hay solicitudes por placa; la prueba de borrado.

## Fuentes
- Respaldos automáticos de RDS, comportamiento al eliminar la instancia: https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_WorkingWithAutomatedBackups.html
- Rango de retención de respaldos (0 a 35 días), parámetro `BackupRetentionPeriod`: https://docs.aws.amazon.com/AmazonRDS/latest/APIReference/API_ModifyDBInstance.html
- Precio del plano de control de EKS (USD 0,10 por clúster-hora): https://aws.amazon.com/eks/pricing/
- Tiempo de inactividad del ALB (60 segundos por defecto) y conexiones largas: https://docs.aws.amazon.com/elasticloadbalancing/latest/application/edit-load-balancer-attributes.html
- Ley 1581 de 2012, artículos 14 y 15: http://www.secretariasenado.gov.co/senado/basedoc/ley_1581_2012.html
- Superintendencia de Industria y Comercio, preguntas frecuentes de datos personales (plazo de 15 días hábiles para la supresión): https://www.sic.gov.co/sites/default/files/files/2022/Preguntas%20frecuentes%20Delegatura%20Datos%20Personales%202022.pdf
