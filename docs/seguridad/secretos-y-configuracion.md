# Secretos y configuración

> Fuente: wiki del proyecto, página `/Seguridad/Secretos-y-configuracion`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Cómo se manejan los secretos y la configuración de policy-sale, en local y en AWS. Las variables marcadas como *propuesto* aún no existen en el código; sus nombres se confirman al implementar los servicios.

## Reglas
- Ningún secreto en el repositorio ni en los logs. El archivo `.env` está fuera del control de versiones.
- Local: un archivo `.env` creado a partir de `.env.example`. `./start.sh` lo crea solo, con secretos aleatorios generados en la máquina, si no existe (decidido el 6 dic 2026).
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
| `QUOTER_URL`, `PSP_URL` | orquestador | No | Opcionales; por defecto valen `SIMULATOR_URL` | Configuración del servicio (direcciones del cotizador y de la pasarela reales) | En uso |
| `REQUEST_TIMEOUT` | orquestador | No | Opcional; por defecto `8s` | Configuración del servicio | En uso: tope total de `POST /orders` (decidido el 6 dic 2026, [Contratos de API](../api/contratos.md)) |
| `RECONCILIATION_INTERVAL` | orquestador | No | Opcional; por defecto `5m` | Configuración del servicio | En uso: cada cuánto corre la reconciliación de órdenes atascadas (ADR-0005; valor inicial, sin medir) |
| `RECONCILIATION_STUCK_AFTER` | orquestador | No | Opcional; por defecto `30m` | Configuración del servicio | En uso: cuánto lleva una orden sin cambiar de estado para considerarla atascada (ADR-0005; el umbral del SLO) |
| `HTTP_ADDR` | orquestador | No | Opcional; por defecto `:8080` | Configuración del servicio | En uso |
| `TAG` | compose | No | `.env` | No aplica | En uso |
| `FIELD_ENCRYPTION_KEY` | orquestador | Sí | `.env` | Llave de KMS, no variable | En uso (ADR-0007); 32 bytes en base64 |
| `SEARCH_HASH_KEY` | orquestador | Sí | `.env` | Secrets Manager | En uso (ADR-0007); 32 bytes en base64, distinta de la llave de cifrado |
| `CHANNEL_API_KEY` | orquestador | Sí | `.env` | Secrets Manager | En uso: clave de API del canal de venta, cabecera `X-Api-Key` (decidido el 6 dic 2026, [Contratos de API](../api/contratos.md)) |
| `ISSUING_API_KEY` | orquestador, emisión | Sí | `.env` | Secrets Manager | En uso: clave con la que el orquestador se identifica ante el servicio de emisión, cabecera `X-Api-Key` (decidido el 6 dic 2026, [Contratos de API](../api/contratos.md), 5.1) |
| `CONSOLE_SESSION_SECRET` | orquestador | Sí | `.env` | Secrets Manager | En uso (ADR-0008): obligatoria, mínimo 32 caracteres; con ella el orquestador firma el token de sesión |
| `CONSOLE_SESSION_TTL` | orquestador | No | Opcional; por defecto `1h` | Configuración del servicio | En uso (decidido el 6 dic 2026): duración de la sesión |
| `SEED_OPERATOR_USERNAME`, `SEED_OPERATOR_PASSWORD` | orquestador | Sí (la contraseña) | `.env`, solo local | No aplica: en AWS no se siembra operador | En uso (ADR-0008): ambas o ninguna; al arrancar se crea o actualiza el operador |

Notas:
- `FIELD_ENCRYPTION_KEY`, `SEARCH_HASH_KEY`, `CHANNEL_API_KEY`, `ISSUING_API_KEY`, `CONSOLE_SESSION_SECRET`, `SEED_OPERATOR_USERNAME` y `SEED_OPERATOR_PASSWORD` son obligatorias: el orquestador no arranca sin ellas, y compose tampoco (`:?`). El servicio de emisión tampoco arranca sin `ISSUING_API_KEY`. Una clave de 32 bytes se genera con `openssl rand -base64 32`.
- `SEARCH_HASH_KEY` es la clave del HMAC que produce `plate_hash` y `document_hash`. Es distinta de la llave de cifrado. También produce la huella de la solicitud (`request_hash`) con la que se detecta una `Idempotency-Key` repetida con otro cuerpo.
- El cifrado autentica la columna de destino (`orders.plate_encrypted`, `orders.document_encrypted`): un valor cifrado para una columna no se puede descifrar como si fuera de otra.
- La credencial del operador se guarda solo como `credential_hash`, nunca en claro (ADR-0008). La contraseña sembrada sirve únicamente para el primer ingreso en local.
- El servicio de emisión no tiene base de datos; su único secreto es `ISSUING_API_KEY`, que comparte con el orquestador.

## Rotación
- **Webhook:** poner el secreto nuevo en `WEBHOOK_SECRET_CURRENT`, pasar el anterior a `WEBHOOK_SECRET_PREVIOUS`, aceptar ambos durante la transición y retirar el anterior.
- **KMS:** rotación anual de la llave.
- **RDS:** rotación gestionada de las credenciales.
- **Clave de API del canal de venta:** procedimiento de rotación por definir al implementar.
- **`ISSUING_API_KEY`:** procedimiento de rotación por definir. En local se cambia en `.env` y se reinician el orquestador y el servicio de emisión; con una sola clave activa hay una breve ventana de `401` durante el cambio, que el orquestador reintenta.
- **`SEARCH_HASH_KEY`** (decidido el 4 dic 2026): rotarla invalida los hashes guardados (`plate_hash` y `document_hash`) y la búsqueda por valor exacto dejaría de encontrar órdenes. También cambia la huella de las solicitudes: una `Idempotency-Key` anterior reenviada con el mismo cuerpo se tomaría como un cuerpo distinto (`422`). **Mientras no exista el procedimiento de recálculo, la llave no se rota.** El procedimiento será: recorrer las órdenes en lotes, descifrar placa y documento con la llave de cifrado de campo y recalcular los dos hashes con la llave nueva. También hay que recalcular `DELETION_REQUESTS.document_hash`, o el borrado no podrá reaplicarse tras restaurar un respaldo. Se implementa cuando haya código.
- **`FIELD_ENCRYPTION_KEY`:** hoy hay una sola llave activa y los valores cifrados no guardan qué llave los cifró, así que rotarla dejaría ilegibles las placas y los documentos ya guardados. El procedimiento (identificar la llave en cada valor y recifrar por lotes) está por definir; mientras tanto la llave no se rota.

## Qué entra en `.env.example`
Solo nombres de variables, con valor vacío o un valor no sensible. Los valores reales no se suben. Para generar uno aleatorio en local: `openssl rand -base64 32`.

## Pendiente
- Implementar el procedimiento de recálculo de hashes de `SEARCH_HASH_KEY` antes de la primera rotación.
- Definir el procedimiento de rotación de `FIELD_ENCRYPTION_KEY` y los de `CHANNEL_API_KEY` e `ISSUING_API_KEY`.
