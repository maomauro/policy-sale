# Estrategia de pruebas

> Fuente: wiki del proyecto, página `/Proceso/Estrategia-de-pruebas`. Sincronizado el 2026-12-07. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: vigente. Las pruebas unitarias y de integración viven dentro de cada servicio. `tests/contract` guarda los casos de validación compartidos entre Go y C#, `tests/e2e` el smoke de punta a punta y `tests/chaos` declara qué escenarios de caos cubre ese smoke.

## 1. Niveles
| Nivel | Dónde | Qué cubre | Dónde corre |
|---|---|---|---|
| Unitarias | Dentro de cada servicio | Dominio: máquina de estados, vigencia, idempotencia, clasificación de resultados | CI, en cada push y PR |
| Integración con PostgreSQL | Dentro del orquestador | Restricciones de unicidad, outbox con reclamo `IN_FLIGHT` y un solo mensaje activo por orden, estado y mensaje en una transacción | CI (servicio PostgreSQL 17 del job de Go, con `TEST_DATABASE_URL`) y local; además el job `e2e` ejercita la base real |
| Contrato | `tests/contract` | Casos de validación compartidos (`validation-cases.json`) que leen la prueba de Go y la de C#; resultados tipados y respuestas del webhook, en las pruebas de cada servicio | CI, dentro de las pruebas de cada servicio |
| E2E | `tests/e2e` | Ocho casos con `docker compose` (camino feliz, emisor tardío, error de negocio, sesión, consola, flujo en vivo, webhook duplicado y webhook fuera de orden) y un paso final de trazabilidad: logs sin datos personales | CI (job `e2e`) y local |
| Caos | `tests/chaos` | Fallos de terceros provocados con `POST /chaos`, ejecutados desde el smoke (ver `tests/chaos/README.md`) | CI (job `e2e`) y local |

## 2. Reglas críticas con prueba obligatoria
Cada fila debe tener al menos una prueba cuyo nombre incluya su identificador (RC-01, RC-02...), para poder revisarla en el PR.

| ID | Regla | Fuente | Nivel |
|---|---|---|---|
| RC-01 | Misma `Idempotency-Key` con el mismo cuerpo devuelve `202` con el estado actual de la orden y no crea otra, también si la primera solicitud sigue en curso | ADR-0006 | Integración, e2e |
| RC-02 | Un webhook duplicado no cambia el estado | ADR-0006, secuencia 8b | Unitaria, contrato |
| RC-03 | Un webhook fuera de orden (la orden sigue en QUOTED) se guarda, ligado a su orden, y se reaplica al llegar a PAYMENT_PENDING | ADR-0011, secuencia 8b | Unitaria, caos |
| RC-04 | Firma o formato inválidos no cambian la orden (`401` o `400`) | Secuencia 8b | Contrato |
| RC-05 | Un timeout del emisor no reemite: el servicio de emisión consulta por `externalRef` antes de emitir | ADR-0005, secuencia 8c | Caos, contrato |
| RC-06 | El circuit breaker se abre tras fallos repetidos y se cierra al recuperarse el emisor | Secuencia 8d | Caos |
| RC-07 | Reintentos agotados mandan el mensaje a la DLQ y la orden a REFUND_REQUIRED | ADR-0003, secuencia 8d | Caos |
| RC-08 | Una orden no retrocede de estado; solo REFUND_REQUIRED vuelve a ISSUING (o pasa a REFUNDED), por acción de un operador | Diagrama de estados | Unitaria |
| RC-09 | Cotización vencida pasa a FAILED; un pago aprobado tras vencer igual se emite con el precio cotizado | Decisiones y renuncias | Unitaria |
| RC-10 | Placa y documento no aparecen en claro en logs ni en respuestas | ADR-0007 | Unitaria, e2e |
| RC-11 | El operador registrado sale de la sesión, no de una cabecera enviada por el cliente | ADR-0008 | Contrato |
| RC-12 | Dos réplicas del relay no publican el mismo mensaje | arc42 §10 | Integración |
| RC-13 | La reconciliación consulta la pasarela por `orderId` antes de actuar; con el emisor, el servicio de emisión consulta por `externalRef` antes de emitir | ADR-0005 | Integración, caos |
| RC-14 | Un aviso de pago sobre una orden en estado final no cambia el estado; un pago aprobado sobre una orden FAILED la pasa a REFUND_REQUIRED | Decisiones y renuncias | Unitaria, contrato |
| RC-15 | `POST /orders` responde `400` sin `Idempotency-Key`, `401` sin clave de API válida y `422` si la misma clave llega con otro cuerpo | ADR-0006, Contratos de API | Contrato |
| RC-16 | La clave de idempotencia y la orden CREATED se guardan en la misma transacción, antes de llamar a cualquier tercero | ADR-0006 | Integración |
| RC-17 | El aviso de pago se liga a la orden por `orderId` y se deduplica por `eventId`; con un `orderId` inexistente se registra y responde `200` | ADR-0011 | Unitaria, contrato |
| RC-18 | La reconciliación recupera CREATED (vuelve a cotizar) y QUOTED (recrea el pago con la misma referencia, o pasa a FAILED si la cotización venció) | ADR-0005, ADR-0011 | Integración, caos |
| RC-19 | Cada intento de reconciliación queda como evento `RECONCILIATION_ATTEMPT` y esos eventos son los que se cuentan para el límite de intentos | ADR-0005 | Integración |
| RC-20 | Si un tercero está caído o su circuit breaker está abierto, la orden pasa a FAILED y `POST /orders` responde `202` con ese estado; si se agota el tope de tiempo, responde `202` con el estado actual | Contratos de API, ADR-0011 | Contrato, caos |
| RC-21 | Al agotarse los 3 intentos de reconciliación, una orden en CREATED, QUOTED o PAYMENT_PENDING pasa a FAILED; un pago aprobado que llegue después sobre ella la pasa a REFUND_REQUIRED | ADR-0005, ADR-0011 | Integración, caos |

