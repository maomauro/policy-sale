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

- Hexagonal (puertos y adaptadores) con Screaming Architecture: carpetas por dominio de negocio y, dentro de cada uno, `application/`, `adapters/` y, solo donde hay reglas de negocio propias (hoy `orders` y `operations`), `domain/`. Los adaptadores se agrupan por tecnología (`httpapi`, `postgres`) o, para terceros, en `adapters/out/<cliente>`.
- Dominios del orquestador: `orders`, `quoting`, `payments`, `issuing`, `reconciliation`, `operations`; transversales en `internal/platform/` (outbox, resiliencia, observabilidad, configuración).
- El dominio no importa nada de `adapters/`. Las dependencias apuntan hacia el dominio.
- Máquina de estados de la orden: CREATED → QUOTED → PAYMENT_PENDING → PAID → ISSUING → ISSUED, más FAILED, REFUND_REQUIRED y REFUNDED (cierre del reverso manual). No hay reembolsos automáticos: una orden pagada que no se puede emitir pasa a REFUND_REQUIRED y la resuelve una persona.
- Patrones: idempotencia en `POST /orders` (`Idempotency-Key` obligatoria; ver ADR-0006), outbox en PostgreSQL con relay que reclama mensajes `IN_FLIGHT` con `locked_until` (`FOR UPDATE SKIP LOCKED` solo al reclamar), circuit breaker con backoff y jitter, DLQ, job de reconciliación sobre los cuatro estados no finales (ADR-0005, ADR-0011).
- Flujo en vivo de la consola (ADR-0010): un disparador de `orders` (migración 0003) llama a `pg_notify` en la misma transacción que cambia la orden; cada réplica escucha `order_changes` y reparte por `GET /events` (SSE, con sesión). El aviso lleva solo id, estado y fecha. La consola lo abre a través de su propia ruta `/api/events`, que reenvía con el token de la cookie.
- Consola (`console/`, Next.js + React + TypeScript estricto): el token de la sesión vive en una cookie `httpOnly` y solo el servidor de Next.js habla con el orquestador; la placa y el documento no van en la URL (la búsqueda viaja en una acción de servidor). Los tipos salen del contrato con zod (`src/shared/contract.ts`). Acciones del operador (reintentar emisión / marcar para reverso) con diálogo de confirmación y motivo; lista y detalle se actualizan por SSE (`useOrderStream` + `/api/events`). Comandos, desde `console/`: `npm run lint`, `npm run typecheck`, `npm test`, `npm run build`.
- Resultado desconocido del emisor tras un timeout: se resuelve consultando por `externalRef`.
- El orquestador es el único dueño del estado de la orden y de las reglas de dominio; `issuing-service` solo traduce y valida frente al emisor legado (capa anticorrupción), sin estado de negocio propio.

### Topología en ejecución (`docker-compose.yml`)

- `orchestrator` :8080 (redes `backend` y `edge`) → PostgreSQL, `simulator` y `issuing-service`. Recibe el webhook de la pasarela.
- `issuing-service` :8082, solo en `backend` (sin puertos publicados) → emisor legado del simulador.
- `simulator` :8081: un solo binario (`cmd/simulator`) que sirve cotizador, pasarela y emisor legado; `quoter/`, `psp/` y `legacy-issuer/` son paquetes internos. El caos se inyecta con `POST /chaos`.
- `console` :3000, solo en `edge`, habla únicamente con el orquestador. Su Dockerfile exige `output: "standalone"` en `next.config`.
- Variables obligatorias en `.env`: `POSTGRES_PASSWORD`, `WEBHOOK_SECRET_CURRENT` (`WEBHOOK_SECRET_PREVIOUS` para la rotación), `FIELD_ENCRYPTION_KEY`, `SEARCH_HASH_KEY`, `CHANNEL_API_KEY`, `ISSUING_API_KEY`, `CONSOLE_SESSION_SECRET`, `SEED_OPERATOR_USERNAME` y `SEED_OPERATOR_PASSWORD`: compose no arranca sin ellas. Las demás (ADR-0008): ver `.env.example` y `docs/seguridad/secretos-y-configuracion.md`.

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

Los cuatro servicios tienen código: orquestador y simulador (Go), servicio de emisión (.NET) y consola (Next.js). Los comandos son los que ejecuta `.github/workflows/ci.yml`: lint y pruebas por servicio, más el job `e2e`, que levanta todo con `./start.sh -d` y corre `tests/e2e/smoke.sh`.

- Entorno local: `./start.sh` (crea `.env` con secretos aleatorios si no existe y ejecuta `docker compose up --build`; sin el script, `cp .env.example .env`, completarlo y `docker compose up --build`). El orquestador aplica las migraciones de `orchestrator/migrations/` al arrancar.
- Go (`orchestrator/` y `simulator/`, desde la carpeta del servicio): `go vet ./...` y `go test -race ./...`. Una prueba: `go test -race ./internal/orders/... -run 'TestNombre'`. Sin Go instalado: `docker run --rm -v "${PWD}:/app" -w /app golang:1.27 go test -race ./...`. La prueba de integración de migraciones corre solo si `TEST_DATABASE_URL` apunta a un PostgreSQL desechable.
- .NET (`issuing-service/`): `dotnet restore`, `dotnet format --verify-no-changes --no-restore` y `dotnet test --no-restore`. Una prueba: `dotnet test --filter "FullyQualifiedName~Nombre"`.
- Consola (`console/`): `npm ci`, `npm run lint`, `npm test` y `npm run build`.
- Prueba de punta a punta (desde la raíz, con `.env` completo y Docker): `bash tests/e2e/smoke.sh`. Con `SKIP_UP=1` no levanta ni reconstruye nada.
- Reglas críticas: cada regla RC-01…RC-20 de `docs/calidad/estrategia-de-pruebas.md` necesita al menos una prueba cuyo nombre incluya su identificador (p. ej. `TestRC01_...`). Así se filtran: `go test ./... -run RC05`.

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
