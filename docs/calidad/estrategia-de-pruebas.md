# Estrategia de pruebas

> Fuente: wiki del proyecto, página `/Proceso/Estrategia-de-pruebas`. Sincronizado el 2026-12-06. La wiki es la fuente única: se edita allí y se copia aquí.

Estado: borrador. Aún no hay código de servicios, por eso las carpetas `tests/chaos`, `tests/contract` y `tests/e2e` están vacías. Este documento define qué se prueba y cómo se comprueba el DoD cuando lleguen los servicios.

## 1. Niveles
| Nivel | Dónde | Qué cubre | Dónde corre |
|---|---|---|---|
| Unitarias | Dentro de cada servicio | Dominio: máquina de estados, vigencia, idempotencia, clasificación de resultados | CI, en cada push y PR |
| Integración con PostgreSQL | Dentro del orquestador | Restricciones de unicidad, outbox con reclamo `IN_FLIGHT` y un solo mensaje activo por orden, estado y mensaje en una transacción | CI, con una base PostgreSQL de servicio (por definir) |
| Contrato | `tests/contract` | Resultados tipados entre orquestador y emisión; respuestas del webhook | CI (por definir) |
| E2E | `tests/e2e` | Compra exitosa de punta a punta con `docker compose` | Local; paso a CI por decidir |
| Caos | `tests/chaos` | Fallos de terceros provocados con `POST /chaos` | Local; paso a CI por decidir |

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
- **Pruebas con cobertura en las reglas críticas:** en el PR se revisa que cada regla que toca el cambio tenga su prueba RC. La cobertura de líneas se puede reportar con las herramientas de cada lenguaje (`go test -cover`, `dotnet test --collect:"XPlat Code Coverage"` y la de la consola); el umbral numérico está por decidir.
- **Linter y análisis estático:** ya los ejecuta el CI (`go vet`, `dotnet format --verify-no-changes`, `npm run lint`).
- **Análisis de dependencias (OWASP A06):** hoy el CI no lo ejecuta. Se agrega cuando exista código; opciones: `govulncheck`, `dotnet list package --vulnerable` y `npm audit`.

## 4. Checklist OWASP: cómo se comprobará cada ítem
| Ítem | Control | Comprobación |
|---|---|---|
| A01 | Operador desde la sesión, con auditoría | RC-11 |
| A02 | Placa y documento cifrados, con hash y máscara | RC-10 |
| A03 | Consultas parametrizadas y validación de entrada | Unitarias del repositorio y de los adaptadores de entrada |
| A04 | Idempotencia, límites y circuit breaker | RC-01, RC-06, RC-15 |
| A05 | Emisión privada y WAF | Revisión de configuración al desplegar |
| A06 | Análisis de dependencias | Job de CI por agregar |
| A07 | Autenticación de la consola y del canal de venta | RC-11, RC-15 y pruebas de inicio de sesión |
| A08 | Firma HMAC del webhook | RC-04 |
| A09 | Correlation-id y alertas por SLO | Revisión de logs; alertas pendientes (arc42 §10) |
| A10 | Llamadas salientes solo a destinos configurados | Revisión de configuración |

Ningún ítem está marcado todavía: no hay código que lo evidencie.

## 5. Pendiente
- Umbral de cobertura.
- Si los niveles de integración, E2E y caos corren en CI o solo en local.
- Datos de prueba y operador inicial (ver [Secretos y configuración](../seguridad/secretos-y-configuracion.md)).
