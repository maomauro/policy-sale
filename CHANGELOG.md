# Changelog

Formato basado en [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/) y [SemVer](https://semver.org/lang/es/).

## [Sin publicar]

### Agregado
- Estructura base del repositorio.
- Orquestador de órdenes (Go): creación idempotente, webhooks de pago firmados, outbox en PostgreSQL con reintentos y DLQ, circuit breakers y reconciliación de órdenes atascadas.
- Servicio de emisión (.NET): capa anticorrupción del emisor legado con resultados tipados.
- Simulador de terceros (Go): cotizador, pasarela y emisor legado, con inyección de caos por `POST /chaos`.
- Consola de operaciones (Next.js): sesión del operador, lista y detalle de órdenes, acciones auditadas y flujo en vivo.
- `./start.sh`: levanta todo con un comando y genera `.env` con secretos aleatorios.
- CI: lint y pruebas por servicio y un job `e2e` con `tests/e2e/smoke.sh`.
- Documentación como código: arc42, ADR 0001 a 0011, contratos de API, seguridad, operación en AWS, costo anual y Terraform de RDS.
- Informe de auditoría técnica del 6 dic 2026 en `docs/calidad/`.
- Autenticación del orquestador ante el servicio de emisión con clave de API (`ISSUING_API_KEY`, cabecera `X-Api-Key`); `./start.sh` la agrega a un `.env` que no la tenga.
- Reglas de validación de la orden en `orders/domain`, con casos compartidos entre Go y C# en `tests/contract/validation-cases.json`.
- `HEALTHCHECK` en los cuatro servicios y dependencias con `service_healthy` en `docker-compose.yml`.
- Smoke e2e de ocho casos y un paso final de trazabilidad (suma webhook duplicado y webhook fuera de orden) y `tests/chaos/README.md` con el alcance del caos.
- CI: `staticcheck`, `govulncheck`, umbral de cobertura, auditoría de paquetes de .NET y npm, y consola en Node 26 sin `--if-present`.
- `.github/dependabot.yml` y `SECURITY.md`.
- ADR-0012: dependencias entre las capas de aplicación de los dominios.
- Simulador: perfil opcional de caos `CHAOS_PROFILE=annex-b` (duplicados al 10 %, latencia del cotizador de 100 ms a 3 s) y webhooks y respuestas del cotizador con formato inválido (`psp.invalidRate`, `quoter.invalidRate`). Por defecto queda apagado para no romper el smoke.
- Terraform de RDS validado con `terraform validate` (Terraform 1.9, proveedor AWS v6.75.0); no se aplicó.
- Operación en AWS: razonamiento de las alternativas (EKS, Lambda, SQS, Aurora, DynamoDB, API Gateway), alertas que deliberadamente no se disparan, borrado en caché y almacenamiento analítico con su rezago, costo mensual (USD 337,15) y qué se dispara al crecer 10 veces. README §4.1 con el diagrama de AWS.
- Reporte de IA: prompts literales de las cinco auditorías (`docs/ia/prompts-literales.md`), herramientas actualizadas y seis casos de alucinación.
- Inventario de entrega en `docs/calidad/inventario-de-entrega.md` y renuncias y decisiones de calidad en `docs/adr/decisiones-y-renuncias.md`.

### Cambiado
- El puerto 8080 del orquestador se publica solo en `127.0.0.1`.
- Se quitó el esqueleto de carpetas vacías sin uso; CLAUDE.md describe el layout real de adaptadores.
- Dependabot ignora los saltos mayores de TypeScript hasta que `typescript-eslint` los soporte (el PR de TypeScript 7 rompía el job de la consola).
- CI: el job de Go levanta PostgreSQL 17 y define `TEST_DATABASE_URL`, así que las pruebas de integración del orquestador ya no se omiten.
- Umbral de cobertura del simulador en 65 % (el del orquestador sigue en 60 %).
- Las acciones del operador rechazan cuerpos que no son UTF-8; la consola muestra «Volver a las órdenes» como botón.