## 3. Cómo se verifica el DoD
- **Pruebas con cobertura en las reglas críticas:** en el PR se revisa que cada regla que toca el cambio tenga su prueba RC. En Go el CI exige un umbral de cobertura total por servicio (`min-coverage` en `ci.yml`); en .NET y en la consola la cobertura no se exige todavía.
- **Linter y análisis estático:** los ejecuta el CI (`go vet`, `staticcheck`, `dotnet format --verify-no-changes`, `npm run lint`, `tsc` estricto).
- **Análisis de dependencias (OWASP A06):** lo ejecuta el CI con `govulncheck`, `dotnet list package --vulnerable` y `npm audit --omit=dev`; además, Dependabot propone las actualizaciones cada semana.

## 4. Checklist OWASP: cómo se comprobará cada ítem
| Ítem | Control | Comprobación |
|---|---|---|
| A01 | Operador desde la sesión, con auditoría | RC-11 |
| A02 | Placa y documento cifrados, con hash y máscara | RC-10 |
| A03 | Consultas parametrizadas y validación de entrada | Unitarias del repositorio y de los adaptadores de entrada |
| A04 | Idempotencia, límites y circuit breaker | RC-01, RC-06, RC-15 |
| A05 | Emisión privada y WAF | Revisión de configuración al desplegar |
| A06 | Análisis de dependencias | Pasos de vulnerabilidades del CI y Dependabot |
| A07 | Autenticación de la consola y del canal de venta | RC-11, RC-15 y pruebas de inicio de sesión |
| A08 | Firma HMAC del webhook | RC-04 |
| A09 | Correlation-id y alertas por SLO | Revisión de logs; alertas pendientes (arc42 §10) |
| A10 | Llamadas salientes solo a destinos configurados | Revisión de configuración |

El estado de cada control se revisa en la [auditoría técnica](auditoria-tecnica-2026-12-06.md).

## 5. Pendiente
- Subir el umbral de cobertura de Go cuando la cobertura suba, y exigir uno en .NET y en la consola. El umbral actual se fijó midiendo sin base de datos (orquestador 61,0 %, simulador 68,0 %); con PostgreSQL el orquestador mide 82,8 % en local, así que se puede subir una vez que el CI lo confirme.
- Una prueba de reconciliación con el intervalo acortado: hoy la cubren las pruebas de integración, no el smoke.
- Datos de prueba y operador inicial (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).
