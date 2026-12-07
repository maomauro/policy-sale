# Decisiones de arquitectura (ADRs)

> Fuente: wiki del proyecto, página `/Decisiones/Indice-ADR`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

| ADR | Decisión | Estado |
|---|---|---|
| [ADR-0001](0001-outbox-en-postgresql.md) | Outbox en PostgreSQL como cola; sin Redis ni caché | Aceptada |
| [ADR-0002](0002-go-y-csharp.md) | Regla de asignación de lenguaje: Go y C# | Aceptada |
| [ADR-0003](0003-sin-reembolsos-automaticos.md) | Sin reembolsos automáticos | Aceptada |
| [ADR-0004](0004-estilo-de-arquitectura-del-codigo.md) | Estilo de arquitectura del código de los servicios | Aceptada |
| [ADR-0005](0005-resiliencia-ante-fallas-de-terceros.md) | Estrategia de resiliencia ante fallas de terceros | Aceptada |
| [ADR-0006](0006-idempotencia-en-las-fronteras.md) | Idempotencia en las fronteras del sistema | Aceptada |
| [ADR-0007](0007-proteccion-de-placa-y-documento.md) | Protección de la placa y el documento del cliente | Aceptada |
| [ADR-0008](0008-autenticacion-de-la-consola.md) | Autenticación de la consola de operaciones | Aceptada |
| [ADR-0009](0009-estrategia-de-ramas-y-de-integracion.md) | Estrategia de ramas y de integración en Git | Aceptada |
| [ADR-0010](0010-canal-de-actualizacion-de-la-consola.md) | Canal de actualización de la consola | Aceptada |
| [ADR-0011](0011-consistencia-del-circuito-de-pago.md) | Consistencia del circuito de pago | Aceptada |
| [ADR-0012](0012-dependencias-entre-dominios.md) | Dependencias entre las capas de aplicación de los dominios | Aceptada |

Formato de cada ADR: título, estado, fecha y responsable, contexto, opciones consideradas (con pros y contras), decisión, consecuencias (buenas y malas) y criterios de reversión.

Ver también el registro de [decisiones y renuncias](decisiones-y-renuncias.md).
