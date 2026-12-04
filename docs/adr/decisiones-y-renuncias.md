# Decisiones y renuncias

> Fuente: wiki del proyecto, página `/Decisiones/Decisiones-y-renuncias`. Sincronizado el 2026-12-04. La wiki es la fuente única: se edita allí y se copia aquí.

Registro de lo que se decidió y de lo que se dejó fuera. Si falta tiempo se recorta alcance funcional, no calidad: priorizar bien vale más que entregar todo a medias. Las decisiones de arquitectura de mayor peso tienen su propio [ADR](README.md).

## Renuncias (confirmadas)

| Renuncia | Motivo y alcance |
|---|---|
| App móvil y notificaciones al cliente, incluido el prototipo React Native opcional | Fuera del alcance construido. Sí se entregan por documento el memorando de decisión de librería y las respuestas de arquitectura móvil (B3). |
| Telemetría vehicular opcional (validar vehículo activo antes de cotizar) | No se construye. Se menciona como extensión en [arc42](../arc42/arc42.md): si se usara, quedaría aparte del camino crítico de la compra. |
| Cancelación de órdenes por el cliente | No hay cancelación. Una orden en QUOTED o PAYMENT_PENDING que nadie completa vence por `valid_until` y pasa a FAILED. |
| Interfaz de cliente final | El canal de venta es simulado; lo que se construye es la API y la consola del operador. |
| Peajes y asistencias | Contexto de la plataforma; no se construyen. |
| Datos y analítica | Contexto de la plataforma; no se construyen. |
| SQS en esta versión | La cola es el outbox en PostgreSQL. Ruta de crecimiento: el relay publica en SQS ([ADR-0001](0001-outbox-en-postgresql.md)). |
| Reembolsos automáticos | Una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona ([ADR-0003](0003-sin-reembolsos-automaticos.md)). |
| Redis o caché | Innecesario para el pico de 50 rps ([ADR-0001](0001-outbox-en-postgresql.md)). |
| Proveedor de identidad externo (OIDC) para la consola | Se deja como camino a producción; ahora se usa autenticación mínima propia ([ADR-0008](0008-autenticacion-de-la-consola.md)). |
| Protección de la rama `main` en GitHub | GitHub no aplica reglas de protección en repositorios privados de cuentas gratuitas. La disciplina la pone quien integra: todo cambio por rama y PR con CI en verde. Se activa si el repositorio pasa a público o a un plan de pago, o si se suma más gente. Ver [CONTRIBUTING.md](../../CONTRIBUTING.md). |

## Decisiones tomadas

### Producto y proceso
- El nombre de la solución es **policy-sale** (venta de póliza).
- **FAILED:** la orden pasa a FAILED por pago rechazado o por cotización fallida. El estado vive en el orquestador; el simulador solo provoca la falla.
- **Cotización:** se reintenta con backoff antes de pasar a FAILED (el cotizador falla cerca del 5 % y puede superar los 3 s).
- **Quién crea las órdenes:** un canal de venta simulado (o las pruebas) llama a `POST /orders` y consulta con `GET /orders/{id}`; no hay interfaz de cliente.
- **Pagos tardíos o contradictorios:** un aviso sobre una orden en estado final (FAILED, ISSUED, REFUND_REQUIRED, REFUNDED) no cambia el estado y se registra. Si llega un pago aprobado sobre una orden FAILED, la orden pasa a REFUND_REQUIRED; es la única transición permitida desde FAILED.
- **Cierre del reverso:** al registrar el reverso manual (acción `mark-reversal`), la orden pasa de REFUND_REQUIRED a REFUNDED, con el operador y la fecha.
- **Operadores:** un único perfil, cargado por semilla; sin alta desde la consola.
- **Consola:** filtros por estado, fecha y placa o documento exactos; campos: id, estado, valor y fechas.
- **Borrado de datos personales (CU-10):** solo diseño, con la tabla de solicitudes; no se construye endpoint ni pantalla.
- **Vigencia:** `valid_until` se valida antes de crear el pago; si venció, FAILED. Un pago aprobado después de vencer igual se emite con el precio cotizado.
- Diagramas as-is y to-be cerrados, con 13 hallazgos y sus soluciones. UML (casos de uso, estados, dominio y 5 secuencias) y C4 incluidos. Ver [Diagramas](../architecture.md).
- **Ramas:** trunk-based, ramas cortas `tipo/descripcion-corta` y PR hacia `main` ([ADR-0009](0009-estrategia-de-ramas-y-de-integracion.md)). Ver [CONTRIBUTING.md](../../CONTRIBUTING.md).

### API y consola
- **Estado hacia el cliente:** `GET /orders/{id}`; la consola se actualiza por SSE.
- **Operador:** se autentica con usuario y credencial; el nombre se toma de la sesión autenticada y se guarda como `OPS_ACTIONS.operator_id` (tabla `OPERATORS`). La cabecera `X-Operator` ya no es fuente de identidad ([ADR-0008](0008-autenticacion-de-la-consola.md)).
- **Acciones del operador:** `POST /orders/{id}/actions` (propuesta).
- **Control del caos:** `POST /chaos` en el simulador. Permite activar caída del emisor, «timeout pero sí emitió», porcentaje de duplicados, pago rechazado y cotización fallida.
- **Simulador:** en Go.

### Datos
- **Placa y documento:** se guardan cifrados, con hash para búsqueda y versión enmascarada para mostrar y para los registros.
- **ORDERS** guarda `vehicle_year`, `city_code` y `customer_ref` (hash con clave del documento).
- **Cola:** tabla outbox en PostgreSQL con el relay dentro del orquestador; sin caché ni Redis.
- **Habeas data:** el borrado cubre PostgreSQL y los backups, con una tabla de solicitudes de borrado.

### Resiliencia
- **Reconciliación:** cubre órdenes atascadas en ISSUING (consulta al emisor por referencia) y en PAYMENT_PENDING (consulta del estado del pago en la pasarela).
- **Tiempos:** el timeout hacia el emisor se mide en segundos y queda por encima de 8 s; el umbral de orden atascada se mide en minutos y es el del SLO (30 minutos). Los reintentos y demás parámetros siguen pendientes (P-15).
- **Primer cuello de botella:** el emisor legado; se detecta por la edad del mensaje más antiguo del outbox.

### Infraestructura y seguridad
- **AWS:** ECS Fargate (orquestador, emisión y consola); RDS PostgreSQL Multi-AZ con cifrado KMS; ALB con WAF; emisión privada. Región us-east-1 y Multi-AZ.
- **IaC:** Terraform para la base RDS.
- **Secretos:** Secrets Manager con rotación; webhooks HMAC con doble secreto; llave KMS con rotación anual.
- **Objetivos de calidad (SLO):** disponibilidad de `POST /orders` 99,9 %; de PAID a ISSUED en menos de 5 minutos al 99 %; 0 órdenes atascadas más de 30 minutos.
- **Escala:** 10.000 órdenes al día y picos de 50 rps, argumentado en [arc42 §10](../arc42/arc42.md).

## Pendiente

- Estimación de costo de AWS, como total anual y con precios oficiales.
- Parámetros del job de reconciliación (intervalo, umbrales y reintentos): sin definir (P-15).
