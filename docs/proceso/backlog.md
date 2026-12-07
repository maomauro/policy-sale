# Resumen del backlog

> Fuente: Azure Boards, proyecto `policy-sale` (organización `maomauroc`, proyecto privado). Consultado el 2026-12-07 con la API de work items. El tablero es la fuente oficial del estado; esta copia deja la evidencia visible en el repositorio público. Cómo se gestiona: [Gestión Scrum](gestion-scrum.md).

## Totales (48 historias, PBI)

| Foco | Área | Hechas | Comprometidas | Nuevas | Retiradas | Total |
|---|---|---|---|---|---|---|
| 1 · policy-sale | `policy-sale` | 24 | 1 | 0 | 0 | 25 |
| 2 · Evaluación técnica y liderazgo | `policy-sale\Evaluación técnica` | 1 | 0 | 1 | 17 | 19 |
| 3 · Cierre y entrega | `policy-sale\Cierre y entrega` | 0 | 0 | 4 | 0 | 4 |
| **Total** | | **25** | **1** | **5** | **17** | **48** |

- El foco 2 no se entrega (decisión del 7 dic 2026): sus 17 historias están en estado *Removed* con la etiqueta `no-se-entrega`. Sigue hecha A-14 (ADR de asignación Go y C#), y A-19 (reporte de IA) pertenece al foco 1.
- Pendiente del foco 1: P-24 (README maestro y ADR), en *Committed*.
- Foco 3: C-01 a C-04 (fecha de corte, video, revisión final, entrega), todas nuevas.

## Épicas y features

| Id | Tipo | Título | Estado |
|---|---|---|---|
| 206 | Épica | E1 · Venta de pólizas: orquestación, emisión, consola y simuladores | Done |
| 209 | Feature | F1 · Orquestador de órdenes (Go) | Done |
| 210 | Feature | F2 · Servicio de emisión (C#/.NET) | Done |
| 211 | Feature | F3 · Simuladores de terceros e inyección de caos | Done |
| 212 | Feature | F4 · Consola de operaciones (Next.js + TypeScript) | Done |
| 213 | Feature | F5 · Entorno local y CI | Done |
| 207 | Épica | E2 · Arquitectura en AWS, costos y operación | Done |
| 214 | Feature | F6 · Arquitectura y operación en AWS | Done |
| 215 | Feature | F7 · Costos, escala y estimación | Done |
| 208 | Épica | E3 · Fundamentos del proyecto: diseño, repositorio y documentación | New |
| 216 | Feature | F8 · Descubrimiento y diseño | Done |
| 217 | Feature | F9 · Repositorio, gestión y documentación | New |
| 246 | Feature | F13 · Reporte de IA (Bloque 6) | New |
| 241 | Épica | E4 · Evaluación técnica y liderazgo (foco 2) | Removed |
| 243 a 245 | Feature | F10 a F12 (revisión de código, liderazgo, librería móvil) | Removed |
| 242 | Épica | E5 · Cierre y entrega (foco 3) | New |
| 247 | Feature | F14 · Video, revisión final y entrega | New |

## Historias del foco 1 (`policy-sale`)

| Id | Historia | Estado |
|---|---|---|
| 233 | P-01 · Revisar los requisitos y registrar las decisiones | Done |
| 234 | P-02 · Diagramas de proceso, arquitectura, ER y despliegue | Done |
| 235 | P-03 · Diagramas UML y C4 | Done |
| 236 | P-04 · Cerrar los huecos de los contratos de terceros | Done |
| 237 | P-05 · Decisiones de AWS y plan de trabajo | Done |
| 238 | P-06 · Crear el repositorio con la estructura acordada | Done |
| 239 | P-07 · Cargar el backlog en Azure DevOps | Done |
| 218 | P-08 · Crear y avanzar órdenes de forma idempotente | Done |
| 219 | P-09 · Procesar webhooks de pago firmados, duplicados y fuera de orden | Done |
| 220 | P-10 · Outbox, reintentos con backoff, DLQ y circuit breaker | Done |
| 223 | P-11 · Simular cotizador, pasarela y emisor legado con caos controlado | Done |
| 225 | P-12 · Levantar todo el sistema con un solo comando | Done |
| 222 | P-14 · Emitir la póliza con resultados tipados (capa anticorrupción) | Done |
| 221 | P-15 · Reconciliar órdenes atascadas | Done |
| 224 | P-16 · Operar órdenes desde la consola | Done |
| 226 | P-17 · Integración continua con lint y pruebas | Done |
| 227 | P-18 · Documentar arquitectura AWS, SLO, alertas y habeas data | Done |
| 228 | P-19 · Diagrama de la arquitectura AWS | Done |
| 229 | P-20 · Terraform de la base de datos RDS | Done |
| 230 | P-21 · Costo anual de la infraestructura en AWS | Done |
| 231 | P-22 · Estimar el trabajo con un equipo de 5 | Done |
| 232 | P-23 · Justificar la escala y la ausencia de reembolsos automáticos | Done |
| 240 | P-24 · README maestro y ADR | Committed |
| 271 | P-25 · Proteger la rama `main` en GitHub | Done |
| 272 | P-26 · Llevar la documentación de la wiki al repositorio | Done |

## Foco 2 (`policy-sale\Evaluación técnica`)

- Hecha: A-14 · ADR: regla de asignación Go y C# (id 260).
- Nueva, del foco 1: A-19 · Reporte de IA (id 266).
- Retiradas (17, no se entregan): A-01 a A-13 (revisión de los tres forks, comparación, PR, puertas de calidad, mensaje al desarrollador, checklist de PR y DoD, filtro técnico, plan de 30, 60 y 90 días), A-12 (memorando de la librería móvil), A-15 a A-18 (conversación difícil, métricas DORA y su riesgo, deuda técnica en dinero, retos móviles). A-14 y A-19 no están entre ellas.

## Foco 3 (`policy-sale\Cierre y entrega`)

C-01 · Confirmar fecha de corte, usuarios y correo de consultas · C-02 · Video de 10 a 15 minutos · C-03 · Revisión final · C-04 · Entrega. Todas en estado *New*.

## Nota

P-25 figura como *Done* porque se cerró como "no aplicable" mientras el repositorio era privado; con el repositorio público (7 dic 2026) su criterio de reversión se cumple. Ver [Convención de commits y ramas](convencion-de-commits.md).
