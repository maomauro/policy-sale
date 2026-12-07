# tests/chaos

Pruebas de fallos de terceros provocados con `POST /chaos` del simulador (`http://localhost:8081/chaos`).

Hoy los escenarios de caos viven en `tests/e2e/smoke.sh`, que los ejecuta contra el sistema levantado:

| Escenario | Configuración del simulador | Caso del smoke |
|---|---|---|
| El emisor emite y responde tarde | `issuer.mode=TIMEOUT_BUT_ISSUED` | 2 |
| Error de negocio del emisor | `issuer.mode=ERROR_BUSINESS` | 3 |
| Webhook de pago duplicado | `psp.duplicateRate=1` | 7 |
| Webhook antes de la respuesta del pago | `psp.webhookBeforeResponse=true` | 8 |

Quedan fuera, y se prueban con pruebas unitarias o de integración del orquestador:

- La reconciliación de órdenes atascadas: corre cada 5 minutos por defecto (`RECONCILIATION_INTERVAL`), demasiado lento para el smoke.
- La apertura del cortacircuitos del cotizador: se cubre con las pruebas de `platform/resilience` y de los `guard_test.go` de cada servicio.

Una carpeta propia de escenarios largos (por ejemplo, con la reconciliación acortada) se crea aquí cuando el CI la necesite.
