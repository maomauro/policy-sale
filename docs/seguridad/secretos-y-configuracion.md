# Secretos y configuración

> Fuente: wiki del proyecto, página `/Seguridad/Secretos-y-configuracion`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Cómo se manejan los secretos y la configuración de policy-sale, en local y en AWS. Las variables marcadas como *propuesto* aún no existen en el código; sus nombres se confirman al implementar los servicios.

## Reglas
- Ningún secreto en el repositorio ni en los logs. El archivo `.env` está fuera del control de versiones.
- Local: un archivo `.env` creado a partir de `.env.example`.
- AWS: Secrets Manager para los secretos y KMS para las llaves de cifrado (arc42 §7).
- Placa y documento nunca aparecen en claro en la configuración ni en los logs (ADR-0007).

## Variables por servicio

| Variable | Servicio | ¿Secreta? | Origen en local | Origen en AWS | Estado |
|---|---|---|---|---|---|
| `POSTGRES_DB`, `POSTGRES_USER` | postgres, orquestador | No | `.env` | Parámetros de RDS | En uso |
| `POSTGRES_PASSWORD` | postgres, orquestador | Sí | `.env` | Secrets Manager, con rotación gestionada | En uso |
| `DATABASE_URL` | orquestador | Sí (contiene la contraseña) | La arma compose | Se arma desde Secrets Manager | En uso |
| `WEBHOOK_SECRET_CURRENT`, `WEBHOOK_SECRET_PREVIOUS` | orquestador | Sí | `.env` | Secrets Manager | En uso |
| `SIMULATOR_URL`, `ISSUING_URL`, `LEGACY_ISSUER_URL`, `ORCHESTRATOR_URL` | orquestador, emisión, consola | No | compose | Configuración del servicio | En uso |
| `TAG` | compose | No | `.env` | No aplica | En uso |
| `FIELD_ENCRYPTION_KEY` | orquestador | Sí | `.env` | Llave de KMS, no variable | Propuesto (ADR-0007) |
| `SEARCH_HASH_KEY` | orquestador | Sí | `.env` | Secrets Manager | Propuesto (ADR-0007) |
| `CONSOLE_SESSION_SECRET` | orquestador | Sí | `.env` | Secrets Manager | Propuesto (ADR-0008); clave con la que el orquestador firma el token de sesión |
| `SEED_OPERATOR_USERNAME`, `SEED_OPERATOR_PASSWORD` | orquestador | Sí (la contraseña) | `.env`, solo local | No aplica: en AWS no se siembra operador | Propuesto (ADR-0008) |
| Clave de API del canal de venta (nombre por definir) | orquestador | Sí | `.env` | Secrets Manager | Propuesto (decidido el 5 dic 2026, [Contratos de API](../api/contratos.md)) |

Notas:
- `SEARCH_HASH_KEY` es la clave del HMAC que produce `plate_hash` y `document_hash`. Es distinta de la llave de cifrado.
- La credencial del operador se guarda solo como `credential_hash`, nunca en claro (ADR-0008). La contraseña sembrada sirve únicamente para el primer ingreso en local.
- El servicio de emisión no tiene base de datos ni secretos propios por ahora.

## Rotación
- **Webhook:** poner el secreto nuevo en `WEBHOOK_SECRET_CURRENT`, pasar el anterior a `WEBHOOK_SECRET_PREVIOUS`, aceptar ambos durante la transición y retirar el anterior.
- **KMS:** rotación anual de la llave.
- **RDS:** rotación gestionada de las credenciales.
- **Clave de API del canal de venta:** procedimiento de rotación por definir al implementar.
- **`SEARCH_HASH_KEY`** (decidido el 4 dic 2026): rotarla invalida los hashes guardados (`plate_hash` y `document_hash`) y la búsqueda por valor exacto dejaría de encontrar órdenes. **Mientras no exista el procedimiento de recálculo, la llave no se rota.** El procedimiento será: recorrer las órdenes en lotes, descifrar placa y documento con la llave de cifrado de campo y recalcular los dos hashes con la llave nueva. También hay que recalcular `DELETION_REQUESTS.document_hash`, o el borrado no podrá reaplicarse tras restaurar un respaldo. Se implementa cuando haya código.

## Qué entra en `.env.example`
Solo nombres de variables, con valor vacío o un valor no sensible. Los valores reales no se suben. Para generar uno aleatorio en local: `openssl rand -base64 32`.

## Pendiente
- Conectar las variables propuestas en `docker-compose.yml` cuando exista código que las lea (P-12).
- Implementar el procedimiento de recálculo de hashes de `SEARCH_HASH_KEY` antes de la primera rotación.
- Confirmar los nombres definitivos al implementar, incluido el de la clave de API del canal de venta.
