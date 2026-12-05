# CLAUDE.md — policy-sale

Contexto para trabajar en este repositorio con Claude Code.

## Qué es

Plataforma de venta de pólizas de seguro de vehículos: cotizar, cobrar y emitir sin perder ni duplicar órdenes aunque los terceros fallen. Los terceros son un cotizador inestable, una pasarela de pago asíncrona (202 + webhook firmado) y un emisor legado lento con resultado ambiguo en timeout.

Objetivos de calidad, en orden: consistencia de las órdenes, resiliencia, trazabilidad, operabilidad.

## Stack

| Parte | Carpeta | Tecnología |
|---|---|---|
| Orquestador | `orchestrator/` | Go |
| Emisión (ACL del emisor legado) | `issuing-service/` | C# / .NET |
| Consola de operación | `console/` | Next.js + TypeScript |
| Simulador de terceros (con caos) | `simulator/` | Go |
| Datos | — | PostgreSQL; sin Redis ni caché (decisión tomada) |
| Despliegue objetivo | `infra/` | AWS: ECS Fargate, RDS Multi-AZ, ALB + WAF, Secrets Manager, KMS |

Versiones base (revisadas el 4 dic 2026): Go 1.27, .NET 10 (LTS), Node 26 (LTS) y PostgreSQL 17. Se actualizan en los Dockerfile, `docker-compose.yml` y `ci.yml`.

Otras carpetas: `review/` (informe de code review), `lead/` (liderazgo técnico), `mobile/` (prototipo móvil opcional), `docs/` y `tests/`.

## Arquitectura

- Hexagonal (puertos y adaptadores) con Screaming Architecture: carpetas por dominio de negocio y, dentro de cada uno, `domain/`, `application/`, `adapters/in/`, `adapters/out/`.
- Dominios del orquestador: `orders`, `quoting`, `payments`, `issuing`, `reconciliation`, `operations`; transversales en `internal/platform/` (outbox, resiliencia, observabilidad, configuración).
- El dominio no importa nada de `adapters/`. Las dependencias apuntan hacia el dominio.
- Máquina de estados de la orden: CREATED → QUOTED → PAYMENT_PENDING → PAID → ISSUING → ISSUED, más FAILED, REFUND_REQUIRED y REFUNDED (cierre del reverso manual). No hay reembolsos automáticos: una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona.
- Patrones: idempotencia en `POST /orders` (`Idempotency-Key` obligatoria; ver ADR-0006), outbox en PostgreSQL con relay `FOR UPDATE SKIP LOCKED`, circuit breaker con backoff y jitter, DLQ, job de reconciliación sobre los cuatro estados no finales (ADR-0005, ADR-0011).
- Resultado desconocido del emisor tras un timeout: se resuelve consultando por `externalRef`.

## Convenciones

- Idioma: documentación y mensajes de commit en español; identificadores de código en inglés.
- Commits: Conventional Commits. SemVer. Ramas: trunk-based, `tipo/descripcion-corta` desde `main` y PR hacia `main` (ver "Commits y ramas").
- Correlation-id en todas las llamadas y registros.
- Placa y documento: cifrados en reposo, hash para búsqueda y máscara al mostrar.
- Webhooks: firma HMAC con rotación de doble secreto.
- Acciones del operador auditadas con la identidad de la sesión autenticada (ADR-0008).
- Seguridad: checklist OWASP Top 10 en `docs/seguridad/`; nunca secretos en el código.
- Decisiones relevantes: un ADR en `docs/adr/`.

## Documentación

`docs/` contiene arc42, ADR, diagramas C4/BPMN/UML (`.drawio` editable), seguridad y operación. Si cambias una decisión o un contrato, edita primero la wiki (fuente única) y copia el cambio a `docs/` en el mismo PR.

## Comandos

Aún no hay código. Esta sección se completa a medida que existan los servicios y los pipelines:

- Levantar el entorno local: `cp .env.example .env` y `docker compose up --build` (hasta que haya código, solo `docker compose up postgres`).
- Pruebas del orquestador (`go test ./...`), de emisión (`dotnet test`) y de la consola (`npm test`): qué se prueba y cómo se verifica el DoD está en `docs/calidad/estrategia-de-pruebas.md`.

## Commits y ramas

Reglas completas en la wiki (fuente única): [Convención de commits y ramas](https://dev.azure.com/maomauroc/policy-sale/_wiki/wikis/policy-sale.wiki?pagePath=/Proceso/Convencion%20de%20commits). Aquí solo el resumen operativo.

- Historial real, descriptivo e incremental: un cambio lógico por commit. Nunca un único "initial commit" ni commits gigantes.
- Todo commit generado con Claude debe tener estructura y claridad.
- Formato: `tipo(alcance): resumen en imperativo` (hasta 72 caracteres, sin punto final). Tipos: feat, fix, docs, refactor, test, chore, ci, build.
- Si el cambio no es trivial, el cuerpo explica qué cambia y por qué.
- Pie: `AB#id`, obligatorio cuando el commit implementa o cierra una historia del tablero y opcional en cambios de proceso o documentación general; y la atribución de IA (`Co-Authored-By` y `Claude-Session`).
- Ramas: trunk-based. `main` siempre estable; ramas cortas `tipo/descripcion-corta` (id de la historia opcional); un PR por rama hacia `main`; se borra al fusionar.
- Integración: merge commit o rebase, no squash, para conservar los commits.
- PR: título con el formato de commit y descripción con la plantilla `.github/pull_request_template.md`. Al cerrar un bloque de trabajo, entregar el título y la descripción listos para pegar en GitHub.
- Code review (fork): nunca abrir un PR contra el repositorio original; los PR del review van dentro del fork.

## Qué no hacer

- No introducir caché ni Redis sin un ADR.
- No hacer reembolsos automáticos.
- No hacer commit de `.env`, llaves ni `*.tfvars`.
